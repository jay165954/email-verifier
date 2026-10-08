package apikeys

import (
	"context"
	"sync"
	"time"
)

// Store defines persistence operations for API keys
type Store interface {
	Insert(ctx context.Context, key *StoredApiKey) error
	GetByID(ctx context.Context, id string) (*StoredApiKey, error)
	GetByHash(ctx context.Context, keyHash string) (*StoredApiKey, error)
	ListByUser(ctx context.Context, userID string) ([]*StoredApiKey, error)
	Revoke(ctx context.Context, userID, id string) error
	UpdateLastUsed(ctx context.Context, id string, t time.Time) error
}

// MemoryStore provides a thread-safe in-memory store for API keys
type MemoryStore struct {
	mu         sync.RWMutex
	keysByID   map[string]*StoredApiKey
	keysByHash map[string]*StoredApiKey
	userKeys   map[string][]string // userID -> []keyID
}

// NewMemoryStore initializes a new in-memory store
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		keysByID:   make(map[string]*StoredApiKey),
		keysByHash: make(map[string]*StoredApiKey),
		userKeys:   make(map[string][]string),
	}
}

// Insert saves an API key record indexed by ID and SHA-256 hash
func (s *MemoryStore) Insert(ctx context.Context, key *StoredApiKey) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	clone := *key
	s.keysByID[key.ID] = &clone
	s.keysByHash[key.KeyHash] = &clone

	s.userKeys[key.UserID] = append(s.userKeys[key.UserID], key.ID)
	return nil
}

// GetByID looks up a key by its UUID
func (s *MemoryStore) GetByID(ctx context.Context, id string) (*StoredApiKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	key, exists := s.keysByID[id]
	if !exists {
		return nil, ErrKeyNotFound
	}
	clone := *key
	return &clone, nil
}

// GetByHash retrieves a key by its SHA-256 hex hash
func (s *MemoryStore) GetByHash(ctx context.Context, keyHash string) (*StoredApiKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	key, exists := s.keysByHash[keyHash]
	if !exists {
		return nil, ErrKeyNotFound
	}
	clone := *key
	return &clone, nil
}

// ListByUser returns all API keys owned by a user
func (s *MemoryStore) ListByUser(ctx context.Context, userID string) ([]*StoredApiKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	keyIDs := s.userKeys[userID]
	result := make([]*StoredApiKey, 0, len(keyIDs))

	// Return newest first
	for i := len(keyIDs) - 1; i >= 0; i-- {
		id := keyIDs[i]
		if key, exists := s.keysByID[id]; exists {
			clone := *key
			result = append(result, &clone)
		}
	}
	return result, nil
}

// Revoke permanently deactivates an API key
func (s *MemoryStore) Revoke(ctx context.Context, userID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	key, exists := s.keysByID[id]
	if !exists {
		return ErrKeyNotFound
	}

	if key.UserID != userID {
		return ErrUnauthorizedKey
	}

	key.IsRevoked = true
	// Also update hash lookup index
	if hashedKey, found := s.keysByHash[key.KeyHash]; found {
		hashedKey.IsRevoked = true
	}

	return nil
}

// UpdateLastUsed updates the last_used_at timestamp
func (s *MemoryStore) UpdateLastUsed(ctx context.Context, id string, t time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	key, exists := s.keysByID[id]
	if !exists {
		return ErrKeyNotFound
	}

	key.LastUsedAt = &t
	if hashedKey, found := s.keysByHash[key.KeyHash]; found {
		hashedKey.LastUsedAt = &t
	}
	return nil
}
