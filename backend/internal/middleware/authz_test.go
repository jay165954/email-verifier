package middleware

import (
	"testing"
)

func TestAuthorizer_VerificationResultsBoundary(t *testing.T) {
	authorizer := NewAuthorizer()

	userA := &AuthenticatedUser{ID: "user_aaa", Email: "a@example.com", Role: "user"}
	userB := &AuthenticatedUser{ID: "user_bbb", Email: "b@example.com", Role: "user"}
	adminUser := &AuthenticatedUser{ID: "user_admin", Email: "admin@example.com", Role: "admin"}

	resultOwnerA := "user_aaa"
	resultOwnerB := "user_bbb"

	// 1. User A accessing User A's results -> ALLOWED
	if err := authorizer.AuthorizeVerificationResult(userA, resultOwnerA); err != nil {
		t.Errorf("expected User A to access own results, got %v", err)
	}

	// 2. User A accessing User B's results -> STRICTLY FORBIDDEN
	if err := authorizer.AuthorizeVerificationResult(userA, resultOwnerB); err != ErrUnauthorizedResource {
		t.Errorf("expected ErrUnauthorizedResource for cross-tenant results access, got %v", err)
	}

	// 3. User B accessing User A's results -> STRICTLY FORBIDDEN
	if err := authorizer.AuthorizeVerificationResult(userB, resultOwnerA); err != ErrUnauthorizedResource {
		t.Errorf("expected ErrUnauthorizedResource for cross-tenant results access, got %v", err)
	}

	// 4. Admin accessing results -> ALLOWED
	if err := authorizer.AuthorizeVerificationResult(adminUser, resultOwnerA); err != nil {
		t.Errorf("expected Admin to access results, got %v", err)
	}
}

func TestAuthorizer_JobsBoundary(t *testing.T) {
	authorizer := NewAuthorizer()

	userA := &AuthenticatedUser{ID: "user_aaa", Email: "a@example.com", Role: "user"}
	userB := &AuthenticatedUser{ID: "user_bbb", Email: "b@example.com", Role: "user"}

	jobOwnerB := "user_bbb"

	// User A accessing User B's bulk job -> FORBIDDEN
	if err := authorizer.AuthorizeJob(userA, jobOwnerB); err != ErrUnauthorizedResource {
		t.Errorf("expected ErrUnauthorizedResource for cross-tenant job access, got %v", err)
	}

	// User B accessing User B's bulk job -> ALLOWED
	if err := authorizer.AuthorizeJob(userB, jobOwnerB); err != nil {
		t.Errorf("expected User B to access own job, got %v", err)
	}
}

func TestAuthorizer_CreditsBoundary(t *testing.T) {
	authorizer := NewAuthorizer()

	userA := &AuthenticatedUser{ID: "user_aaa", Email: "a@example.com", Role: "user"}
	userB := &AuthenticatedUser{ID: "user_bbb", Email: "b@example.com", Role: "user"}

	// User A checking or modifying User B's credits -> FORBIDDEN
	if err := authorizer.AuthorizeCredits(userA, userB.ID); err != ErrUnauthorizedResource {
		t.Errorf("expected ErrUnauthorizedResource for cross-tenant credits access, got %v", err)
	}

	// User A checking User A's credits -> ALLOWED
	if err := authorizer.AuthorizeCredits(userA, userA.ID); err != nil {
		t.Errorf("expected User A to access own credits, got %v", err)
	}
}

func TestAuthorizer_APIKeysBoundary(t *testing.T) {
	authorizer := NewAuthorizer()

	userA := &AuthenticatedUser{ID: "user_aaa", Email: "a@example.com", Role: "user"}
	userB := &AuthenticatedUser{ID: "user_bbb", Email: "b@example.com", Role: "user"}

	keyOwnerB := "user_bbb"

	// User A attempting to read/revoke User B's API keys -> FORBIDDEN
	if err := authorizer.AuthorizeAPIKey(userA, keyOwnerB); err != ErrUnauthorizedResource {
		t.Errorf("expected ErrUnauthorizedResource for cross-tenant API key access, got %v", err)
	}

	// User B accessing own API key -> ALLOWED
	if err := authorizer.AuthorizeAPIKey(userB, keyOwnerB); err != nil {
		t.Errorf("expected User B to access own API key, got %v", err)
	}
}

func TestAuthorizer_WebhooksBoundary(t *testing.T) {
	authorizer := NewAuthorizer()

	userA := &AuthenticatedUser{ID: "user_aaa", Email: "a@example.com", Role: "user"}
	userB := &AuthenticatedUser{ID: "user_bbb", Email: "b@example.com", Role: "user"}

	webhookOwnerB := "user_bbb"

	// User A attempting to inspect or edit User B's webhook -> FORBIDDEN
	if err := authorizer.AuthorizeWebhook(userA, webhookOwnerB); err != ErrUnauthorizedResource {
		t.Errorf("expected ErrUnauthorizedResource for cross-tenant webhook access, got %v", err)
	}

	// User B accessing own webhook -> ALLOWED
	if err := authorizer.AuthorizeWebhook(userB, webhookOwnerB); err != nil {
		t.Errorf("expected User B to access own webhook, got %v", err)
	}
}

func TestAuthorizer_FileStorageBoundary(t *testing.T) {
	authorizer := NewAuthorizer()

	userA := &AuthenticatedUser{ID: "user_aaa", Email: "a@example.com", Role: "user"}
	userB := &AuthenticatedUser{ID: "user_bbb", Email: "b@example.com", Role: "user"}

	s3KeyUserA := "uploads/user_aaa/job_123/source.csv"
	s3KeyUserB := "results/user_bbb/job_456/verified.csv"
	s3KeyMalicious := "system/passwords.txt"

	// 1. User A accessing own uploaded file -> ALLOWED
	if err := authorizer.AuthorizeFileAccess(userA, s3KeyUserA); err != nil {
		t.Errorf("expected User A to access own S3 file, got %v", err)
	}

	// 2. User A accessing User B's result file -> FORBIDDEN
	if err := authorizer.AuthorizeFileAccess(userA, s3KeyUserB); err != ErrInvalidFilePath {
		t.Errorf("expected ErrInvalidFilePath for cross-tenant file access, got %v", err)
	}

	// 3. User B accessing User A's uploaded file -> FORBIDDEN
	if err := authorizer.AuthorizeFileAccess(userB, s3KeyUserA); err != ErrInvalidFilePath {
		t.Errorf("expected ErrInvalidFilePath for cross-tenant file access, got %v", err)
	}

	// 4. Accessing unauthorized root path -> FORBIDDEN
	if err := authorizer.AuthorizeFileAccess(userA, s3KeyMalicious); err != ErrInvalidFilePath {
		t.Errorf("expected ErrInvalidFilePath for malformed path, got %v", err)
	}
}
