package apikeys

import (
	"errors"
	"time"
)

// Standard API key errors
var (
	ErrKeyNotFound        = errors.New("api key not found")
	ErrKeyRevoked         = errors.New("api key has been revoked")
	ErrKeyExpired         = errors.New("api key has expired")
	ErrInvalidKeyName     = errors.New("api key name cannot be empty")
	ErrInvalidKeyFormat   = errors.New("malformed API key format; expected 'vfy_live_...' prefix")
	ErrInsufficientScope  = errors.New("api key does not have required scope for this operation")
	ErrRateLimitExceeded  = errors.New("rate limit exceeded for this API key")
	ErrUnauthorizedKey    = errors.New("unauthorized access to API key")
)

// Scopes supported by the API key permission engine
const (
	ScopeVerifySingle = "verify:single"
	ScopeVerifyBulk   = "verify:bulk"
	ScopeDomainsRead  = "domains:read"
	ScopeCreditsRead  = "credits:read"
)

// AllSupportedScopes contains the complete valid permissions set
var AllSupportedScopes = []string{
	ScopeVerifySingle,
	ScopeVerifyBulk,
	ScopeDomainsRead,
	ScopeCreditsRead,
}

// DefaultScopes assigned when scopes are not explicitly supplied
var DefaultScopes = []string{
	ScopeVerifySingle,
	ScopeVerifyBulk,
	ScopeDomainsRead,
}

// ApiKeyMetadata represents the safe-to-display public metadata for a key.
// Notice: Raw key and SHA-256 hash are strictly excluded.
type ApiKeyMetadata struct {
	ID           string     `json:"id"`
	UserID       string     `json:"user_id"`
	Name         string     `json:"name"`
	KeyPrefix    string     `json:"key_prefix"` // First 12 characters (e.g. "vfy_live_9a8b")
	Scopes       []string   `json:"scopes"`
	RateLimitRPM int        `json:"rate_limit_rpm"`
	IsRevoked    bool       `json:"is_revoked"`
	LastUsedAt   *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

// StoredApiKey represents the internal record stored in the database.
// Never sent directly to the client.
type StoredApiKey struct {
	ID           string     `json:"id"`
	UserID       string     `json:"user_id"`
	Name         string     `json:"name"`
	KeyPrefix    string     `json:"key_prefix"`
	KeyHash      string     `json:"key_hash"` // SHA-256 hexadecimal hash
	Scopes       []string   `json:"scopes"`
	RateLimitRPM int        `json:"rate_limit_rpm"`
	IsRevoked    bool       `json:"is_revoked"`
	LastUsedAt   *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

// ToMetadata converts internal StoredApiKey to client-safe ApiKeyMetadata
func (k *StoredApiKey) ToMetadata() ApiKeyMetadata {
	return ApiKeyMetadata{
		ID:           k.ID,
		UserID:       k.UserID,
		Name:         k.Name,
		KeyPrefix:    k.KeyPrefix,
		Scopes:       k.Scopes,
		RateLimitRPM: k.RateLimitRPM,
		IsRevoked:    k.IsRevoked,
		LastUsedAt:   k.LastUsedAt,
		ExpiresAt:    k.ExpiresAt,
		CreatedAt:    k.CreatedAt,
	}
}

// CreateKeyRequest defines client input for generating a new key
type CreateKeyRequest struct {
	Name          string   `json:"name"`
	Scopes        []string `json:"scopes,omitempty"`
	ExpiresInDays *int     `json:"expires_in_days,omitempty"` // null or 0 = never expires
	RateLimitRPM  *int     `json:"rate_limit_rpm,omitempty"`  // default 120
}

// CreateKeyResponse returns metadata along with the raw key (SHOWN ONLY ONCE)
type CreateKeyResponse struct {
	Success  bool           `json:"success"`
	Key      ApiKeyMetadata `json:"key"`
	RawKey   string         `json:"raw_key"` // Revealed ONLY ONCE; never stored
	Warning  string         `json:"warning"`
}

// RotateKeyResponse returns the newly rotated key details
type RotateKeyResponse struct {
	Success    bool           `json:"success"`
	OldKeyID   string         `json:"old_key_id"`
	NewKey     ApiKeyMetadata `json:"new_key"`
	RawKey     string         `json:"raw_key"` // Revealed ONLY ONCE; never stored
	Warning    string         `json:"warning"`
}
