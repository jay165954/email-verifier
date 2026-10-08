package webhooks

import (
	"context"
	"sort"
	"sync"
	"time"
)

// Store defines persistence operations for webhooks and delivery logs
type Store interface {
	CreateWebhook(ctx context.Context, wh *Webhook) error
	GetWebhook(ctx context.Context, id string) (*Webhook, error)
	ListWebhooksByUser(ctx context.Context, userID string) ([]*Webhook, error)
	UpdateWebhook(ctx context.Context, wh *Webhook) error
	DeleteWebhook(ctx context.Context, userID, id string) error
	RotateSecret(ctx context.Context, userID, id string, newSecret string) error
	IncrementFailure(ctx context.Context, id string, maxFailures int) (bool, error)
	ResetFailure(ctx context.Context, id string) error

	CreateDelivery(ctx context.Context, d *WebhookDelivery) error
	UpdateDelivery(ctx context.Context, d *WebhookDelivery) error
	GetDelivery(ctx context.Context, id string) (*WebhookDelivery, error)
	ListDeliveriesByWebhook(ctx context.Context, webhookID string, limit, offset int) ([]*WebhookDelivery, int, error)
	ListDeliveriesByUser(ctx context.Context, userID string, limit, offset int) ([]*WebhookDelivery, int, error)
	GetPendingRetries(ctx context.Context, before time.Time) ([]*WebhookDelivery, error)
}

// MemoryStore provides a thread-safe in-memory store for testing and production fallback
type MemoryStore struct {
	mu         sync.RWMutex
	webhooks   map[string]*Webhook
	deliveries map[string]*WebhookDelivery
}

// NewMemoryStore initializes an in-memory webhooks storage engine
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		webhooks:   make(map[string]*Webhook),
		deliveries: make(map[string]*WebhookDelivery),
	}
}

func (s *MemoryStore) CreateWebhook(ctx context.Context, wh *Webhook) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	copyWh := *wh
	s.webhooks[wh.ID] = &copyWh
	return nil
}

func (s *MemoryStore) GetWebhook(ctx context.Context, id string) (*Webhook, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	wh, exists := s.webhooks[id]
	if !exists {
		return nil, ErrWebhookNotFound
	}
	copyWh := *wh
	return &copyWh, nil
}

func (s *MemoryStore) ListWebhooksByUser(ctx context.Context, userID string) ([]*Webhook, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []*Webhook
	for _, wh := range s.webhooks {
		if wh.UserID == userID {
			copyWh := *wh
			result = append(result, &copyWh)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})

	return result, nil
}

func (s *MemoryStore) UpdateWebhook(ctx context.Context, wh *Webhook) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	existing, exists := s.webhooks[wh.ID]
	if !exists {
		return ErrWebhookNotFound
	}

	existing.URL = wh.URL
	existing.Events = wh.Events
	existing.IsActive = wh.IsActive
	existing.DisabledReason = wh.DisabledReason
	existing.UpdatedAt = time.Now().UTC()
	return nil
}

func (s *MemoryStore) DeleteWebhook(ctx context.Context, userID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	wh, exists := s.webhooks[id]
	if !exists {
		return ErrWebhookNotFound
	}
	if wh.UserID != userID {
		return ErrUnauthorizedAccess
	}

	delete(s.webhooks, id)
	return nil
}

func (s *MemoryStore) RotateSecret(ctx context.Context, userID, id string, newSecret string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	wh, exists := s.webhooks[id]
	if !exists {
		return ErrWebhookNotFound
	}
	if wh.UserID != userID {
		return ErrUnauthorizedAccess
	}

	wh.Secret = newSecret
	wh.UpdatedAt = time.Now().UTC()
	return nil
}

func (s *MemoryStore) IncrementFailure(ctx context.Context, id string, maxFailures int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	wh, exists := s.webhooks[id]
	if !exists {
		return false, ErrWebhookNotFound
	}

	wh.FailureCount++
	wh.UpdatedAt = time.Now().UTC()

	autoDisabled := false
	if maxFailures > 0 && wh.FailureCount >= maxFailures && wh.IsActive {
		wh.IsActive = false
		wh.DisabledReason = "Auto-disabled after consecutive delivery failures"
		autoDisabled = true
	}

	return autoDisabled, nil
}

func (s *MemoryStore) ResetFailure(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	wh, exists := s.webhooks[id]
	if !exists {
		return ErrWebhookNotFound
	}

	wh.FailureCount = 0
	wh.UpdatedAt = time.Now().UTC()
	return nil
}

func (s *MemoryStore) CreateDelivery(ctx context.Context, d *WebhookDelivery) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	copyD := *d
	s.deliveries[d.ID] = &copyD
	return nil
}

func (s *MemoryStore) UpdateDelivery(ctx context.Context, d *WebhookDelivery) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	copyD := *d
	s.deliveries[d.ID] = &copyD
	return nil
}

func (s *MemoryStore) GetDelivery(ctx context.Context, id string) (*WebhookDelivery, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	d, exists := s.deliveries[id]
	if !exists {
		return nil, ErrDeliveryNotFound
	}
	copyD := *d
	return &copyD, nil
}

func (s *MemoryStore) ListDeliveriesByWebhook(ctx context.Context, webhookID string, limit, offset int) ([]*WebhookDelivery, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []*WebhookDelivery
	for _, d := range s.deliveries {
		if d.WebhookID == webhookID {
			copyD := *d
			all = append(all, &copyD)
		}
	}

	sort.Slice(all, func(i, j int) bool {
		return all[i].CreatedAt.After(all[j].CreatedAt)
	})

	total := len(all)
	if offset >= total {
		return []*WebhookDelivery{}, total, nil
	}

	end := offset + limit
	if end > total {
		end = total
	}

	return all[offset:end], total, nil
}

func (s *MemoryStore) ListDeliveriesByUser(ctx context.Context, userID string, limit, offset int) ([]*WebhookDelivery, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []*WebhookDelivery
	for _, d := range s.deliveries {
		if d.UserID == userID {
			copyD := *d
			all = append(all, &copyD)
		}
	}

	sort.Slice(all, func(i, j int) bool {
		return all[i].CreatedAt.After(all[j].CreatedAt)
	})

	total := len(all)
	if offset >= total {
		return []*WebhookDelivery{}, total, nil
	}

	end := offset + limit
	if end > total {
		end = total
	}

	return all[offset:end], total, nil
}

func (s *MemoryStore) GetPendingRetries(ctx context.Context, before time.Time) ([]*WebhookDelivery, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []*WebhookDelivery
	for _, d := range s.deliveries {
		if d.Status == DeliveryStatusRetrying && d.NextRetryAt != nil && d.NextRetryAt.Before(before) {
			copyD := *d
			result = append(result, &copyD)
		}
	}

	return result, nil
}
