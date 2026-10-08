package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/internal/services"
	"github.com/emailverifierpro/backend/pkg/csvutil"
	"github.com/emailverifierpro/backend/pkg/storage"
)

// BulkJSONRequest allows submitting bulk jobs via JSON payload
type BulkJSONRequest struct {
	FileName string   `json:"file_name"`
	CSVData  string   `json:"csv_data,omitempty"`
	Emails   []string `json:"emails,omitempty"`
}

// BulkUploadHandler handles POST /api/v1/bulk/verify
func BulkUploadHandler(bulkSvc services.BulkVerificationService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed: must be POST")
			return
		}

		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondError(w, r, http.StatusUnauthorized, "Authentication required")
			return
		}

		var (
			fileName string
			reader   io.Reader
		)

		contentType := r.Header.Get("Content-Type")

		// 1. Handle multipart/form-data upload
		if strings.HasPrefix(contentType, "multipart/form-data") {
			// Limit multipart parsing to max allowed size + buffer
			if err := r.ParseMultipartForm(csvutil.MaxCSVSizeBytes); err != nil {
				middleware.RespondError(w, r, http.StatusBadRequest, "Failed to parse multipart form: "+err.Error())
				return
			}

			file, header, err := r.FormFile("file")
			if err != nil {
				middleware.RespondError(w, r, http.StatusBadRequest, "Missing 'file' field in multipart form upload")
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
				middleware.RespondError(w, r, http.StatusBadRequest, "Failed to read request body")
				return
			}

			if err := json.Unmarshal(bodyBytes, &req); err != nil {
				middleware.RespondError(w, r, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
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
					buf.WriteString(e + "\n")
				}
				reader = &buf
			} else {
				middleware.RespondError(w, r, http.StatusBadRequest, "Request must provide 'file' upload, 'csv_data', or 'emails' array")
				return
			}
		}

		// 3. Sanitize filename and validate MIME / size
		safeFileName := storage.SanitizeFilename(fileName)
		validReader, sourceSize, err := storage.ValidateAndBufferCSV(reader, storage.DefaultMaxFileSize)
		if err != nil {
			if errors.Is(err, storage.ErrFileTooLarge) || errors.Is(err, csvutil.ErrFileTooLarge) {
				middleware.RespondError(w, r, http.StatusRequestEntityTooLarge, err.Error())
				return
			}
			middleware.RespondError(w, r, http.StatusBadRequest, "File validation failed: "+err.Error())
			return
		}

		// Read bytes for both CSV row parsing and S3 upload
		rawBytes, readErr := io.ReadAll(validReader)
		if readErr != nil {
			middleware.RespondError(w, r, http.StatusBadRequest, "Failed to read file payload: "+readErr.Error())
			return
		}

		// 4. Parse and Validate CSV structure, columns, and rows
		parsed, err := csvutil.ParseAndValidateCSV(bytes.NewReader(rawBytes), storage.DefaultMaxFileSize)
		if err != nil {
			if errors.Is(err, csvutil.ErrFileTooLarge) {
				middleware.RespondError(w, r, http.StatusRequestEntityTooLarge, err.Error())
				return
			}
			middleware.RespondError(w, r, http.StatusBadRequest, "CSV validation failed: "+err.Error())
			return
		}

		if sourceSize <= 0 {
			sourceSize = int64(len(rawBytes))
		}

		// 5. Create Bulk Verification Job, upload to S3, and push tasks to Redis queue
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
				middleware.RespondError(w, r, http.StatusPaymentRequired, "Insufficient credits for bulk verification job")
				return
			}
			middleware.RespondError(w, r, http.StatusInternalServerError, "Failed to create bulk verification job: "+err.Error())
			return
		}

		// 5. Return 202 Accepted with bulk job metadata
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

// BulkJobsHandler routes GET /api/v1/bulk/jobs, GET /api/v1/bulk/jobs/{id},
// POST /api/v1/bulk/jobs/{id}/cancel, and GET /api/v1/bulk/jobs/{id}/download
func BulkJobsHandler(bulkSvc services.BulkVerificationService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondError(w, r, http.StatusUnauthorized, "Authentication required")
			return
		}

		// Normalize path
		cleanPath := strings.TrimPrefix(r.URL.Path, "/api/v1/bulk/jobs")
		cleanPath = strings.TrimPrefix(cleanPath, "/")

		// Case 1: GET /api/v1/bulk/jobs (List user's bulk jobs)
		if cleanPath == "" {
			if r.Method != http.MethodGet {
				middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed: must be GET")
				return
			}

			offset := 0
			limit := 50
			if oStr := r.URL.Query().Get("offset"); oStr != "" {
				if parsedO, err := strconv.Atoi(oStr); err == nil && parsedO >= 0 {
					offset = parsedO
				}
			}
			if lStr := r.URL.Query().Get("limit"); lStr != "" {
				if parsedL, err := strconv.Atoi(lStr); err == nil && parsedL > 0 && parsedL <= 100 {
					limit = parsedL
				}
			}

			jobs, err := bulkSvc.ListJobs(r.Context(), authUser.ID, offset, limit)
			if err != nil {
				middleware.RespondError(w, r, http.StatusInternalServerError, "Failed to list bulk verification jobs")
				return
			}

			middleware.RespondJSON(w, r, http.StatusOK, map[string]interface{}{
				"jobs":   jobs,
				"count":  len(jobs),
				"offset": offset,
				"limit":  limit,
			})
			return
		}

		// Case 2: Sub-resource paths on /api/v1/bulk/jobs/{id}/...
		parts := strings.Split(cleanPath, "/")
		jobID := parts[0]

		if len(parts) == 1 {
			// GET /api/v1/bulk/jobs/{id}
			if r.Method != http.MethodGet {
				middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed: must be GET")
				return
			}

			progress, err := bulkSvc.GetJobProgress(r.Context(), authUser.ID, jobID)
			if err != nil {
				if errors.Is(err, services.ErrBulkJobNotFound) {
					middleware.RespondError(w, r, http.StatusNotFound, "Bulk verification job not found")
					return
				}
				if errors.Is(err, services.ErrUnauthorizedBulkAccess) {
					middleware.RespondError(w, r, http.StatusForbidden, "Unauthorized access to bulk verification job")
					return
				}
				middleware.RespondError(w, r, http.StatusInternalServerError, "Failed to retrieve job progress")
				return
			}

			middleware.RespondJSON(w, r, http.StatusOK, progress)
			return
		}

		action := parts[1]
		switch action {
		case "cancel":
			// POST /api/v1/bulk/jobs/{id}/cancel
			if r.Method != http.MethodPost {
				middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed: must be POST")
				return
			}

			cancelResp, err := bulkSvc.CancelJob(r.Context(), authUser.ID, jobID)
			if err != nil {
				if errors.Is(err, services.ErrBulkJobNotFound) {
					middleware.RespondError(w, r, http.StatusNotFound, "Bulk verification job not found")
					return
				}
				if errors.Is(err, services.ErrUnauthorizedBulkAccess) {
					middleware.RespondError(w, r, http.StatusForbidden, "Unauthorized access to bulk verification job")
					return
				}
				if errors.Is(err, services.ErrCannotCancelCompletedJob) {
					middleware.RespondError(w, r, http.StatusConflict, err.Error())
					return
				}
				middleware.RespondError(w, r, http.StatusInternalServerError, "Failed to cancel bulk verification job")
				return
			}

			middleware.RespondJSON(w, r, http.StatusOK, cancelResp)
			return

		case "presigned-download":
			// GET /api/v1/bulk/jobs/{id}/presigned-download
			if r.Method != http.MethodGet {
				middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed: must be GET")
				return
			}

			ttlSec := 900 // Default 15 minutes
			if ttlParam := r.URL.Query().Get("ttl"); ttlParam != "" {
				if parsedTTL, err := strconv.Atoi(ttlParam); err == nil && parsedTTL > 0 && parsedTTL <= 86400 {
					ttlSec = parsedTTL
				}
			}

			presignedResp, err := bulkSvc.GetPresignedDownloadURL(r.Context(), authUser.ID, jobID, time.Duration(ttlSec)*time.Second)
			if err != nil {
				if errors.Is(err, services.ErrBulkJobNotFound) {
					middleware.RespondError(w, r, http.StatusNotFound, "Bulk verification job not found")
					return
				}
				if errors.Is(err, services.ErrUnauthorizedBulkAccess) {
					middleware.RespondError(w, r, http.StatusForbidden, "Unauthorized access to bulk verification job")
					return
				}
				if errors.Is(err, services.ErrEmptyJobResults) {
					middleware.RespondError(w, r, http.StatusConflict, err.Error())
					return
				}
				middleware.RespondError(w, r, http.StatusInternalServerError, "Failed to generate presigned download URL: "+err.Error())
				return
			}

			middleware.RespondJSON(w, r, http.StatusOK, presignedResp)
			return

		case "download":
			// GET /api/v1/bulk/jobs/{id}/download
			if r.Method != http.MethodGet {
				middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed: must be GET")
				return
			}

			// If client explicitly requests presigned JSON response
			if r.URL.Query().Get("presigned") == "true" {
				presignedResp, err := bulkSvc.GetPresignedDownloadURL(r.Context(), authUser.ID, jobID, 15*time.Minute)
				if err == nil && presignedResp != nil {
					middleware.RespondJSON(w, r, http.StatusOK, presignedResp)
					return
				}
			}

			// If client requests automatic HTTP 302 redirect to S3 presigned URL
			if r.URL.Query().Get("redirect") == "true" {
				presignedResp, err := bulkSvc.GetPresignedDownloadURL(r.Context(), authUser.ID, jobID, 15*time.Minute)
				if err == nil && presignedResp != nil {
					http.Redirect(w, r, presignedResp.DownloadURL, http.StatusFound)
					return
				}
			}

			csvBytes, fileName, err := bulkSvc.DownloadResultsCSV(r.Context(), authUser.ID, jobID)
			if err != nil {
				if errors.Is(err, services.ErrBulkJobNotFound) {
					middleware.RespondError(w, r, http.StatusNotFound, "Bulk verification job not found")
					return
				}
				if errors.Is(err, services.ErrUnauthorizedBulkAccess) {
					middleware.RespondError(w, r, http.StatusForbidden, "Unauthorized access to bulk verification job")
					return
				}
				middleware.RespondError(w, r, http.StatusInternalServerError, "Failed to export verification results CSV: "+err.Error())
				return
			}

			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fileName))
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(csvBytes)
			return

		default:
			middleware.RespondError(w, r, http.StatusNotFound, "Unknown action: "+action)
			return
		}
	}
}
