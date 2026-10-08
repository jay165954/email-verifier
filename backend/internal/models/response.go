package models

import "time"

// APIResponse wraps successful JSON responses
type APIResponse struct {
	Success   bool        `json:"success"`
	Data      interface{} `json:"data,omitempty"`
	Message   string      `json:"message,omitempty"`
	RequestID string      `json:"request_id,omitempty"`
}

// ValidationErrorItem represents a field-level error detail
type ValidationErrorItem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
}

// ErrorResponse represents a standardized JSON error payload
type ErrorResponse struct {
	Success   bool                  `json:"success"`
	Error     string                `json:"error"`
	Code      string                `json:"code,omitempty"` // Machine-readable error code (e.g. "INVALID_EMAIL", "INSUFFICIENT_CREDITS")
	Message   string                `json:"message"`
	Status    int                   `json:"status"`
	Errors    []ValidationErrorItem `json:"errors,omitempty"` // Granular field validation errors
	RequestID string                `json:"request_id,omitempty"`
}

// PaginationMeta describes dataset paging for list queries
type PaginationMeta struct {
	Page       int  `json:"page"`
	Limit      int  `json:"limit"`
	Total      int  `json:"total"`
	TotalPages int  `json:"total_pages"`
	HasMore    bool `json:"has_more"`
}

// PaginatedResponse wraps collection endpoints with pagination metadata
type PaginatedResponse struct {
	Success    bool           `json:"success"`
	Data       interface{}    `json:"data"`
	Pagination PaginationMeta `json:"pagination"`
	RequestID  string         `json:"request_id,omitempty"`
}

// HealthStatus represents service diagnostics
type HealthStatus struct {
	Status      string            `json:"status"` // "healthy", "degraded"
	Service     string            `json:"service"`
	Version     string            `json:"version"`
	Environment string            `json:"environment"`
	Timestamp   time.Time         `json:"timestamp"`
	Components  map[string]string `json:"components"`
}
