package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/internal/services"
)

// VerificationsHandler routes GET /api/v1/verifications and GET /api/v1/verifications/{id}
func VerificationsHandler(verifyService services.VerificationService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondError(w, r, http.StatusUnauthorized, "Authentication required")
			return
		}

		path := strings.TrimPrefix(r.URL.Path, "/api/v1/verifications")
		path = strings.TrimPrefix(path, "/")

		// Case: POST /api/v1/verifications/{id}/reverify - Reverify an existing record
		if r.Method == http.MethodPost && strings.HasSuffix(path, "/reverify") {
			resultID := strings.TrimSuffix(path, "/reverify")
			result, err := verifyService.Reverify(r.Context(), authUser.ID, resultID)
			if err != nil {
				if errors.Is(err, services.ErrInsufficientCredits) {
					middleware.RespondError(w, r, http.StatusPaymentRequired, "Insufficient verification credits")
					return
				}
				middleware.RespondError(w, r, http.StatusNotFound, "Failed to reverify record: "+err.Error())
				return
			}
			w.Header().Set("X-Verification-Cached", "false")
			w.Header().Set("X-Credits-Deducted", "1")
			middleware.RespondJSON(w, r, http.StatusOK, result)
			return
		}

		if r.Method != http.MethodGet {
			middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed: must be GET or POST /reverify")
			return
		}

		// Case 1: GET /api/v1/verifications - List records
		if path == "" {
			limit := 20
			if limitParam := r.URL.Query().Get("limit"); limitParam != "" {
				if l, err := strconv.Atoi(limitParam); err == nil && l > 0 && l <= 100 {
					limit = l
				}
			}

			offset := 0
			if offsetParam := r.URL.Query().Get("offset"); offsetParam != "" {
				if o, err := strconv.Atoi(offsetParam); err == nil && o >= 0 {
					offset = o
				}
			}

			status := r.URL.Query().Get("status")
			search := r.URL.Query().Get("search")

			records, total, err := verifyService.ListVerifications(r.Context(), authUser.ID, limit, offset, status, search)
			if err != nil {
				middleware.RespondError(w, r, http.StatusInternalServerError, "Failed to retrieve verifications: "+err.Error())
				return
			}

			resp := models.VerificationsListResponse{
				Verifications: records,
				Total:         total,
				Limit:         limit,
				Offset:        offset,
			}

			middleware.RespondJSON(w, r, http.StatusOK, resp)
			return
		}

		// Case 2: GET /api/v1/verifications/{id} - Single Result Detail
		resultID := path
		result, err := verifyService.GetVerificationResult(r.Context(), resultID)
		if err != nil {
			middleware.RespondError(w, r, http.StatusNotFound, "Verification record not found")
			return
		}

		// Tenant isolation enforcement
		if result.UserID != "" && result.UserID != authUser.ID {
			middleware.RespondError(w, r, http.StatusForbidden, "Unauthorized access to verification record")
			return
		}

		middleware.RespondJSON(w, r, http.StatusOK, result)
	}
}
