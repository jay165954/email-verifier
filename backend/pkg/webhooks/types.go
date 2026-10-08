package webhooks

import (
	"errors"
	"time"
)

// Standard Webhook Events
const (
	EventVerificationCompleted = "verification.completed"
	EventBulkCompleted         = "bulk.completed"
	EventVerificationFailed    = "verification.failed"
	EventDomainChanged         = "domain.changed"
	EventCreditsLow            = "credits.low"
)

// Delivery Statuses
const (
	DeliveryStatusDelivered = "delivered"
	DeliveryStatusFailed    = "failed"
	DeliveryStatusRetrying  = "retrying"
)

var (
	ErrWebhookNotFound    = errors.New("webhook endpoint not found")
	ErrDeliveryNotFound   = errors.New("webhook delivery not found")
	ErrUnauthorizedAccess = errors.New("unauthorized access to webhook resource")
	ErrInvalidEvent       = errors.New("invalid or unsupported webhook event type")
	ErrInvalidURL         = errors.New("invalid webhook URL (must be valid http or https URL)")
	ErrWebhookDisabled    = errors.New("webhook is currently disabled")
)

// AllSupportedEvents lists valid events that users can subscribe to
var AllSupportedEvents = []string{
	EventVerificationCompleted,
	EventBulkCompleted,
	EventVerificationFailed,
	EventDomainChanged,
	EventCreditsLow,
}

// IsValidEvent checks if the event name is recognized
func IsValidEvent(event string) bool {
	for _, e := range AllSupportedEvents {
		if e == event {
			return true
		}
	}
	return false
}

// Webhook represents a registered customer webhook endpoint
type Webhook struct {
	ID             string    `json:"id"`
	UserID         string    `json:"user_id"`
	URL            string    `json:"url"`
	Secret         string    `json:"-"` // Never expose webhook secret in JSON!
	Events         []string  `json:"events"`
	IsActive       bool      `json:"is_active"`
	FailureCount   int       `json:"failure_count"`
	DisabledReason string    `json:"disabled_reason,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// WebhookDTO is a sanitized view of a Webhook with secret strictly omitted
type WebhookDTO struct {
	ID             string    `json:"id"`
	URL            string    `json:"url"`
	Events         []string  `json:"events"`
	IsActive       bool      `json:"is_active"`
	FailureCount   int       `json:"failure_count"`
	DisabledReason string    `json:"disabled_reason,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// ToDTO converts a Webhook to its sanitized representation
func (w *Webhook) ToDTO() WebhookDTO {
	return WebhookDTO{
		ID:             w.ID,
		URL:            w.URL,
		Events:         w.Events,
		IsActive:       w.IsActive,
		FailureCount:   w.FailureCount,
		DisabledReason: w.DisabledReason,
		CreatedAt:      w.CreatedAt,
		UpdatedAt:      w.UpdatedAt,
	}
}

// CreateWebhookRequest represents input payload for creating a webhook endpoint
type CreateWebhookRequest struct {
	URL    string   `json:"url"`
	Events []string `json:"events,omitempty"` // If empty, subscribes to all supported events
}

// CreateWebhookResponse returns the newly created webhook and the signing secret ONCE
type CreateWebhookResponse struct {
	Success bool       `json:"success"`
	Webhook WebhookDTO `json:"webhook"`
	Secret  string     `json:"secret"` // Provided ONCE at creation
	Warning string     `json:"warning"`
}

// UpdateWebhookRequest allows modifying URL, events, or active status
type UpdateWebhookRequest struct {
	URL      *string   `json:"url,omitempty"`
	Events   *[]string `json:"events,omitempty"`
	IsActive *bool     `json:"is_active,omitempty"`
}

// RotateSecretResponse returns a replacement signing secret ONCE
type RotateSecretResponse struct {
	Success bool       `json:"success"`
	Webhook WebhookDTO `json:"webhook"`
	Secret  string     `json:"secret"`
	Warning string     `json:"warning"`
}

// WebhookDelivery records an individual dispatch attempt and audit log
type WebhookDelivery struct {
	ID                 string      `json:"id"`
	WebhookID          string      `json:"webhook_id"`
	UserID             string      `json:"user_id"`
	Event              string      `json:"event"`
	EventID            string      `json:"event_id"` // Idempotency key (e.g. "evt_...")
	Payload            interface{} `json:"payload"`
	ResponseStatus     int         `json:"response_status"`
	ResponseBody       string      `json:"response_body,omitempty"` // Truncated to safe limit
	DeliveryDurationMs int         `json:"delivery_duration_ms"`
	Attempt            int         `json:"attempt"`
	MaxAttempts        int         `json:"max_attempts"`
	Status             string      `json:"status"` // delivered, failed, retrying
	ErrorMessage       string      `json:"error_message,omitempty"`
	NextRetryAt        *time.Time  `json:"next_retry_at,omitempty"`
	CreatedAt          time.Time   `json:"created_at"`
}

// EventPayload represents the standard JSON body sent to consumer webhook URLs
type EventPayload struct {
	ID        string      `json:"id"`         // Unique Event ID / Idempotency Key
	Event     string      `json:"event"`      // Event name (e.g. "verification.completed")
	Timestamp int64       `json:"timestamp"`  // Unix timestamp in seconds
	Data      interface{} `json:"data"`       // Domain event payload
}
