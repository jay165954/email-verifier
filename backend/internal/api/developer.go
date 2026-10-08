package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/internal/services"
	"github.com/emailverifierpro/backend/internal/verifier"
	"github.com/emailverifierpro/backend/pkg/credits"
	"github.com/emailverifierpro/backend/pkg/csvutil"
	"github.com/emailverifierpro/backend/pkg/storage"
)

// DeveloperResultDTO represents a clean, sanitized verification result for API consumers
type DeveloperResultDTO struct {
	ID                   string                       `json:"id"`
	Email                string                       `json:"email"`
	Status               string                       `json:"status"` // deliverable, undeliverable, risky, unknown
	Score                int                          `json:"score"`  // 0 - 100
	RiskLevel            string                       `json:"risk_level"`
	Reason               string                       `json:"reason"`
	IsDeliverable        bool                         `json:"is_deliverable"`
	IsRisky              bool                         `json:"is_risky"`
	IsDisposable         bool                         `json:"is_disposable"`
	IsRole               bool                         `json:"is_role"`
	IsCatchAll           bool                         `json:"is_catch_all"`
	Domain               string                       `json:"domain"`
	Provider             string                       `json:"provider"`
	VerifiedAt           time.Time                    `json:"verified_at"`
	VerificationDuration float64                      `json:"verification_duration"`
	Freshness            string                       `json:"freshness"`
	IsCached             bool                         `json:"is_cached"`
	Checks               []verifier.VerificationCheck `json:"checks,omitempty"`
}

// DeveloperJobDTO represents a sanitized bulk verification job status
type DeveloperJobDTO struct {
	ID                 string     `json:"id"`
	FileName           string     `json:"file_name"`
	Status             string     `json:"status"`
	TotalRows          int        `json:"total_rows"`
	UniqueEmails       int        `json:"unique_emails"`
	ProcessedCount     int        `json:"processed_count"`
	DeliverableCount   int        `json:"deliverable_count"`
	UndeliverableCount int        `json:"undeliverable_count"`
	RiskyCount         int        `json:"risky_count"`
	UnknownCount       int        `json:"unknown_count"`
	ProgressPercent    float64    `json:"progress_percent"`
	CreditsReserved    int64      `json:"credits_reserved"`
	CreditsConsumed    int64      `json:"credits_consumed"`
	CreditsRefunded    int64      `json:"credits_refunded"`
	CreatedAt          time.Time  `json:"created_at"`
	CompletedAt        *time.Time `json:"completed_at,omitempty"`
}

// DeveloperCreditsDTO represents a sanitized credit metrics object
type DeveloperCreditsDTO struct {
	Balance           int64     `json:"balance"`
	Reserved          int64     `json:"reserved"`
	Available         int64     `json:"available"`
	LifetimePurchased int64     `json:"lifetime_purchased"`
	LifetimeConsumed  int64     `json:"lifetime_consumed"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func toDeveloperResultDTO(res *models.SingleVerificationResponse) DeveloperResultDTO {
	return DeveloperResultDTO{
		ID:                   res.ID,
		Email:                res.Email,
		Status:               res.Status,
		Score:                res.Score,
		RiskLevel:            res.RiskLevel,
		Reason:               res.Reason,
		IsDeliverable:        res.IsDeliverable,
		IsRisky:              res.IsRisky,
		IsDisposable:         res.IsDisposable,
		IsRole:               res.IsRole,
		IsCatchAll:           res.IsCatchAll,
		Domain:               res.Domain,
		Provider:             res.Provider,
		VerifiedAt:           res.VerifiedAt,
		VerificationDuration: res.VerificationDuration,
		Freshness:            res.Freshness,
		IsCached:             res.IsCached,
		Checks:               res.Checks,
	}
}

func toDeveloperJobFromProgressDTO(job *models.BulkJobProgress) DeveloperJobDTO {
	return DeveloperJobDTO{
		ID:                 job.JobID,
		FileName:           job.FileName,
		Status:             job.Status,
		TotalRows:          job.TotalRows,
		UniqueEmails:       job.TotalRows,
		ProcessedCount:     job.ProcessedRows,
		DeliverableCount:   job.DeliverableCount,
		UndeliverableCount: job.UndeliverableCount,
		RiskyCount:         job.RiskyCount,
		UnknownCount:       job.UnknownCount,
		ProgressPercent:    job.ProgressPercentage,
		CreditsReserved:    job.CreditsReserved,
		CreditsConsumed:    job.CreditsUsed,
		CreditsRefunded:    0,
		CreatedAt:          job.CreatedAt,
		CompletedAt:        nil,
	}
}

func toDeveloperJobFromJobDTO(job *models.BulkVerificationJob) DeveloperJobDTO {
	pct := 0.0
	if job.TotalRows > 0 {
		pct = (float64(job.ProcessedRows) / float64(job.TotalRows)) * 100.0
	}
	return DeveloperJobDTO{
		ID:                 job.ID,
		FileName:           job.FileName,
		Status:             job.Status,
		TotalRows:          job.TotalRows,
		UniqueEmails:       job.TotalRows - job.DuplicateCount,
		ProcessedCount:     job.ProcessedRows,
		DeliverableCount:   job.DeliverableCount,
		UndeliverableCount: job.UndeliverableCount,
		RiskyCount:         job.RiskyCount,
		UnknownCount:       job.UnknownCount,
		ProgressPercent:    pct,
		CreditsReserved:    job.CreditsReserved,
		CreditsConsumed:    job.CreditsUsed,
		CreditsRefunded:    0,
		CreatedAt:          job.CreatedAt,
		CompletedAt:        job.CompletedAt,
	}
}

// DeveloperBulkHandler handles POST /api/v1/bulk (JSON or multipart CSV batch verification)
func DeveloperBulkHandler(bulkSvc services.BulkVerificationService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			middleware.RespondErrorCode(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed: must be POST")
			return
		}

		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondErrorCode(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
			return
		}

		var (
			fileName string
			reader   io.Reader
		)

		contentType := r.Header.Get("Content-Type")

		// 1. Handle multipart/form-data upload
		if strings.HasPrefix(contentType, "multipart/form-data") {
			if err := r.ParseMultipartForm(csvutil.MaxCSVSizeBytes); err != nil {
				middleware.RespondErrorCode(w, r, http.StatusBadRequest, "INVALID_MULTIPART", "Failed to parse multipart form: "+err.Error())
				return
			}

			file, header, err := r.FormFile("file")
			if err != nil {
				middleware.RespondValidationError(w, r, "Missing required file upload", []models.ValidationErrorItem{
					{Field: "file", Message: "Missing 'file' field in multipart form upload", Code: "REQUIRED_FIELD"},
				})
				return
			}
			defer file.Close()

			fileName = filepath.Base(header.Filename)
			if fileName == "" || fileName == "." {
				fileName = "upload.csv"
			}
			reader = file
		} else {
			// 2. Handle application/json payload
			var req BulkJSONRequest
			bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, csvutil.MaxCSVSizeBytes+1024))
			if err != nil {
				middleware.RespondErrorCode(w, r, http.StatusBadRequest, "INVALID_REQUEST_BODY", "Failed to read request body")
				return
			}

			if err := json.Unmarshal(bodyBytes, &req); err != nil {
				middleware.RespondErrorCode(w, r, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload: "+err.Error())
				return
			}

			fileName = req.FileName
			if fileName == "" {
				fileName = "bulk_upload.csv"
			}

			if req.CSVData != "" {
				reader = strings.NewReader(req.CSVData)
			} else if len(req.Emails) > 0 {
				var buf bytes.Buffer
				buf.WriteString("email\n")
				for _, e := range req.Emails {
					buf.WriteString(strings.TrimSpace(e) + "\n")
				}
				reader = &buf
			} else {
				middleware.RespondValidationError(w, r, "Validation failed", []models.ValidationErrorItem{
					{Field: "emails", Message: "Request must provide 'emails' array, 'csv_data', or multipart 'file'", Code: "REQUIRED_FIELD"},
				})
				return
			}
		}

		safeFileName := storage.SanitizeFilename(fileName)
		validReader, sourceSize, err := storage.ValidateAndBufferCSV(reader, storage.DefaultMaxFileSize)
		if err != nil {
			if errors.Is(err, storage.ErrFileTooLarge) || errors.Is(err, csvutil.ErrFileTooLarge) {
				middleware.RespondErrorCode(w, r, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", err.Error())
				return
			}
			middleware.RespondErrorCode(w, r, http.StatusBadRequest, "INVALID_FILE", "File validation failed: "+err.Error())
			return
		}

		rawBytes, readErr := io.ReadAll(validReader)
		if readErr != nil {
			middleware.RespondErrorCode(w, r, http.StatusBadRequest, "READ_ERROR", "Failed to read file payload: "+readErr.Error())
			return
		}

		parsed, err := csvutil.ParseAndValidateCSV(bytes.NewReader(rawBytes), storage.DefaultMaxFileSize)
		if err != nil {
			if errors.Is(err, csvutil.ErrFileTooLarge) {
				middleware.RespondErrorCode(w, r, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", err.Error())
				return
			}
			middleware.RespondErrorCode(w, r, http.StatusBadRequest, "CSV_PARSE_ERROR", "CSV validation failed: "+err.Error())
			return
		}

		if len(parsed.UniqueEmails) == 0 {
			middleware.RespondValidationError(w, r, "No valid email addresses found in payload", []models.ValidationErrorItem{
				{Field: "emails", Message: "No valid email addresses found in input data", Code: "EMPTY_EMAIL_LIST"},
			})
			return
		}

		if sourceSize <= 0 {
			sourceSize = int64(len(rawBytes))
		}

		job, err := bulkSvc.CreateBulkJobWithSource(
			r.Context(),
			authUser.ID,
			safeFileName,
			parsed.UniqueEmails,
			parsed.TotalRows,
			parsed.DuplicatesRemoved,
			bytes.NewReader(rawBytes),
			sourceSize,
		)
		if err != nil {
			if errors.Is(err, services.ErrInsufficientCredits) {
				middleware.RespondErrorCode(w, r, http.StatusPaymentRequired, "INSUFFICIENT_CREDITS", "Insufficient credits for bulk verification job")
				return
			}
			middleware.RespondErrorCode(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create bulk verification job: "+err.Error())
			return
		}

		resp := models.BulkUploadResponse{
			JobID:             job.ID,
			FileName:          job.FileName,
			Status:            job.Status,
			TotalRows:         parsed.TotalRows,
			UniqueEmails:      len(parsed.UniqueEmails),
			DuplicatesRemoved: parsed.DuplicatesRemoved,
			CreditsReserved:   job.CreditsReserved,
			CreatedAt:         job.CreatedAt,
		}

		middleware.RespondJSON(w, r, http.StatusAccepted, resp)
	}
}

// DeveloperResultsHandler handles GET /api/v1/results and GET /api/v1/results/:id
func DeveloperResultsHandler(verifyService services.VerificationService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondErrorCode(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
			return
		}

		if r.Method != http.MethodGet {
			middleware.RespondErrorCode(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed: must be GET")
			return
		}

		path := strings.TrimPrefix(r.URL.Path, "/api/v1/results")
		path = strings.TrimPrefix(path, "/")

		// Case 1: GET /api/v1/results - List records with pagination
		if path == "" {
			page := 1
			if pParam := r.URL.Query().Get("page"); pParam != "" {
				if p, err := strconv.Atoi(pParam); err == nil && p > 0 {
					page = p
				}
			}

			limit := 20
			if limitParam := r.URL.Query().Get("limit"); limitParam != "" {
				if l, err := strconv.Atoi(limitParam); err == nil && l > 0 && l <= 100 {
					limit = l
				}
			}

			offset := (page - 1) * limit
			status := r.URL.Query().Get("status")
			search := r.URL.Query().Get("search")

			records, total, err := verifyService.ListVerifications(r.Context(), authUser.ID, limit, offset, status, search)
			if err != nil {
				middleware.RespondErrorCode(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to retrieve verification results: "+err.Error())
				return
			}

			dtos := make([]DeveloperResultDTO, 0, len(records))
			for _, rec := range records {
				dtos = append(dtos, toDeveloperResultDTO(rec))
			}

			middleware.RespondPaginated(w, r, http.StatusOK, dtos, page, limit, total)
			return
		}

		// Case 2: GET /api/v1/results/:id - Single Result Detail
		resultID := path
		result, err := verifyService.GetVerificationResult(r.Context(), resultID)
		if err != nil {
			middleware.RespondErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "Verification result not found")
			return
		}

		// Tenant isolation enforcement
		if result.UserID != "" && result.UserID != authUser.ID {
			middleware.RespondErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "Unauthorized access to verification result")
			return
		}

		dto := toDeveloperResultDTO(result)
		middleware.RespondJSON(w, r, http.StatusOK, dto)
	}
}

// DeveloperJobsHandler handles GET /api/v1/jobs and GET /api/v1/jobs/:id
func DeveloperJobsHandler(bulkSvc services.BulkVerificationService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondErrorCode(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
			return
		}

		if r.Method != http.MethodGet {
			middleware.RespondErrorCode(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed: must be GET")
			return
		}

		path := strings.TrimPrefix(r.URL.Path, "/api/v1/jobs")
		path = strings.TrimPrefix(path, "/")

		// Case 1: GET /api/v1/jobs - List user's bulk jobs with pagination
		if path == "" {
			page := 1
			if pParam := r.URL.Query().Get("page"); pParam != "" {
				if p, err := strconv.Atoi(pParam); err == nil && p > 0 {
					page = p
				}
			}

			limit := 20
			if lParam := r.URL.Query().Get("limit"); lParam != "" {
				if l, err := strconv.Atoi(lParam); err == nil && l > 0 && l <= 100 {
					limit = l
				}
			}

			offset := (page - 1) * limit
			jobs, err := bulkSvc.ListJobs(r.Context(), authUser.ID, offset, limit)
			if err != nil {
				middleware.RespondErrorCode(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list bulk verification jobs")
				return
			}

			dtos := make([]DeveloperJobDTO, 0, len(jobs))
			for _, j := range jobs {
				dtos = append(dtos, toDeveloperJobFromJobDTO(j))
			}

			// For pagination, estimate total or count
			total := len(jobs)
			if len(jobs) == limit {
				total = offset + limit + 1 // Indicates more available
			}

			middleware.RespondPaginated(w, r, http.StatusOK, dtos, page, limit, total)
			return
		}

		// Case 2: GET /api/v1/jobs/:id - Single Job Progress Detail
		jobID := path
		progress, err := bulkSvc.GetJobProgress(r.Context(), authUser.ID, jobID)
		if err != nil {
			if errors.Is(err, services.ErrBulkJobNotFound) {
				middleware.RespondErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "Bulk verification job not found")
				return
			}
			if errors.Is(err, services.ErrUnauthorizedBulkAccess) {
				middleware.RespondErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "Unauthorized access to bulk verification job")
				return
			}
			middleware.RespondErrorCode(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to retrieve job status")
			return
		}

		dto := toDeveloperJobFromProgressDTO(progress)
		middleware.RespondJSON(w, r, http.StatusOK, dto)
	}
}

// DeveloperCreditsHandler handles GET /api/v1/credits
func DeveloperCreditsHandler(creditSvc credits.CreditService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondErrorCode(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
			return
		}

		if r.Method != http.MethodGet {
			middleware.RespondErrorCode(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed: must be GET")
			return
		}

		account, err := creditSvc.GetBalance(r.Context(), authUser.ID)
		if err != nil {
			middleware.RespondErrorCode(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to retrieve credit balance: "+err.Error())
			return
		}

		dto := DeveloperCreditsDTO{
			Balance:           account.Balance,
			Reserved:          account.Reserved,
			Available:         account.Available,
			LifetimePurchased: account.LifetimePurchased,
			LifetimeConsumed:  account.LifetimeConsumed,
			UpdatedAt:         account.UpdatedAt,
		}

		middleware.RespondJSON(w, r, http.StatusOK, dto)
	}
}
