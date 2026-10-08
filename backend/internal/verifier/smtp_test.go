package verifier

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// mockSMTPServer runs an in-memory RFC-compliant SMTP server on localhost
type mockSMTPServer struct {
	listener    net.Listener
	tlsCert     tls.Certificate
	handler     func(conn net.Conn)
	closed      bool
	mu          sync.Mutex
	connections int
}

func startMockSMTPServer(t *testing.T, handler func(conn net.Conn)) (*mockSMTPServer, string, int) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to start mock SMTP server: %v", err)
	}

	cert, _ := generateTestCertificate()

	server := &mockSMTPServer{
		listener: l,
		tlsCert:  cert,
		handler:  handler,
	}

	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			server.mu.Lock()
			server.connections++
			server.mu.Unlock()
			go handler(conn)
		}
	}()

	addr := l.Addr().(*net.TCPAddr)
	return server, addr.IP.String(), addr.Port
}

func (s *mockSMTPServer) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		_ = s.listener.Close()
	}
}

func generateTestCertificate() (tls.Certificate, error) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return tls.Certificate{}, err
	}

	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			CommonName: "127.0.0.1",
		},
		NotBefore:             time.Now().Add(-1 * time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}

	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, err
	}

	return tls.Certificate{
		Certificate: [][]byte{certDER},
		PrivateKey:  priv,
	}, nil
}

// standardHandler simulates standard SMTP dialogue with configurable RCPT TO response
func standardHandler(rcptCode int, rcptMsg string, enableTLS bool, tlsCert tls.Certificate) func(conn net.Conn) {
	return func(conn net.Conn) {
		defer conn.Close()
		reader := bufio.NewReader(conn)

		// 1. Banner
		_, _ = fmt.Fprintf(conn, "220 mock.smtp.local ESMTP MockServer\r\n")

		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			cmd := strings.TrimRight(line, "\r\n")
			upperCmd := strings.ToUpper(cmd)

			switch {
			case strings.HasPrefix(upperCmd, "EHLO") || strings.HasPrefix(upperCmd, "HELO"):
				if enableTLS {
					_, _ = fmt.Fprintf(conn, "250-mock.smtp.local\r\n250-STARTTLS\r\n250 HELP\r\n")
				} else {
					_, _ = fmt.Fprintf(conn, "250-mock.smtp.local\r\n250 HELP\r\n")
				}

			case upperCmd == "STARTTLS":
				if enableTLS {
					_, _ = fmt.Fprintf(conn, "220 2.0.0 Ready to start TLS\r\n")
					tlsConn := tls.Server(conn, &tls.Config{
						Certificates: []tls.Certificate{tlsCert},
					})
					if err := tlsConn.Handshake(); err != nil {
						return
					}
					conn = tlsConn
					reader = bufio.NewReader(conn)
				} else {
					_, _ = fmt.Fprintf(conn, "502 Command not implemented\r\n")
				}

			case strings.HasPrefix(upperCmd, "MAIL FROM:"):
				_, _ = fmt.Fprintf(conn, "250 2.1.0 Sender OK\r\n")

			case strings.HasPrefix(upperCmd, "RCPT TO:"):
				_, _ = fmt.Fprintf(conn, "%d %s\r\n", rcptCode, rcptMsg)

			case upperCmd == "RSET":
				_, _ = fmt.Fprintf(conn, "250 2.0.0 Reset OK\r\n")

			case upperCmd == "QUIT":
				_, _ = fmt.Fprintf(conn, "221 2.0.0 Bye\r\n")
				return

			default:
				_, _ = fmt.Fprintf(conn, "500 Unrecognized command\r\n")
			}
		}
	}
}

func newTestProber(timeout time.Duration) *ControlledSMTPProber {
	p := NewControlledSMTPProber("verify.local", "check@verify.local", timeout)
	p.AllowLocalhost = true
	return p
}

func TestControlledSMTPProber_SSRFBlocked(t *testing.T) {
	// In default production mode, AllowLocalhost is false
	prober := NewControlledSMTPProber("verify.local", "check@verify.local", 2*time.Second)
	ctx := context.Background()

	badTargets := []string{
		"127.0.0.1",
		"localhost",
		"169.254.169.254",
		"10.0.0.1",
		"192.168.1.1",
	}

	for _, target := range badTargets {
		resp, err := prober.ProbeMailbox(ctx, target, 25, "check@verify.local", "victim@local.test")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !resp.Inconclusive || !resp.Blocked {
			t.Errorf("expected SSRF target %s to be blocked, got deliverable=%v rejected=%v", target, resp.Deliverable, resp.Rejected)
		}
	}
}

func TestControlledSMTPProber_Deliverable(t *testing.T) {
	server, host, port := startMockSMTPServer(t, standardHandler(250, "2.1.5 Recipient OK", false, tls.Certificate{}))
	defer server.Close()

	prober := newTestProber(2 * time.Second)
	ctx := context.Background()

	resp, err := prober.ProbeMailbox(ctx, host, port, "check@verify.local", "user@mock.smtp.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !resp.Deliverable {
		t.Errorf("expected deliverable = true for 250, got false")
	}
	if resp.Rejected || resp.Inconclusive {
		t.Errorf("expected conclusive deliverable result, got rejected=%v inconclusive=%v", resp.Rejected, resp.Inconclusive)
	}
	if resp.Code != 250 {
		t.Errorf("expected code 250, got %d", resp.Code)
	}
}

func TestControlledSMTPProber_Undeliverable550(t *testing.T) {
	server, host, port := startMockSMTPServer(t, standardHandler(550, "5.1.1 User unknown", false, tls.Certificate{}))
	defer server.Close()

	prober := newTestProber(2 * time.Second)
	ctx := context.Background()

	resp, err := prober.ProbeMailbox(ctx, host, port, "check@verify.local", "ghost@mock.smtp.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !resp.Rejected {
		t.Errorf("expected rejected = true for 550, got false")
	}
	if resp.Deliverable {
		t.Errorf("expected deliverable = false")
	}
	if resp.Code != 550 {
		t.Errorf("expected code 550, got %d", resp.Code)
	}
}

func TestControlledSMTPProber_Greylisting450_ReturnsUnknown(t *testing.T) {
	server, host, port := startMockSMTPServer(t, standardHandler(450, "4.2.0 Greylisted, please retry later", false, tls.Certificate{}))
	defer server.Close()

	prober := newTestProber(2 * time.Second)
	ctx := context.Background()

	resp, err := prober.ProbeMailbox(ctx, host, port, "check@verify.local", "user@mock.smtp.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// CRITICAL SPEC REQUIREMENT: Greylisting maps to INCONCLUSIVE/UNKNOWN
	if !resp.Greylisted {
		t.Errorf("expected greylisted = true")
	}
	if !resp.Inconclusive {
		t.Errorf("expected inconclusive = true for greylisting")
	}
	if resp.Deliverable || resp.Rejected {
		t.Errorf("greylisting must not be reported as deliverable or rejected")
	}
}

func TestControlledSMTPProber_RateLimited421_ReturnsUnknown(t *testing.T) {
	server, host, port := startMockSMTPServer(t, standardHandler(421, "4.7.0 Too many connections, please slow down", false, tls.Certificate{}))
	defer server.Close()

	prober := newTestProber(2 * time.Second)
	// Fast retry for test
	prober.RetryPolicy = RetryPolicy{
		MaxRetries:     1,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     20 * time.Millisecond,
	}

	ctx := context.Background()
	resp, err := prober.ProbeMailbox(ctx, host, port, "check@verify.local", "user@mock.smtp.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !resp.RateLimited {
		t.Errorf("expected rateLimited = true")
	}
	if !resp.Inconclusive {
		t.Errorf("expected inconclusive = true for 421 rate limiting")
	}
	if resp.Deliverable {
		t.Errorf("rate limited response must not be deliverable")
	}
}

func TestControlledSMTPProber_STARTTLS_Upgrade(t *testing.T) {
	cert, _ := generateTestCertificate()
	server, host, port := startMockSMTPServer(t, standardHandler(250, "2.1.5 Encrypted Recipient OK", true, cert))
	defer server.Close()

	prober := newTestProber(2 * time.Second)
	prober.EnableTLS = true
	ctx := context.Background()

	resp, err := prober.ProbeMailbox(ctx, host, port, "check@verify.local", "secure@mock.smtp.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !resp.TLSEnabled {
		t.Errorf("expected TLSEnabled = true after STARTTLS negotiation")
	}
	if !resp.Deliverable {
		t.Errorf("expected deliverable = true over encrypted channel")
	}
}

func TestControlledSMTPProber_TLSFailure_ReturnsUnknown(t *testing.T) {
	// Server advertises STARTTLS but aborts TLS handshake
	tlsFailureHandler := func(conn net.Conn) {
		defer conn.Close()
		reader := bufio.NewReader(conn)
		_, _ = fmt.Fprintf(conn, "220 mock.smtp.local ESMTP\r\n")

		line, _ := reader.ReadString('\n')
		if strings.HasPrefix(strings.ToUpper(line), "EHLO") {
			_, _ = fmt.Fprintf(conn, "250-mock.smtp.local\r\n250-STARTTLS\r\n250 HELP\r\n")
		}

		line, _ = reader.ReadString('\n')
		if strings.HasPrefix(strings.ToUpper(line), "STARTTLS") {
			_, _ = fmt.Fprintf(conn, "220 Ready for TLS\r\n")
			// Close abruptly instead of completing TLS handshake
			return
		}
	}

	server, host, port := startMockSMTPServer(t, tlsFailureHandler)
	defer server.Close()

	prober := newTestProber(2 * time.Second)
	prober.EnableTLS = true
	ctx := context.Background()

	resp, err := prober.ProbeMailbox(ctx, host, port, "check@verify.local", "tls-fail@mock.smtp.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !resp.TLSFailed {
		t.Errorf("expected TLSFailed = true")
	}
	if !resp.Inconclusive {
		t.Errorf("expected inconclusive = true for TLS failure")
	}
	if resp.Deliverable {
		t.Errorf("TLS failure must never be claimed deliverable")
	}
}

func TestControlledSMTPProber_ConnectionTimeout_ReturnsUnknown(t *testing.T) {
	// Server accepts connection but hangs without sending banner
	hangingHandler := func(conn net.Conn) {
		defer conn.Close()
		time.Sleep(500 * time.Millisecond) // Exceeds 50ms command timeout
	}

	server, host, port := startMockSMTPServer(t, hangingHandler)
	defer server.Close()

	prober := newTestProber(50 * time.Millisecond)
	prober.RetryPolicy = RetryPolicy{MaxRetries: 0}
	ctx := context.Background()

	resp, err := prober.ProbeMailbox(ctx, host, port, "check@verify.local", "timeout@mock.smtp.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !resp.Inconclusive {
		t.Errorf("expected inconclusive = true on timeout")
	}
	if resp.Deliverable {
		t.Errorf("timeout must not be deliverable")
	}
}

func TestControlledSMTPProber_ContextCancellation(t *testing.T) {
	server, host, port := startMockSMTPServer(t, standardHandler(250, "OK", false, tls.Certificate{}))
	defer server.Close()

	prober := newTestProber(2 * time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel before invocation

	resp, err := prober.ProbeMailbox(ctx, host, port, "check@verify.local", "user@mock.smtp.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !resp.Inconclusive {
		t.Errorf("expected inconclusive = true when context is cancelled")
	}
}

func TestControlledSMTPProber_ConnectionRefused_ReturnsUnknown(t *testing.T) {
	prober := newTestProber(100 * time.Millisecond)
	prober.RetryPolicy = RetryPolicy{MaxRetries: 0}
	ctx := context.Background()

	// Dial port 1 which is not listening
	resp, err := prober.ProbeMailbox(ctx, "127.0.0.1", 1, "check@verify.local", "refused@mock.smtp.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !resp.Inconclusive {
		t.Errorf("expected inconclusive = true for connection refused")
	}
	if !resp.Blocked {
		t.Errorf("expected blocked = true for connection refused")
	}
}
