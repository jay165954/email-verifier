package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/internal/services"
)

const (
	maxVerifyRequestBodyBytes = 64 * 1024 // 64 KB limit
	maxEmailLength            = 254       // RFC 5321 length limit
	maxIdempotencyKeyLength   = 128       // Maximum key length
)

// VerifyHandler handles POST /api/v1/verify
func VerifyHandler(verifyService services.VerificationService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 1. Method Validation
		if r.Method != http.MethodPost {
			middleware.RespondErrorCode(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed: must be POST")
			return
		}

		// 2. Authentication Enforcement
		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondErrorCode(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required: missing or invalid credentials")
			return
		}

		// 3. Input Validation: Request Body & JSON Parsing
		var req models.VerifyRequest
		if err := DecodeAndValidateJSON(r, maxVerifyRequestBodyBytes, &req); err != nil {
			middleware.RespondErrorCode(w, r, http.StatusBadRequest, "INVALID_REQUEST_BODY", "Invalid request body: "+err.Error())
			return
		}

		// 4. Input Validation: Email format and constraints
		email := strings.TrimSpace(req.Email)
		if email == "" {
			middleware.RespondValidationError(w, r, "Validation failed for request parameters", []models.ValidationErrorItem{
				{Field: "email", Message: "Field 'email' is required and cannot be empty", Code: "REQUIRED_FIELD"},
			})
			return
		}

		if len(email) > maxEmailLength {
			middleware.RespondValidationError(w, r, "Validation failed for request parameters", []models.ValidationErrorItem{
				{Field: "email", Message: "Field 'email' exceeds maximum allowed length of 254 characters", Code: "MAX_LENGTH_EXCEEDED"},
			})
			return
		}

		// Prevent header injection or illegal control characters
		if strings.ContainsAny(email, "\r\n\x00\t ") {
			middleware.RespondValidationError(w, r, "Validation failed for request parameters", []models.ValidationErrorItem{
				{Field: "email", Message: "Field 'email' contains illegal control or whitespace characters", Code: "INVALID_CHARACTERS"},
			})
			return
		}

		// 5. Idempotency Key Handling
		idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if idempotencyKey == "" {
			idempotencyKey = strings.TrimSpace(r.Header.Get("X-Idempotency-Key"))
		}

		if len(idempotencyKey) > maxIdempotencyKeyLength {
			middleware.RespondValidationError(w, r, "Validation failed for headers", []models.ValidationErrorItem{
				{Field: "Idempotency-Key", Message: "Header 'Idempotency-Key' exceeds maximum allowed length of 128 characters", Code: "HEADER_TOO_LONG"},
			})
			return
		}

		// 6. Execute Verification with Atomic Credit Deduction, Freshness Caching, and Idempotency Protection
		result, isReplay, err := verifyService.VerifyEmailWithOptions(r.Context(), authUser.ID, email, idempotencyKey, req.ForceReverify)
		if err != nil {
			if errors.Is(err, services.ErrInsufficientCredits) {
				// 402 Payment Required: zero credits deducted
				middleware.RespondErrorCode(w, r, http.StatusPaymentRequired, "INSUFFICIENT_CREDITS", "Insufficient verification credits")
				return
			}
			middleware.RespondErrorCode(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Verification engine encountered an internal error")
			return
		}

		// Set response headers indicating freshness, cache status, and credits deducted
		if isReplay || result.IsCached {
			w.Header().Set("X-Verification-Cached", "true")
			w.Header().Set("X-Credits-Deducted", "0")
		} else {
			w.Header().Set("X-Verification-Cached", "false")
			w.Header().Set("X-Credits-Deducted", "1")
		}
		if isReplay {
			w.Header().Set("Idempotency-Replayed", "true")
		}

		// 7. Standardized Structured JSON Response
		middleware.RespondJSON(w, r, http.StatusOK, result)
	}
}
