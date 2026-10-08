package apikeys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Service defines API key management and verification operations
type Service interface {
	CreateKey(ctx context.Context, userID string, req CreateKeyRequest) (*CreateKeyResponse, error)
	ListKeys(ctx context.Context, userID string) ([]ApiKeyMetadata, error)
	RevokeKey(ctx context.Context, userID, keyID string) error
	RotateKey(ctx context.Context, userID, keyID string) (*RotateKeyResponse, error)
	VerifyKey(ctx context.Context, rawKey string, requiredScope string) (*ApiKeyMetadata, error)
}

// DefaultService implements Service using cryptographic best practices
type DefaultService struct {
	store Store
}

// NewService initializes a new API Key Service
func NewService(store Store) *DefaultService {
	if store == nil {
		store = NewMemoryStore()
	}
	return &DefaultService{store: store}
}

// GenerateRawKey produces a cryptographically secure, high-entropy API key
// formatted as: vfy_live_<48_hex_chars>
func GenerateRawKey() (string, error) {
	b := make([]byte, 24) // 192 bits of entropy
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to read secure random bytes: %w", err)
	}
	return "vfy_live_" + hex.EncodeToString(b), nil
}

// HashKey computes the SHA-256 digest of a raw API key.
// Only this one-way hash is ever stored in the database.
func HashKey(rawKey string) string {
	sum := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(sum[:])
}

// ExtractPrefix takes the first 12 characters of a key for safe display (e.g. "vfy_live_9a8b")
func ExtractPrefix(rawKey string) string {
	if len(rawKey) >= 12 {
		return rawKey[:12]
	}
	return rawKey
}

func generateUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// CreateKey generates a new API key, hashes it for storage, and returns the raw key ONCE
func (s *DefaultService) CreateKey(ctx context.Context, userID string, req CreateKeyRequest) (*CreateKeyResponse, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrInvalidKeyName
	}

	scopes := req.Scopes
	if len(scopes) == 0 {
		scopes = DefaultScopes
	}

	rpm := 120
	if req.RateLimitRPM != nil && *req.RateLimitRPM > 0 {
		rpm = *req.RateLimitRPM
	}

	var expiresAt *time.Time
	if req.ExpiresInDays != nil && *req.ExpiresInDays > 0 {
		exp := time.Now().UTC().Add(time.Duration(*req.ExpiresInDays) * 24 * time.Hour)
		expiresAt = &exp
	}

	rawKey, err := GenerateRawKey()
	if err != nil {
		return nil, err
	}

	keyHash := HashKey(rawKey)
	prefix := ExtractPrefix(rawKey)
	now := time.Now().UTC()

	stored := &StoredApiKey{
		ID:           generateUUID(),
		UserID:       userID,
		Name:         name,
		KeyPrefix:    prefix,
		KeyHash:      keyHash,
		Scopes:       scopes,
		RateLimitRPM: rpm,
		IsRevoked:    false,
		ExpiresAt:    expiresAt,
		CreatedAt:    now,
	}

	if err := s.store.Insert(ctx, stored); err != nil {
		return nil, err
	}

	meta := stored.ToMetadata()
	return &CreateKeyResponse{
		Success: true,
		Key:     meta,
		RawKey:  rawKey,
		Warning: "Make sure to copy your API key now as you will not be able to see it again.",
	}, nil
}

// ListKeys returns metadata for all keys owned by the user (never returns raw key or hash)
func (s *DefaultService) ListKeys(ctx context.Context, userID string) ([]ApiKeyMetadata, error) {
	storedKeys, err := s.store.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	result := make([]ApiKeyMetadata, len(storedKeys))
	for i, k := range storedKeys {
		result[i] = k.ToMetadata()
	}
	return result, nil
}

// RevokeKey deactivates an existing API key
func (s *DefaultService) RevokeKey(ctx context.Context, userID, keyID string) error {
	return s.store.Revoke(ctx, userID, keyID)
}

// RotateKey revokes the old key and issues a new key with identical properties
func (s *DefaultService) RotateKey(ctx context.Context, userID, keyID string) (*RotateKeyResponse, error) {
	existing, err := s.store.GetByID(ctx, keyID)
	if err != nil {
		return nil, err
	}

	if existing.UserID != userID {
		return nil, ErrUnauthorizedKey
	}

	// 1. Revoke existing key
	if err := s.store.Revoke(ctx, userID, keyID); err != nil {
		return nil, err
	}

	// 2. Generate replacement key with same parameters
	rawKey, err := GenerateRawKey()
	if err != nil {
		return nil, err
	}

	keyHash := HashKey(rawKey)
	prefix := ExtractPrefix(rawKey)
	now := time.Now().UTC()

	var newExpiresAt *time.Time
	if existing.ExpiresAt != nil && existing.ExpiresAt.After(now) {
		remaining := existing.ExpiresAt.Sub(existing.CreatedAt)
		exp := now.Add(remaining)
		newExpiresAt = &exp
	}

	newStored := &StoredApiKey{
		ID:           generateUUID(),
		UserID:       userID,
		Name:         existing.Name + " (Rotated)",
		KeyPrefix:    prefix,
		KeyHash:      keyHash,
		Scopes:       existing.Scopes,
		RateLimitRPM: existing.RateLimitRPM,
		IsRevoked:    false,
		ExpiresAt:    newExpiresAt,
		CreatedAt:    now,
	}

	if err := s.store.Insert(ctx, newStored); err != nil {
		return nil, err
	}

	return &RotateKeyResponse{
		Success:    true,
		OldKeyID:   keyID,
		NewKey:     newStored.ToMetadata(),
		RawKey:     rawKey,
		Warning:    "Old API key was immediately revoked. Please copy your new API key now.",
	}, nil
}

// VerifyKey checks a raw API key against stored SHA-256 hashes, expiration, and required scope
func (s *DefaultService) VerifyKey(ctx context.Context, rawKey string, requiredScope string) (*ApiKeyMetadata, error) {
	trimmed := strings.TrimSpace(rawKey)
	if !strings.HasPrefix(trimmed, "vfy_") {
		return nil, ErrInvalidKeyFormat
	}

	computedHash := HashKey(trimmed)
	key, err := s.store.GetByHash(ctx, computedHash)
	if err != nil {
		return nil, ErrKeyNotFound
	}

	if key.IsRevoked {
		return nil, ErrKeyRevoked
	}

	now := time.Now().UTC()
	if key.ExpiresAt != nil && key.ExpiresAt.Before(now) {
		return nil, ErrKeyExpired
	}

	if requiredScope != "" {
		hasScope := false
		for _, s := range key.Scopes {
			if s == requiredScope || s == "*" {
				hasScope = true
				break
			}
		}
		if !hasScope {
			return nil, ErrInsufficientScope
		}
	}

	// Update last used timestamp
	_ = s.store.UpdateLastUsed(ctx, key.ID, now)

	meta := key.ToMetadata()
	meta.LastUsedAt = &now
	return &meta, nil
}
