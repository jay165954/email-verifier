package apikeys

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestCreateKey_HashBeforeStorage_NeverStoreRaw(t *testing.T) {
	store := NewMemoryStore()
	svc := NewService(store)
	ctx := context.Background()

	resp, err := svc.CreateKey(ctx, "user-1", CreateKeyRequest{
		Name: "Production Backend",
	})
	if err != nil {
		t.Fatalf("failed to create key: %v", err)
	}

	if !strings.HasPrefix(resp.RawKey, "vfy_live_") {
		t.Fatalf("expected raw key to start with 'vfy_live_', got: %s", resp.RawKey)
	}

	if resp.Key.KeyPrefix != resp.RawKey[:12] {
		t.Errorf("expected prefix %s, got %s", resp.RawKey[:12], resp.Key.KeyPrefix)
	}

	// Verify store ONLY holds the hash, NOT the raw key
	stored, err := store.GetByID(ctx, resp.Key.ID)
	if err != nil {
		t.Fatalf("failed to get stored key: %v", err)
	}

	if stored.KeyHash == resp.RawKey {
		t.Fatalf("CRITICAL SECURITY VIOLATION: Raw API key stored directly in database!")
	}

	expectedHash := HashKey(resp.RawKey)
	if stored.KeyHash != expectedHash {
		t.Errorf("expected hash %s, got %s", expectedHash, stored.KeyHash)
	}
}

func TestVerifyKey_Success(t *testing.T) {
	svc := NewService(NewMemoryStore())
	ctx := context.Background()

	createResp, err := svc.CreateKey(ctx, "user-verify", CreateKeyRequest{
		Name:   "CLI Client",
		Scopes: []string{ScopeVerifySingle, ScopeVerifyBulk},
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	// Verify with valid raw key and required scope
	meta, err := svc.VerifyKey(ctx, createResp.RawKey, ScopeVerifySingle)
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}

	if meta.UserID != "user-verify" {
		t.Errorf("expected userID user-verify, got %s", meta.UserID)
	}
	if meta.LastUsedAt == nil {
		t.Errorf("expected last_used_at to be updated")
	}
}

func TestVerifyKey_ScopeEnforcement(t *testing.T) {
	svc := NewService(NewMemoryStore())
	ctx := context.Background()

	createResp, err := svc.CreateKey(ctx, "user-scopes", CreateKeyRequest{
		Name:   "Read Only Key",
		Scopes: []string{ScopeDomainsRead},
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	// Has ScopeDomainsRead -> ok
	_, err = svc.VerifyKey(ctx, createResp.RawKey, ScopeDomainsRead)
	if err != nil {
		t.Fatalf("expected scope check to pass: %v", err)
	}

	// Does NOT have ScopeVerifySingle -> must fail with ErrInsufficientScope
	_, err = svc.VerifyKey(ctx, createResp.RawKey, ScopeVerifySingle)
	if err != ErrInsufficientScope {
		t.Fatalf("expected ErrInsufficientScope, got: %v", err)
	}
}

func TestVerifyKey_Revoked(t *testing.T) {
	svc := NewService(NewMemoryStore())
	ctx := context.Background()

	createResp, _ := svc.CreateKey(ctx, "user-revoke", CreateKeyRequest{Name: "Temp Key"})

	// Revoke the key
	err := svc.RevokeKey(ctx, "user-revoke", createResp.Key.ID)
	if err != nil {
		t.Fatalf("revoke failed: %v", err)
	}

	// Attempt verification
	_, err = svc.VerifyKey(ctx, createResp.RawKey, "")
	if err != ErrKeyRevoked {
		t.Fatalf("expected ErrKeyRevoked, got: %v", err)
	}
}

func TestVerifyKey_Expired(t *testing.T) {
	store := NewMemoryStore()
	svc := NewService(store)
	ctx := context.Background()

	rawKey, _ := GenerateRawKey()
	pastTime := time.Now().UTC().Add(-1 * time.Hour)

	// Insert an expired key directly into store
	_ = store.Insert(ctx, &StoredApiKey{
		ID:        "expired-id",
		UserID:    "user-expired",
		Name:      "Expired Key",
		KeyPrefix: ExtractPrefix(rawKey),
		KeyHash:   HashKey(rawKey),
		Scopes:    DefaultScopes,
		ExpiresAt: &pastTime,
		CreatedAt: time.Now().UTC().Add(-48 * time.Hour),
	})

	_, err := svc.VerifyKey(ctx, rawKey, "")
	if err != ErrKeyExpired {
		t.Fatalf("expected ErrKeyExpired, got: %v", err)
	}
}

func TestRotateKey(t *testing.T) {
	svc := NewService(NewMemoryStore())
	ctx := context.Background()
	userID := "user-rotate"

	createResp, _ := svc.CreateKey(ctx, userID, CreateKeyRequest{
		Name:   "Primary App Key",
		Scopes: []string{ScopeVerifySingle},
	})

	rotateResp, err := svc.RotateKey(ctx, userID, createResp.Key.ID)
	if err != nil {
		t.Fatalf("rotate failed: %v", err)
	}

	// 1. Old raw key MUST be rejected (immediately revoked)
	_, err = svc.VerifyKey(ctx, createResp.RawKey, "")
	if err != ErrKeyRevoked {
		t.Fatalf("expected old key to be revoked, got: %v", err)
	}

	// 2. New raw key MUST verify cleanly
	meta, err := svc.VerifyKey(ctx, rotateResp.RawKey, ScopeVerifySingle)
	if err != nil {
		t.Fatalf("expected new key to verify: %v", err)
	}
	if meta.ID != rotateResp.NewKey.ID {
		t.Errorf("expected ID %s, got %s", rotateResp.NewKey.ID, meta.ID)
	}
}

func TestListKeys_MetadataOnly(t *testing.T) {
	svc := NewService(NewMemoryStore())
	ctx := context.Background()
	userID := "user-list"

	_, _ = svc.CreateKey(ctx, userID, CreateKeyRequest{Name: "Key 1"})
	_, _ = svc.CreateKey(ctx, userID, CreateKeyRequest{Name: "Key 2"})

	list, err := svc.ListKeys(ctx, userID)
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}

	if len(list) != 2 {
		t.Fatalf("expected 2 keys, got %d", len(list))
	}

	for _, k := range list {
		if len(k.KeyPrefix) != 12 {
			t.Errorf("expected 12 char prefix, got: %s", k.KeyPrefix)
		}
	}
}
