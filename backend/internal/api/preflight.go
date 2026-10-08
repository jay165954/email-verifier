package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/services"
)

// PreFlightHandler serves GET /api/v1/bulk/jobs/{id}/preflight
//
// Returns a Campaign Pre-Flight analysis report for the specified completed
// (or partially processed) bulk verification job.
//
// The response always includes mandatory disclaimers that distinguish
// technical verification from inbox delivery prediction.
func PreFlightHandler(preFlightSvc services.PreFlightService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed: must be GET")
			return
		}

		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondError(w, r, http.StatusUnauthorized, "Authentication required")
			return
		}

		// Extract {id} from /api/v1/bulk/jobs/{id}/preflight
		cleanPath := strings.TrimPrefix(r.URL.Path, "/api/v1/bulk/jobs/")
		cleanPath = strings.TrimSuffix(cleanPath, "/preflight")
		jobID := strings.TrimSpace(cleanPath)
		if jobID == "" {
			middleware.RespondError(w, r, http.StatusBadRequest, "Missing job ID in path")
			return
		}

		report, err := preFlightSvc.GetPreFlightReport(r.Context(), authUser.ID, jobID)
		if err != nil {
			switch {
			case errors.Is(err, services.ErrBulkJobNotFound):
				middleware.RespondError(w, r, http.StatusNotFound, "Bulk verification job not found")
			case errors.Is(err, services.ErrUnauthorizedBulkAccess):
				middleware.RespondError(w, r, http.StatusForbidden, "Unauthorized access to bulk verification job")
			default:
				middleware.RespondError(w, r, http.StatusInternalServerError, "Failed to generate pre-flight report: "+err.Error())
			}
			return
		}

		middleware.RespondJSON(w, r, http.StatusOK, report)
	}
}
