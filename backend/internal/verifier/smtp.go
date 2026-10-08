package verifier

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/emailverifierpro/backend/pkg/netsec"
)

var (
	ErrSMTPTimeout     = errors.New("SMTP connection timed out")
	ErrSMTPConnectFail = errors.New("failed to connect to SMTP server")
)

// RetryPolicy defines retry behavior and exponential backoff for transient failures
type RetryPolicy struct {
	MaxRetries     int
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
}

// SMTPResponse captures the diagnostic outcome of a controlled SMTP probe
type SMTPResponse struct {
	Code         int
	Message      string
	Deliverable  bool
	Rejected     bool
	Greylisted   bool
	Inconclusive bool
	Blocked      bool
	TLSFailed    bool
	RateLimited  bool
	TLSEnabled   bool
	DurationMs   float64
}

// SMTPProber interface abstracts SMTP network operations for testing
type SMTPProber interface {
	ProbeMailbox(ctx context.Context, host string, port int, fromEmail, toEmail string) (*SMTPResponse, error)
}

// ControlledSMTPProber executes polite, controlled SMTP handshake validation
type ControlledSMTPProber struct {
	HeloDomain     string
	FromEmail      string
	ConnectTimeout time.Duration
	CommandTimeout time.Duration
	EnableTLS      bool
	AllowLocalhost bool // False in production; true only for local mock tests
	RetryPolicy    RetryPolicy
	DomainLimiter  *DomainLimiter
	Logger         *slog.Logger
}

// NewControlledSMTPProber initializes an SMTP prober with safe defaults
func NewControlledSMTPProber(heloDomain, fromEmail string, timeout time.Duration) *ControlledSMTPProber {
	if heloDomain == "" {
		heloDomain = "verify.emailverifierpro.com"
	}
	if fromEmail == "" {
		fromEmail = "check@verify.emailverifierpro.com"
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &ControlledSMTPProber{
		HeloDomain:     heloDomain,
		FromEmail:      fromEmail,
		ConnectTimeout: timeout,
		CommandTimeout: timeout,
		EnableTLS:      true,
		AllowLocalhost: false,
		RetryPolicy: RetryPolicy{
			MaxRetries:     1, // Conservative retry for transient drops
			InitialBackoff: 100 * time.Millisecond,
			MaxBackoff:     1 * time.Second,
		},
		DomainLimiter: NewDomainLimiter(2, 50*time.Millisecond),
	}
}

// ProbeMailbox performs controlled, non-invasive SMTP handshake with retry backoff and rate limiting
func (p *ControlledSMTPProber) ProbeMailbox(ctx context.Context, host string, port int, fromEmail, toEmail string) (*SMTPResponse, error) {
	start := time.Now()
	if port <= 0 {
		port = 25
	}
	if fromEmail == "" {
		fromEmail = p.FromEmail
	}

	// 1. Acquire domain concurrency slot & rate-limiting delay
	domain := extractDomainFromEmailOrHost(toEmail, host)
	if p.DomainLimiter != nil {
		release, err := p.DomainLimiter.Acquire(ctx, domain)
		if err != nil {
			return &SMTPResponse{
				Inconclusive: true,
				Message:      "domain concurrency/rate limiter cancelled: " + err.Error(),
				DurationMs:   float64(time.Since(start).Microseconds()) / 1000.0,
			}, nil
		}
		defer release()
	}

	var lastResp *SMTPResponse

	// 2. Retry loop with exponential backoff for transient failures
	maxAttempts := p.RetryPolicy.MaxRetries
	if maxAttempts < 0 {
		maxAttempts = 0
	}

	for attempt := 0; attempt <= maxAttempts; attempt++ {
		// Check context cancellation prior to attempt
		if err := ctx.Err(); err != nil {
			return &SMTPResponse{
				Inconclusive: true,
				Message:      "context cancelled before probe: " + err.Error(),
				DurationMs:   float64(time.Since(start).Microseconds()) / 1000.0,
			}, nil
		}

		if p.Logger != nil {
			p.Logger.Debug("smtp_probe_attempt",
				slog.String("host", host),
				slog.Int("port", port),
				slog.Int("attempt", attempt+1),
				slog.String("recipient", toEmail),
			)
		}

		resp := p.executeSingleProbe(ctx, host, port, fromEmail, toEmail, start)
		lastResp = resp

		// Conclusive outcomes: Deliverable (250) or definitive Hard Bounce (550)
		if resp.Deliverable || resp.Rejected {
			return resp, nil
		}

		// Greylisting (450) is deliberate temporary MTA delay; immediate retries are bad etiquette
		if resp.Greylisted {
			return resp, nil
		}

		// TLS failure should not be blindly retried without TLS
		if resp.TLSFailed {
			return resp, nil
		}

		// If transient failure and more attempts available, execute exponential backoff
		if attempt < maxAttempts {
			backoff := p.RetryPolicy.InitialBackoff * (1 << attempt)
			if p.RetryPolicy.MaxBackoff > 0 && backoff > p.RetryPolicy.MaxBackoff {
				backoff = p.RetryPolicy.MaxBackoff
			}

			if p.Logger != nil {
				p.Logger.Info("smtp_probe_retry_backoff",
					slog.String("host", host),
					slog.Duration("backoff", backoff),
					slog.Int("next_attempt", attempt+2),
				)
			}

			select {
			case <-ctx.Done():
				return &SMTPResponse{
					Inconclusive: true,
					Message:      "context cancelled during retry backoff: " + ctx.Err().Error(),
					DurationMs:   float64(time.Since(start).Microseconds()) / 1000.0,
				}, nil
			case <-time.After(backoff):
			}
		}
	}

	return lastResp, nil
}

// executeSingleProbe executes one atomic SMTP handshake up to RCPT TO
func (p *ControlledSMTPProber) executeSingleProbe(ctx context.Context, host string, port int, fromEmail, toEmail string, start time.Time) *SMTPResponse {
	// SSRF Protection: Ensure target host does not resolve to private/loopback/cloud metadata IP (unless AllowLocalhost is true in test)
	if !p.AllowLocalhost {
		if err := netsec.ValidateTargetHost(ctx, host); err != nil {
			return &SMTPResponse{
				Inconclusive: true,
				Blocked:      true,
				Message:      fmt.Sprintf("SSRF protection: %v", err),
				DurationMs:   float64(time.Since(start).Microseconds()) / 1000.0,
			}
		}
	}

	addr := fmt.Sprintf("%s:%d", host, port)
	dialer := &net.Dialer{Timeout: p.ConnectTimeout}

	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		lowerErr := strings.ToLower(err.Error())
		isRefused := strings.Contains(lowerErr, "refused")
		isTimeout := strings.Contains(lowerErr, "timeout") || strings.Contains(lowerErr, "deadline")

		return &SMTPResponse{
			Inconclusive: true,
			Blocked:      isRefused || isTimeout,
			Message:      fmt.Sprintf("TCP dial error: %v", err),
			DurationMs:   float64(time.Since(start).Microseconds()) / 1000.0,
		}
	}
	defer conn.Close()

	// Apply initial command timeout
	_ = conn.SetDeadline(time.Now().Add(p.CommandTimeout))
	reader := bufio.NewReader(conn)

	// 1. Read initial 220 banner
	code, msg, err := readSMTPReply(reader)
	if err != nil || code != 220 {
		return &SMTPResponse{
			Code:         code,
			Inconclusive: true,
			Blocked:      code >= 550,
			Message:      fmt.Sprintf("Invalid banner (%d): %s", code, msg),
			DurationMs:   float64(time.Since(start).Microseconds()) / 1000.0,
		}
	}

	// 2. Send EHLO
	_ = conn.SetDeadline(time.Now().Add(p.CommandTimeout))
	if err := sendSMTPCommand(conn, fmt.Sprintf("EHLO %s", p.HeloDomain)); err != nil {
		return conclusiveOrUnknown(0, "EHLO send error: "+err.Error(), start)
	}

	code, ehloReply, err := readSMTPReply(reader)
	if err != nil || code >= 400 {
		// Fallback to HELO if EHLO rejected
		_ = conn.SetDeadline(time.Now().Add(p.CommandTimeout))
		_ = sendSMTPCommand(conn, fmt.Sprintf("HELO %s", p.HeloDomain))
		code, ehloReply, _ = readSMTPReply(reader)
	}

	// 3. Opportunistic STARTTLS upgrade if advertised & enabled
	hasTLS := strings.Contains(strings.ToUpper(ehloReply), "STARTTLS")
	tlsActive := false

	if p.EnableTLS && hasTLS {
		_ = conn.SetDeadline(time.Now().Add(p.CommandTimeout))
		if err := sendSMTPCommand(conn, "STARTTLS"); err == nil {
			tlsCode, _, tlsErr := readSMTPReply(reader)
			if tlsErr == nil && tlsCode == 220 {
				tlsConn := tls.Client(conn, &tls.Config{
					ServerName:         host,
					InsecureSkipVerify: true, // For diagnostic mail server probe
				})

				_ = tlsConn.SetDeadline(time.Now().Add(p.CommandTimeout))
				if err := tlsConn.HandshakeContext(ctx); err != nil {
					// TLS failed; do not invent mailbox existence
					return &SMTPResponse{
						Code:         0,
						Inconclusive: true,
						TLSFailed:    true,
						Message:      fmt.Sprintf("TLS handshake failed: %v", err),
						DurationMs:   float64(time.Since(start).Microseconds()) / 1000.0,
					}
				}

				// Switch to encrypted connection
				conn = tlsConn
				reader = bufio.NewReader(conn)
				tlsActive = true

				// Re-issue EHLO over encrypted channel as required by RFC 3207
				_ = conn.SetDeadline(time.Now().Add(p.CommandTimeout))
				_ = sendSMTPCommand(conn, fmt.Sprintf("EHLO %s", p.HeloDomain))
				_, _, _ = readSMTPReply(reader)
			}
		}
	}

	// 4. Send MAIL FROM
	_ = conn.SetDeadline(time.Now().Add(p.CommandTimeout))
	if err := sendSMTPCommand(conn, fmt.Sprintf("MAIL FROM:<%s>", fromEmail)); err != nil {
		return conclusiveOrUnknown(0, "MAIL FROM send error: "+err.Error(), start)
	}
	code, msg, err = readSMTPReply(reader)
	if err != nil || code >= 400 {
		resp := parseSMTPStatus(code, msg, start)
		resp.TLSEnabled = tlsActive
		return resp
	}

	// 5. Send RCPT TO (Critical non-invasive verification step)
	_ = conn.SetDeadline(time.Now().Add(p.CommandTimeout))
	if err := sendSMTPCommand(conn, fmt.Sprintf("RCPT TO:<%s>", toEmail)); err != nil {
		return conclusiveOrUnknown(0, "RCPT TO send error: "+err.Error(), start)
	}
	code, msg, err = readSMTPReply(reader)

	// 6. Graceful Session Termination (RSET & QUIT)
	_ = conn.SetDeadline(time.Now().Add(p.CommandTimeout))
	_ = sendSMTPCommand(conn, "RSET")
	_ = sendSMTPCommand(conn, "QUIT")

	resp := parseSMTPStatus(code, msg, start)
	resp.TLSEnabled = tlsActive
	return resp
}

func parseSMTPStatus(code int, msg string, start time.Time) *SMTPResponse {
	duration := float64(time.Since(start).Microseconds()) / 1000.0
	resp := &SMTPResponse{
		Code:       code,
		Message:    msg,
		DurationMs: duration,
	}

	switch {
	// 250 / 251: Requested mail action okay, recipient exists
	case code == 250 || code == 251:
		resp.Deliverable = true

	// 550, 551, 552, 553, 554: Permanent mailbox failures
	case code >= 550 && code <= 554:
		lowerMsg := strings.ToLower(msg)
		// Check for anti-spam blocks or blacklisting
		if strings.Contains(lowerMsg, "spam") || strings.Contains(lowerMsg, "block") || strings.Contains(lowerMsg, "rbl") || strings.Contains(lowerMsg, "dnsbl") {
			resp.Inconclusive = true
			resp.Blocked = true
		} else {
			resp.Rejected = true
		}

	// 450, 451, 452: Greylisting or temporary mailbox busy
	case code >= 450 && code <= 452:
		resp.Greylisted = true
		resp.Inconclusive = true

	// 421: Service temporarily unavailable / rate limit exceeded
	case code == 421:
		resp.RateLimited = true
		resp.Inconclusive = true
		resp.Blocked = true

	default:
		resp.Inconclusive = true
	}

	return resp
}

func conclusiveOrUnknown(code int, msg string, start time.Time) *SMTPResponse {
	return &SMTPResponse{
		Code:         code,
		Message:      msg,
		Inconclusive: true,
		DurationMs:   float64(time.Since(start).Microseconds()) / 1000.0,
	}
}

func sendSMTPCommand(conn net.Conn, cmd string) error {
	_, err := fmt.Fprintf(conn, "%s\r\n", cmd)
	return err
}

func readSMTPReply(reader *bufio.Reader) (int, string, error) {
	var lines []string
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return 0, "", err
		}
		line = strings.TrimRight(line, "\r\n")
		lines = append(lines, line)

		// Multi-line reply RFC standard: "250-..." vs last line "250 ..."
		if len(line) >= 4 && line[3] == ' ' {
			break
		}
		if len(line) < 4 {
			break
		}
	}

	if len(lines) == 0 || len(lines[len(lines)-1]) < 3 {
		return 0, "", errors.New("empty SMTP reply")
	}

	lastLine := lines[len(lines)-1]
	code, err := strconv.Atoi(lastLine[:3])
	if err != nil {
		return 0, "", fmt.Errorf("invalid SMTP status code: %w", err)
	}

	return code, strings.Join(lines, " "), nil
}

func extractDomainFromEmailOrHost(email, host string) string {
	if idx := strings.Index(email, "@"); idx != -1 {
		return strings.ToLower(strings.TrimSpace(email[idx+1:]))
	}
	return strings.ToLower(strings.TrimSpace(host))
}
