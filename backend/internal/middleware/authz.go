package middleware

import (
	"errors"
	"net/http"
	"strings"
)

var (
	ErrUnauthorizedResource = errors.New("forbidden: cross-tenant resource access is strictly prohibited")
	ErrAdminPrivilegeNeeded = errors.New("forbidden: administrative privileges required")
	ErrInvalidFilePath      = errors.New("forbidden: unauthorized file storage boundary access")
)

// Authorizer enforces cross-tenant boundary security
type Authorizer struct{}

func NewAuthorizer() *Authorizer {
	return &Authorizer{}
}

// AuthorizeVerificationResult ensures requesting user owns the verification result
func (a *Authorizer) AuthorizeVerificationResult(user *AuthenticatedUser, resultOwnerID string) error {
	if user == nil {
		return ErrUnauthorizedResource
	}
	if user.Role == "admin" {
		return nil // Admins can audit results
	}
	if user.ID != resultOwnerID {
		return ErrUnauthorizedResource
	}
	return nil
}

// AuthorizeJob ensures requesting user owns the bulk verification job
func (a *Authorizer) AuthorizeJob(user *AuthenticatedUser, jobOwnerID string) error {
	if user == nil {
		return ErrUnauthorizedResource
	}
	if user.Role == "admin" {
		return nil
	}
	if user.ID != jobOwnerID {
		return ErrUnauthorizedResource
	}
	return nil
}

// AuthorizeCredits ensures requesting user can only inspect/consume their own credits
func (a *Authorizer) AuthorizeCredits(user *AuthenticatedUser, targetUserID string) error {
	if user == nil {
		return ErrUnauthorizedResource
	}
	if user.Role == "admin" {
		return nil
	}
	if user.ID != targetUserID {
		return ErrUnauthorizedResource
	}
	return nil
}

// AuthorizeAPIKey ensures users can only read/revoke their own API keys
func (a *Authorizer) AuthorizeAPIKey(user *AuthenticatedUser, keyOwnerID string) error {
	if user == nil {
		return ErrUnauthorizedResource
	}
	if user.ID != keyOwnerID {
		return ErrUnauthorizedResource
	}
	return nil
}

// AuthorizeWebhook ensures users can only modify/view their own webhooks
func (a *Authorizer) AuthorizeWebhook(user *AuthenticatedUser, webhookOwnerID string) error {
	if user == nil {
		return ErrUnauthorizedResource
	}
	if user.ID != webhookOwnerID {
		return ErrUnauthorizedResource
	}
	return nil
}

// AuthorizeFileAccess verifies that S3 object keys strictly belong to the user's isolated namespace
// Accepted path format: uploads/{user_id}/{job_id}/source.csv or results/{user_id}/{job_id}/verified.csv
func (a *Authorizer) AuthorizeFileAccess(user *AuthenticatedUser, s3Key string) error {
	if user == nil {
		return ErrUnauthorizedResource
	}

	// Clean key of leading slashes
	cleanKey := strings.TrimPrefix(s3Key, "/")
	segments := strings.Split(cleanKey, "/")

	// Expected: [folder, user_id, job_id, filename]
	if len(segments) < 3 {
		return ErrInvalidFilePath
	}

	folder := segments[0]
	fileOwnerID := segments[1]

	if folder != "uploads" && folder != "results" && folder != "temp" {
		return ErrInvalidFilePath
	}

	if user.Role == "admin" {
		return nil
	}

	if user.ID != fileOwnerID {
		return ErrInvalidFilePath
	}

	return nil
}

// RequireOwnershipMiddleware wraps a handler verifying that URL parameter `userID` matches the token
func RequireOwnershipMiddleware(paramKey string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := GetUserFromContext(r.Context())
			if !ok || user == nil {
				httpError(w, http.StatusUnauthorized, "Authentication required")
				return
			}

			// Get target user ID from request headers or query
			targetID := r.URL.Query().Get(paramKey)
			if targetID != "" && targetID != user.ID && user.Role != "admin" {
				httpError(w, http.StatusForbidden, "Cross-tenant access prohibited")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
