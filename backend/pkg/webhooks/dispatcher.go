package webhooks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/emailverifierpro/backend/pkg/netsec"
)

// DispatcherConfig tunes retry intervals, circuit breakers, and timeouts
type DispatcherConfig struct {
	MaxAttempts               int
	HTTPTimeout               time.Duration
	CircuitBreakerMaxFailures int
	SignatureToleranceSeconds int64
	AllowLocalhost            bool // Only true for local unit tests; false in production
}

// DefaultConfig provides recommended production settings
func DefaultConfig() DispatcherConfig {
	return DispatcherConfig{
		MaxAttempts:               5,
		HTTPTimeout:               10 * time.Second,
		CircuitBreakerMaxFailures: 10,
		SignatureToleranceSeconds: 300,
		AllowLocalhost:            false,
	}
}

// TestConfig provides settings with localhost allowed for integration testing
func TestConfig() DispatcherConfig {
	cfg := DefaultConfig()
	cfg.AllowLocalhost = true
	return cfg
}

// Service provides webhook management, lifecycle dispatching, and manual retry
type Service interface {
	CreateWebhook(ctx context.Context, userID string, req CreateWebhookRequest) (*CreateWebhookResponse, error)
	ListWebhooks(ctx context.Context, userID string) ([]WebhookDTO, error)
	GetWebhook(ctx context.Context, userID, id string) (*WebhookDTO, error)
	UpdateWebhook(ctx context.Context, userID, id string, req UpdateWebhookRequest) (*WebhookDTO, error)
	DeleteWebhook(ctx context.Context, userID, id string) error
	RotateSecret(ctx context.Context, userID, id string) (*RotateSecretResponse, error)

	Dispatch(ctx context.Context, userID string, event string, data interface{}) error
	Deliver(ctx context.Context, wh *Webhook, event string, eventID string, data interface{}, attempt int) (*WebhookDelivery, error)
	ManualRetry(ctx context.Context, userID, deliveryID string) (*WebhookDelivery, error)
	SendTestPing(ctx context.Context, userID, webhookID string) (*WebhookDelivery, error)

	ListDeliveries(ctx context.Context, userID, webhookID string, limit, offset int) ([]*WebhookDelivery, int, error)
	GetDelivery(ctx context.Context, userID, deliveryID string) (*WebhookDelivery, error)
}

// DefaultService implements the webhook Dispatcher & Service
type DefaultService struct {
	cfg        DispatcherConfig
	store      Store
	httpClient *http.Client
}

// NewService initializes a Webhook Service
func NewService(store Store, cfg DispatcherConfig) *DefaultService {
	if store == nil {
		store = NewMemoryStore()
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 5
	}
	if cfg.HTTPTimeout <= 0 {
		cfg.HTTPTimeout = 10 * time.Second
	}
	if cfg.CircuitBreakerMaxFailures <= 0 {
		cfg.CircuitBreakerMaxFailures = 10
	}

	return &DefaultService{
		cfg:   cfg,
		store: store,
		httpClient: &http.Client{
			Timeout: cfg.HTTPTimeout,
		},
	}
}

// CalculateBackoff computes exponential backoff for a given attempt
// Attempt 1: 5s, Attempt 2: 30s, Attempt 3: 2m, Attempt 4: 15m, Attempt 5: 1h
func CalculateBackoff(attempt int) time.Duration {
	switch attempt {
	case 1:
		return 5 * time.Second
	case 2:
		return 30 * time.Second
	case 3:
		return 2 * time.Minute
	case 4:
		return 15 * time.Minute
	default:
		return 1 * time.Hour
	}
}

// ValidateWebhookURL ensures URL is well-formed http or https and does not resolve to private/internal/cloud metadata IPs
func ValidateWebhookURL(targetURL string, allowLocalhost bool) error {
	trimmed := strings.TrimSpace(targetURL)
	if trimmed == "" {
		return ErrInvalidURL
	}

	parsed, err := url.ParseRequestURI(trimmed)
	if err != nil {
		return ErrInvalidURL
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return ErrInvalidURL
	}

	if parsed.Host == "" {
		return ErrInvalidURL
	}

	// SSRF Protection: verify host is not private, loopback, or metadata (unless allowLocalhost is enabled)
	if !allowLocalhost {
		if err := netsec.ValidateWebhookURLForSSRF(context.Background(), targetURL); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidURL, err)
		}
	}

	return nil
}

// CreateWebhook registers a new customer webhook endpoint and generates signing secret
func (s *DefaultService) CreateWebhook(ctx context.Context, userID string, req CreateWebhookRequest) (*CreateWebhookResponse, error) {
	if err := ValidateWebhookURL(req.URL, s.cfg.AllowLocalhost); err != nil {
		return nil, err
	}

	events := req.Events
	if len(events) == 0 {
		events = AllSupportedEvents
	} else {
		for _, e := range events {
			if !IsValidEvent(e) {
				return nil, fmt.Errorf("%w: %s", ErrInvalidEvent, e)
			}
		}
	}

	secret, err := GenerateSecret()
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	wh := &Webhook{
		ID:           GenerateWebhookID(),
		UserID:       userID,
		URL:          strings.TrimSpace(req.URL),
		Secret:       secret,
		Events:       events,
		IsActive:     true,
		FailureCount: 0,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.store.CreateWebhook(ctx, wh); err != nil {
		return nil, err
	}

	return &CreateWebhookResponse{
		Success: true,
		Webhook: wh.ToDTO(),
		Secret:  secret,
		Warning: "Store this webhook signing secret securely. It will never be displayed again.",
	}, nil
}

// ListWebhooks returns all registered endpoints for a user with secrets strictly hidden
func (s *DefaultService) ListWebhooks(ctx context.Context, userID string) ([]WebhookDTO, error) {
	webhooks, err := s.store.ListWebhooksByUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	dtos := make([]WebhookDTO, len(webhooks))
	for i, w := range webhooks {
		dtos[i] = w.ToDTO()
	}
	return dtos, nil
}

// GetWebhook returns a single webhook endpoint without revealing the secret
func (s *DefaultService) GetWebhook(ctx context.Context, userID, id string) (*WebhookDTO, error) {
	wh, err := s.store.GetWebhook(ctx, id)
	if err != nil {
		return nil, err
	}
	if wh.UserID != userID {
		return nil, ErrUnauthorizedAccess
	}
	dto := wh.ToDTO()
	return &dto, nil
}

// UpdateWebhook modifies webhook settings (URL, events, or re-enabling active status)
func (s *DefaultService) UpdateWebhook(ctx context.Context, userID, id string, req UpdateWebhookRequest) (*WebhookDTO, error) {
	wh, err := s.store.GetWebhook(ctx, id)
	if err != nil {
		return nil, err
	}
	if wh.UserID != userID {
		return nil, ErrUnauthorizedAccess
	}

	if req.URL != nil {
		if err := ValidateWebhookURL(*req.URL, s.cfg.AllowLocalhost); err != nil {
			return nil, err
		}
		wh.URL = strings.TrimSpace(*req.URL)
	}

	if req.Events != nil {
		for _, e := range *req.Events {
			if !IsValidEvent(e) {
				return nil, fmt.Errorf("%w: %s", ErrInvalidEvent, e)
			}
		}
		wh.Events = *req.Events
	}

	if req.IsActive != nil {
		wh.IsActive = *req.IsActive
		if *req.IsActive {
			wh.DisabledReason = ""
			wh.FailureCount = 0
		}
	}

	if err := s.store.UpdateWebhook(ctx, wh); err != nil {
		return nil, err
	}

	dto := wh.ToDTO()
	return &dto, nil
}

// DeleteWebhook removes an endpoint
func (s *DefaultService) DeleteWebhook(ctx context.Context, userID, id string) error {
	return s.store.DeleteWebhook(ctx, userID, id)
}

// RotateSecret replaces the signing secret and returns the new secret ONCE
func (s *DefaultService) RotateSecret(ctx context.Context, userID, id string) (*RotateSecretResponse, error) {
	wh, err := s.store.GetWebhook(ctx, id)
	if err != nil {
		return nil, err
	}
	if wh.UserID != userID {
		return nil, ErrUnauthorizedAccess
	}

	newSecret, err := GenerateSecret()
	if err != nil {
		return nil, err
	}

	if err := s.store.RotateSecret(ctx, userID, id, newSecret); err != nil {
		return nil, err
	}

	updated, err := s.store.GetWebhook(ctx, id)
	if err != nil {
		return nil, err
	}

	return &RotateSecretResponse{
		Success: true,
		Webhook: updated.ToDTO(),
		Secret:  newSecret,
		Warning: "Old signing secret was immediately revoked. Update your endpoint verification configuration.",
	}, nil
}

// Dispatch broadcasts an event asynchronously to all active webhook subscribers of the user
func (s *DefaultService) Dispatch(ctx context.Context, userID string, event string, data interface{}) error {
	if !IsValidEvent(event) {
		return fmt.Errorf("%w: %s", ErrInvalidEvent, event)
	}

	webhooks, err := s.store.ListWebhooksByUser(ctx, userID)
	if err != nil {
		return err
	}

	for _, wh := range webhooks {
		if !wh.IsActive {
			continue
		}

		// Check if webhook is subscribed to this event
		subscribed := false
		for _, e := range wh.Events {
			if e == event || e == "*" {
				subscribed = true
				break
			}
		}
		if !subscribed {
			continue
		}

		eventID := GenerateEventID()

		// Deliver asynchronously to not block API request threads
		go func(targetWh Webhook, ev, evID string, payloadData interface{}) {
			deliverCtx, cancel := context.WithTimeout(context.Background(), s.cfg.HTTPTimeout+2*time.Second)
			defer cancel()
			_, _ = s.Deliver(deliverCtx, &targetWh, ev, evID, payloadData, 1)
		}(*wh, event, eventID, data)
	}

	return nil
}

// Deliver executes an HTTP POST delivery to a webhook endpoint with signing and retry recording
func (s *DefaultService) Deliver(ctx context.Context, wh *Webhook, event string, eventID string, data interface{}, attempt int) (*WebhookDelivery, error) {
	now := time.Now().UTC()
	timestamp := now.Unix()

	eventPayload := EventPayload{
		ID:        eventID,
		Event:     event,
		Timestamp: timestamp,
		Data:      data,
	}

	payloadBytes, err := json.Marshal(eventPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal webhook payload: %w", err)
	}

	signatureHeader := SignPayload(wh.Secret, timestamp, payloadBytes)
	deliveryID := GenerateDeliveryID()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, wh.URL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create http request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "EmailVerifierPro-Webhooks/1.0")
	req.Header.Set("X-Verifier-Event-ID", eventID)
	req.Header.Set("X-Verifier-Event", event)
	req.Header.Set("X-Verifier-Signature", signatureHeader)
	req.Header.Set("Idempotency-Key", eventID)

	startTime := time.Now()
	resp, reqErr := s.httpClient.Do(req)
	durationMs := int(time.Since(startTime).Milliseconds())

	delivery := &WebhookDelivery{
		ID:                 deliveryID,
		WebhookID:          wh.ID,
		UserID:             wh.UserID,
		Event:              event,
		EventID:            eventID,
		Payload:            eventPayload,
		DeliveryDurationMs: durationMs,
		Attempt:            attempt,
		MaxAttempts:        s.cfg.MaxAttempts,
		CreatedAt:          now,
	}

	if reqErr != nil {
		// Connection failed or timed out
		delivery.ResponseStatus = 0
		delivery.ErrorMessage = reqErr.Error()
		delivery.ResponseBody = ""

		s.handleDeliveryFailure(ctx, wh, delivery, attempt)
		_ = s.store.CreateDelivery(ctx, delivery)
		return delivery, reqErr
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	delivery.ResponseStatus = resp.StatusCode
	delivery.ResponseBody = string(bodyBytes)

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		// Delivery successful
		delivery.Status = DeliveryStatusDelivered
		delivery.ErrorMessage = ""
		_ = s.store.ResetFailure(ctx, wh.ID)
		_ = s.store.CreateDelivery(ctx, delivery)

		slog.Info("webhook_delivered",
			"webhook_id", wh.ID,
			"event", event,
			"status_code", resp.StatusCode,
			"duration_ms", durationMs,
		)
		return delivery, nil
	}

	// Non-2xx response from receiver
	delivery.ErrorMessage = fmt.Sprintf("Remote endpoint returned HTTP %d", resp.StatusCode)
	s.handleDeliveryFailure(ctx, wh, delivery, attempt)
	_ = s.store.CreateDelivery(ctx, delivery)

	return delivery, nil
}

func (s *DefaultService) handleDeliveryFailure(ctx context.Context, wh *Webhook, d *WebhookDelivery, attempt int) {
	if attempt < s.cfg.MaxAttempts {
		d.Status = DeliveryStatusRetrying
		backoff := CalculateBackoff(attempt)
		nextRetry := time.Now().UTC().Add(backoff)
		d.NextRetryAt = &nextRetry
	} else {
		d.Status = DeliveryStatusFailed
		d.NextRetryAt = nil
	}

	// Circuit breaker: track consecutive failures
	autoDisabled, _ := s.store.IncrementFailure(ctx, wh.ID, s.cfg.CircuitBreakerMaxFailures)
	if autoDisabled {
		slog.Warn("webhook_circuit_breaker_tripped",
			"webhook_id", wh.ID,
			"url", wh.URL,
			"consecutive_failures", s.cfg.CircuitBreakerMaxFailures,
		)
	}
}

// ManualRetry re-executes a failed or retrying webhook delivery on demand
func (s *DefaultService) ManualRetry(ctx context.Context, userID, deliveryID string) (*WebhookDelivery, error) {
	d, err := s.store.GetDelivery(ctx, deliveryID)
	if err != nil {
		return nil, err
	}
	if d.UserID != userID {
		return nil, ErrUnauthorizedAccess
	}

	wh, err := s.store.GetWebhook(ctx, d.WebhookID)
	if err != nil {
		return nil, err
	}

	// Trigger next attempt
	newAttempt := d.Attempt + 1
	retryDeliv, err := s.Deliver(ctx, wh, d.Event, d.EventID, d.Payload, newAttempt)
	if retryDeliv != nil {
		// Mark old delivery updated if now delivered
		if retryDeliv.Status == DeliveryStatusDelivered {
			d.Status = DeliveryStatusDelivered
			d.NextRetryAt = nil
			_ = s.store.UpdateDelivery(ctx, d)
		}
	}
	return retryDeliv, err
}

// SendTestPing dispatches a mock ping event to verify consumer receiver configuration
func (s *DefaultService) SendTestPing(ctx context.Context, userID, webhookID string) (*WebhookDelivery, error) {
	wh, err := s.store.GetWebhook(ctx, webhookID)
	if err != nil {
		return nil, err
	}
	if wh.UserID != userID {
		return nil, ErrUnauthorizedAccess
	}

	eventID := GenerateEventID()
	pingData := map[string]interface{}{
		"ping":       true,
		"message":    "This is a test notification from Email Verifier Pro",
		"timestamp":  time.Now().UTC().Format(time.RFC3339),
		"webhook_id": wh.ID,
	}

	return s.Deliver(ctx, wh, "verification.completed", eventID, pingData, 1)
}

// ListDeliveries retrieves delivery log history
func (s *DefaultService) ListDeliveries(ctx context.Context, userID, webhookID string, limit, offset int) ([]*WebhookDelivery, int, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	if webhookID != "" {
		wh, err := s.store.GetWebhook(ctx, webhookID)
		if err != nil {
			return nil, 0, err
		}
		if wh.UserID != userID {
			return nil, 0, ErrUnauthorizedAccess
		}
		return s.store.ListDeliveriesByWebhook(ctx, webhookID, limit, offset)
	}

	return s.store.ListDeliveriesByUser(ctx, userID, limit, offset)
}

// GetDelivery retrieves a single delivery log by ID
func (s *DefaultService) GetDelivery(ctx context.Context, userID, deliveryID string) (*WebhookDelivery, error) {
	d, err := s.store.GetDelivery(ctx, deliveryID)
	if err != nil {
		return nil, err
	}
	if d.UserID != userID {
		return nil, ErrUnauthorizedAccess
	}
	return d, nil
}
