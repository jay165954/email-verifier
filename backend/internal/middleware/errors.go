package middleware

import (
	"encoding/json"
	"math"
	"net/http"

	"github.com/emailverifierpro/backend/internal/models"
)

// RespondJSON sends a standardized JSON success response with X-Request-ID
func RespondJSON(w http.ResponseWriter, r *http.Request, status int, data interface{}) {
	reqID := GetRequestID(r.Context())
	resp := models.APIResponse{
		Success:   true,
		Data:      data,
		RequestID: reqID,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

// RespondPaginated sends a standardized JSON success response with dataset pagination metrics
func RespondPaginated(w http.ResponseWriter, r *http.Request, status int, data interface{}, page, limit, total int) {
	reqID := GetRequestID(r.Context())
	if limit <= 0 {
		limit = 20
	}
	if page <= 0 {
		page = 1
	}

	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}

	hasMore := page < totalPages

	resp := models.PaginatedResponse{
		Success: true,
		Data:    data,
		Pagination: models.PaginationMeta{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages,
			HasMore:    hasMore,
		},
		RequestID: reqID,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

// RespondError sends a standardized JSON error response
func RespondError(w http.ResponseWriter, r *http.Request, status int, message string) {
	reqID := GetRequestID(r.Context())
	resp := models.ErrorResponse{
		Success:   false,
		Error:     http.StatusText(status),
		Message:   message,
		Status:    status,
		RequestID: reqID,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

// RespondErrorCode sends a standardized JSON error response with a machine-readable error code
func RespondErrorCode(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	reqID := GetRequestID(r.Context())
	resp := models.ErrorResponse{
		Success:   false,
		Error:     http.StatusText(status),
		Code:      code,
		Message:   message,
		Status:    status,
		RequestID: reqID,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

// RespondValidationError sends a standardized 400 Bad Request response with structured field error items
func RespondValidationError(w http.ResponseWriter, r *http.Request, message string, validationErrors []models.ValidationErrorItem) {
	reqID := GetRequestID(r.Context())
	resp := models.ErrorResponse{
		Success:   false,
		Error:     http.StatusText(http.StatusBadRequest),
		Code:      "VALIDATION_ERROR",
		Message:   message,
		Status:    http.StatusBadRequest,
		Errors:    validationErrors,
		RequestID: reqID,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(resp)
}
