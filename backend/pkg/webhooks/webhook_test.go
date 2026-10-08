package webhooks

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWebhooks_SecretAndSignatureVerification(t *testing.T) {
	secret, err := GenerateSecret()
	if err != nil {
		t.Fatalf("failed to generate secret: %v", err)
	}

	if !strings.HasPrefix(secret, "whsec_") {
		t.Fatalf("expected secret to start with 'whsec_', got %s", secret)
	}

	payload := []byte(`{"id":"evt_123","event":"verification.completed","data":{"email":"test@example.com"}}`)
	timestamp := time.Now().Unix()

	// 1. Valid signature
	sigHeader := SignPayload(secret, timestamp, payload)
	if !strings.Contains(sigHeader, "t=") || !strings.Contains(sigHeader, "v1=") {
		t.Fatalf("invalid signature header format: %s", sigHeader)
	}

	if !VerifySignature(secret, sigHeader, payload, 300) {
		t.Errorf("expected signature verification to pass")
	}

	// 2. Tampered payload fails
	tamperedPayload := []byte(`{"id":"evt_123","event":"verification.completed","data":{"email":"hacked@example.com"}}`)
	if VerifySignature(secret, sigHeader, tamperedPayload, 300) {
		t.Errorf("expected tampered payload to fail verification")
	}

	// 3. Wrong secret fails
	wrongSecret := "whsec_000000000000000000000000000000000000000000000000"
	if VerifySignature(wrongSecret, sigHeader, payload, 300) {
		t.Errorf("expected wrong secret to fail verification")
	}

	// 4. Replay attack with expired timestamp (> 300s) fails
	oldTimestamp := time.Now().Unix() - 500
	oldSigHeader := SignPayload(secret, oldTimestamp, payload)
	if VerifySignature(secret, oldSigHeader, payload, 300) {
		t.Errorf("expected expired timestamp to fail verification due to replay attack protection")
	}
}

func TestWebhooks_ExponentialBackoff(t *testing.T) {
	b1 := CalculateBackoff(1)
	b2 := CalculateBackoff(2)
	b3 := CalculateBackoff(3)
	b4 := CalculateBackoff(4)
	b5 := CalculateBackoff(5)

	if b1 != 5*time.Second {
		t.Errorf("expected attempt 1 to be 5s, got %v", b1)
	}
	if b2 != 30*time.Second {
		t.Errorf("expected attempt 2 to be 30s, got %v", b2)
	}
	if b3 != 2*time.Minute {
		t.Errorf("expected attempt 3 to be 2m, got %v", b3)
	}
	if b4 != 15*time.Minute {
		t.Errorf("expected attempt 4 to be 15m, got %v", b4)
	}
	if b5 != 1*time.Hour {
		t.Errorf("expected attempt 5 to be 1h, got %v", b5)
	}
}

func TestWebhooks_SecretNeverExposedInDTO(t *testing.T) {
	store := NewMemoryStore()
	svc := NewService(store, DefaultConfig())
	ctx := context.Background()

	created, err := svc.CreateWebhook(ctx, "usr_100", CreateWebhookRequest{
		URL:    "https://example.com/webhook",
		Events: []string{EventVerificationCompleted, EventBulkCompleted},
	})
	if err != nil {
		t.Fatalf("failed to create webhook: %v", err)
	}

	if created.Secret == "" {
		t.Errorf("expected raw secret to be returned once upon creation")
	}

	// 1. Ensure DTO JSON serialization does not contain secret
	dtoBytes, err := json.Marshal(created.Webhook)
	if err != nil {
		t.Fatalf("failed to marshal DTO: %v", err)
	}
	if strings.Contains(string(dtoBytes), "secret") || strings.Contains(string(dtoBytes), created.Secret) {
		t.Fatalf("secret leaked in WebhookDTO JSON: %s", string(dtoBytes))
	}

	// 2. Fetching webhook via GetWebhook returns DTO without secret
	fetched, err := svc.GetWebhook(ctx, "usr_100", created.Webhook.ID)
	if err != nil {
		t.Fatalf("failed to get webhook: %v", err)
	}
	fetchedBytes, _ := json.Marshal(fetched)
	if strings.Contains(string(fetchedBytes), created.Secret) {
		t.Fatalf("secret leaked in GetWebhook response: %s", string(fetchedBytes))
	}

	// 3. Listing webhooks returns DTOs without secrets
	listed, err := svc.ListWebhooks(ctx, "usr_100")
	if err != nil {
		t.Fatalf("failed to list webhooks: %v", err)
	}
	listedBytes, _ := json.Marshal(listed)
	if strings.Contains(string(listedBytes), created.Secret) {
		t.Fatalf("secret leaked in ListWebhooks response: %s", string(listedBytes))
	}
}

func TestWebhooks_SuccessfulDeliveryAndRetry(t *testing.T) {
	var receivedCount int32
	var receivedSigHeader string
	var receivedEventID string

	// Create test server representing consumer webhook listener
	receiverServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&receivedCount, 1)
		receivedSigHeader = r.Header.Get("X-Verifier-Signature")
		receivedEventID = r.Header.Get("X-Verifier-Event-ID")

		if r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"received": true}`))
	}))
	defer receiverServer.Close()

	store := NewMemoryStore()
	svc := NewService(store, TestConfig())
	ctx := context.Background()

	created, err := svc.CreateWebhook(ctx, "usr_deliver_test", CreateWebhookRequest{
		URL:    receiverServer.URL,
		Events: []string{EventVerificationCompleted},
	})
	if err != nil {
		t.Fatalf("failed to create webhook: %v", err)
	}

	wh, err := store.GetWebhook(ctx, created.Webhook.ID)
	if err != nil {
		t.Fatalf("failed to get stored webhook: %v", err)
	}

	eventID := GenerateEventID()
	delivery, err := svc.Deliver(ctx, wh, EventVerificationCompleted, eventID, map[string]string{
		"email":  "customer@example.com",
		"status": "deliverable",
	}, 1)

	if err != nil {
		t.Fatalf("expected successful delivery, got error: %v", err)
	}

	if delivery.Status != DeliveryStatusDelivered {
		t.Errorf("expected status 'delivered', got %s", delivery.Status)
	}
	if delivery.ResponseStatus != http.StatusOK {
		t.Errorf("expected response status 200, got %d", delivery.ResponseStatus)
	}
	if atomic.LoadInt32(&receivedCount) != 1 {
		t.Errorf("expected receiver to receive 1 delivery")
	}
	if receivedSigHeader == "" {
		t.Errorf("expected X-Verifier-Signature header")
	}
	if receivedEventID != eventID {
		t.Errorf("expected event ID %s, got %s", eventID, receivedEventID)
	}
}

func TestWebhooks_CircuitBreaker_AutoDisable(t *testing.T) {
	// Failing receiver endpoint (500 Internal Server Error)
	failingServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("server crashed"))
	}))
	defer failingServer.Close()

	store := NewMemoryStore()
	cfg := TestConfig()
	cfg.CircuitBreakerMaxFailures = 3 // Trip after 3 consecutive failures for fast test
	svc := NewService(store, cfg)
	ctx := context.Background()

	created, err := svc.CreateWebhook(ctx, "usr_cb_test", CreateWebhookRequest{
		URL:    failingServer.URL,
		Events: []string{EventVerificationCompleted},
	})
	if err != nil {
		t.Fatalf("failed to create webhook: %v", err)
	}

	wh, _ := store.GetWebhook(ctx, created.Webhook.ID)

	// Simulate 3 failures
	for i := 1; i <= 3; i++ {
		_, _ = svc.Deliver(ctx, wh, EventVerificationCompleted, GenerateEventID(), map[string]string{"email": "fail@test.com"}, 1)
	}

	updated, err := store.GetWebhook(ctx, created.Webhook.ID)
	if err != nil {
		t.Fatalf("failed to get webhook: %v", err)
	}

	if updated.IsActive {
		t.Errorf("expected webhook to be auto-disabled after 3 failures")
	}
	if updated.DisabledReason == "" {
		t.Errorf("expected disabled_reason to be populated")
	}
}

func TestWebhooks_ManualRetry(t *testing.T) {
	shouldFail := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if shouldFail {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok now"))
	}))
	defer server.Close()

	store := NewMemoryStore()
	svc := NewService(store, TestConfig())
	ctx := context.Background()

	created, _ := svc.CreateWebhook(ctx, "usr_retry", CreateWebhookRequest{
		URL: server.URL,
	})
	wh, _ := store.GetWebhook(ctx, created.Webhook.ID)

	// Initial delivery fails
	initialDeliv, _ := svc.Deliver(ctx, wh, EventVerificationCompleted, GenerateEventID(), map[string]string{"data": "test"}, 1)
	if initialDeliv.Status != DeliveryStatusRetrying {
		t.Fatalf("expected retrying status, got %s", initialDeliv.Status)
	}

	// Server recovers
	shouldFail = false

	// Execute manual retry
	retried, err := svc.ManualRetry(ctx, "usr_retry", initialDeliv.ID)
	if err != nil {
		t.Fatalf("expected successful manual retry: %v", err)
	}

	if retried.Status != DeliveryStatusDelivered {
		t.Errorf("expected status 'delivered' after manual retry, got %s", retried.Status)
	}
	if retried.Attempt != 2 {
		t.Errorf("expected attempt 2, got %d", retried.Attempt)
	}
}

func TestWebhooks_SSRFBlocked(t *testing.T) {
	store := NewMemoryStore()
	// In default production configuration, localhost and internal IPs must be strictly rejected
	svc := NewService(store, DefaultConfig())
	ctx := context.Background()

	badURLs := []string{
		"http://127.0.0.1:8080/hook",
		"http://localhost:3000/hook",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/webhook",
		"http://192.168.1.1/webhook",
	}

	for _, badURL := range badURLs {
		_, err := svc.CreateWebhook(ctx, "usr_ssrf_attacker", CreateWebhookRequest{
			URL: badURL,
		})
		if err == nil {
			t.Errorf("expected SSRF error when creating webhook with %s, got nil", badURL)
		}
	}
}

