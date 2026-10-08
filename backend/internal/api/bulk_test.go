package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/internal/auth"
	"github.com/emailverifierpro/backend/internal/config"
	"github.com/emailverifierpro/backend/internal/database"
	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/internal/services"
	"github.com/emailverifierpro/backend/pkg/queue"
	"github.com/emailverifierpro/backend/pkg/storage"
)

func setupBulkAPITestEnv() (http.Handler, services.VerificationService, services.BulkVerificationService, string) {
	jwtSecret := "super-secure-bulk-test-secret-key-32b"
	cfg := &config.Config{
		Environment:            "test",
		Port:                   "8080",
		DatabaseURL:            "postgresql://postgres:postgres@localhost:5432/verifier_db?sslmode=disable",
		SupabaseURL:            "https://example.supabase.co",
		SupabaseServiceRoleKey: "secret_service_role_key_never_leak",
		AppURL:                 "https://example.com",
		APIURL:                 "https://api.example.com",
		CORSOrigins:            []string{"https://example.com", "http://localhost:3000"},
		JWTSecret:              jwtSecret,
		RateLimitRPM:           10000,
	}
	db := database.NewClient(cfg.DatabaseURL)

	mockRedis := queue.NewMockRedisClient()
	jobQueue := queue.NewRedisJobQueue(mockRedis, queue.QueueConfig{})
	mockStorage := storage.NewMockStorageClient("test-bulk-bucket")

	verifySvc := services.NewVerificationService(services.VerificationServiceConfig{
		Database: db,
	})
	userSvc := services.NewUserService(db)
	userSvc.SetVerificationService(verifySvc)

	bulkSvc := services.NewBulkVerificationService(services.BulkServiceConfig{
		Database:            db,
		JobQueue:            jobQueue,
		RedisClient:         mockRedis,
		VerificationService: verifySvc,
		Storage:             mockStorage,
	})

	authMw := middleware.NewAuthMiddleware(middleware.AuthMiddlewareConfig{
		JWTSecret: jwtSecret,
	})

	router := NewRouter(RouterConfig{
		Config:              cfg,
		Database:            db,
		RedisClient:         mockRedis,
		JobQueue:            jobQueue,
		UserService:         userSvc,
		VerificationService: verifySvc,
		BulkService:         bulkSvc,
		Storage:             mockStorage,
		AuthMiddleware:      authMw,
	})

	// Generate valid test JWT token for test user
	token, _ := auth.GenerateTestToken("user-bulk-test", "bulkuser@example.com", "authenticated", jwtSecret, 1*time.Hour)
	return router, verifySvc, bulkSvc, token
}

func TestBulkUpload_Unauthenticated(t *testing.T) {
	router, _, _, _ := setupBulkAPITestEnv()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/bulk/verify", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized, got %d", rr.Code)
	}
}

func TestBulkUpload_MethodNotAllowed(t *testing.T) {
	router, _, _, token := setupBulkAPITestEnv()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/bulk/verify", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405 Method Not Allowed, got %d", rr.Code)
	}
}

func TestBulkUpload_MultipartCSV_Success(t *testing.T) {
	router, verifySvc, _, token := setupBulkAPITestEnv()
	verifySvc.SetCredits("user-bulk-test", 100)

	csvContent := `email,first_name,last_name
Alice@example.com,Alice,Smith
bob@example.com,Bob,Jones
ALICE@EXAMPLE.COM,Alice,Duplicate
`
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "customers.csv")
	if err != nil {
		t.Fatalf("failed to create form file: %v", err)
	}
	_, _ = part.Write([]byte(csvContent))
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/bulk/verify", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted, got %d: %s", rr.Code, rr.Body.String())
	}

	var apiResp models.APIResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &apiResp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	dataBytes, _ := json.Marshal(apiResp.Data)
	var resp models.BulkUploadResponse
	if err := json.Unmarshal(dataBytes, &resp); err != nil {
		t.Fatalf("failed to parse BulkUploadResponse: %v", err)
	}

	if resp.JobID == "" {
		t.Error("expected non-empty job_id")
	}
	if resp.Status != models.BulkStatusQueued {
		t.Errorf("expected status 'queued', got '%s'", resp.Status)
	}
	if resp.TotalRows != 3 {
		t.Errorf("expected 3 total rows, got %d", resp.TotalRows)
	}
	if resp.UniqueEmails != 2 {
		t.Errorf("expected 2 unique emails, got %d", resp.UniqueEmails)
	}
	if resp.DuplicatesRemoved != 1 {
		t.Errorf("expected 1 duplicate removed, got %d", resp.DuplicatesRemoved)
	}
	if resp.CreditsReserved != 2 {
		t.Errorf("expected 2 credits reserved, got %d", resp.CreditsReserved)
	}

	// Verify credits balance was reduced by reserved credits (100 - 2 = 98)
	bal, _ := verifySvc.GetCredits(req.Context(), "user-bulk-test")
	if bal != 98 {
		t.Errorf("expected 98 credits remaining, got %d", bal)
	}
}

func TestBulkUpload_InsufficientCredits(t *testing.T) {
	router, verifySvc, _, token := setupBulkAPITestEnv()
	verifySvc.SetCredits("user-bulk-test", 2) // Only 2 credits available

	// Attempt to upload 4 unique emails
	jsonBody := `{"file_name":"big_list.csv","emails":["1@test.com","2@test.com","3@test.com","4@test.com"]}`

	req := httptest.NewRequest(http.MethodPost, "/api/v1/bulk/verify", strings.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusPaymentRequired {
		t.Fatalf("expected 402 Payment Required, got %d: %s", rr.Code, rr.Body.String())
	}

	// Verify zero credits were deducted
	bal, _ := verifySvc.GetCredits(req.Context(), "user-bulk-test")
	if bal != 2 {
		t.Errorf("balance should remain 2, got %d", bal)
	}
}

func TestBulkUpload_MalformedCSV(t *testing.T) {
	router, verifySvc, _, token := setupBulkAPITestEnv()
	verifySvc.SetCredits("user-bulk-test", 100)

	// CSV with no email column
	noEmailCSV := "name,age,country\nJohn,30,USA\n"
	jsonBody := fmt.Sprintf(`{"file_name":"bad.csv","csv_data":%q}`, noEmailCSV)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/bulk/verify", strings.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request on missing email column, got %d", rr.Code)
	}
}

func TestBulkJobs_Progress_Cancel_Download_Flow(t *testing.T) {
	router, verifySvc, bulkSvc, token := setupBulkAPITestEnv()
	verifySvc.SetCredits("user-bulk-test", 100)

	// 1. Create a bulk job
	emails := []string{"good@test.com", "bad@test.com"}
	job, err := bulkSvc.CreateBulkJob(context.Background(), "user-bulk-test", "flow.csv", emails, 2, 0)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	// 2. Query Progress: GET /api/v1/bulk/jobs/{id}
	reqProgress := httptest.NewRequest(http.MethodGet, "/api/v1/bulk/jobs/"+job.ID, nil)
	reqProgress.Header.Set("Authorization", "Bearer "+token)
	rrProgress := httptest.NewRecorder()
	router.ServeHTTP(rrProgress, reqProgress)

	if rrProgress.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on progress, got %d: %s", rrProgress.Code, rrProgress.Body.String())
	}
	var apiResp models.APIResponse
	_ = json.Unmarshal(rrProgress.Body.Bytes(), &apiResp)
	progBytes, _ := json.Marshal(apiResp.Data)
	var prog models.BulkJobProgress
	_ = json.Unmarshal(progBytes, &prog)
	if prog.JobID != job.ID || prog.TotalRows != 2 {
		t.Errorf("unexpected progress payload: %+v", prog)
	}

	// 3. Simulate processing 1 item
	_ = bulkSvc.RecordJobResult(context.Background(), job.ID, &models.SingleVerificationResponse{
		Email:         "good@test.com",
		Status:        "deliverable",
		Score:         95,
		RiskLevel:     "low",
		Reason:        "valid_mailbox",
		Domain:        "test.com",
		Provider:      "standard",
		IsDeliverable: true,
		VerifiedAt:    time.Now().UTC(),
	}, false)

	// 4. Download verified CSV: GET /api/v1/bulk/jobs/{id}/download
	reqDownload := httptest.NewRequest(http.MethodGet, "/api/v1/bulk/jobs/"+job.ID+"/download", nil)
	reqDownload.Header.Set("Authorization", "Bearer "+token)
	rrDownload := httptest.NewRecorder()
	router.ServeHTTP(rrDownload, reqDownload)

	if rrDownload.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on download, got %d: %s", rrDownload.Code, rrDownload.Body.String())
	}
	if !strings.Contains(rrDownload.Header().Get("Content-Type"), "text/csv") {
		t.Errorf("expected text/csv Content-Type, got %s", rrDownload.Header().Get("Content-Type"))
	}
	if !strings.Contains(rrDownload.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("expected attachment in Content-Disposition, got %s", rrDownload.Header().Get("Content-Disposition"))
	}
	csvBody := rrDownload.Body.String()
	if !strings.Contains(csvBody, "good@test.com") {
		t.Errorf("expected row in downloaded CSV, got: %s", csvBody)
	}

	// 5. Cancel Job: POST /api/v1/bulk/jobs/{id}/cancel
	reqCancel := httptest.NewRequest(http.MethodPost, "/api/v1/bulk/jobs/"+job.ID+"/cancel", nil)
	reqCancel.Header.Set("Authorization", "Bearer "+token)
	rrCancel := httptest.NewRecorder()
	router.ServeHTTP(rrCancel, reqCancel)

	if rrCancel.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on cancel, got %d: %s", rrCancel.Code, rrCancel.Body.String())
	}
	var apiRespCancel models.APIResponse
	_ = json.Unmarshal(rrCancel.Body.Bytes(), &apiRespCancel)
	cancelBytes, _ := json.Marshal(apiRespCancel.Data)
	var cancelResp models.BulkCancelResponse
	_ = json.Unmarshal(cancelBytes, &cancelResp)
	// 2 reserved - 1 used = 1 refunded
	if cancelResp.CreditsRefunded != 1 {
		t.Errorf("expected 1 credit refunded, got %d", cancelResp.CreditsRefunded)
	}
}

func TestBulkJobs_TenantIsolation_UnauthorizedUser(t *testing.T) {
	router, _, bulkSvc, _ := setupBulkAPITestEnv()
	jwtSecret := "super-secure-bulk-test-secret-key-32b"

	// Create job owned by user-owner
	job, _ := bulkSvc.CreateBulkJob(context.Background(), "user-owner", "secret.csv", []string{"secret@corp.com"}, 1, 0)

	// Attacker tries to access with different user ID
	attackerToken, _ := auth.GenerateTestToken("user-attacker", "attacker@evil.com", "authenticated", jwtSecret, 1*time.Hour)

	// 1. Attacker tries to view progress
	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/bulk/jobs/"+job.ID, nil)
	req1.Header.Set("Authorization", "Bearer "+attackerToken)
	rr1 := httptest.NewRecorder()
	router.ServeHTTP(rr1, req1)
	if rr1.Code != http.StatusForbidden && rr1.Code != http.StatusNotFound {
		t.Errorf("expected 403 Forbidden on progress access, got %d", rr1.Code)
	}

	// 2. Attacker tries to cancel
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/bulk/jobs/"+job.ID+"/cancel", nil)
	req2.Header.Set("Authorization", "Bearer "+attackerToken)
	rr2 := httptest.NewRecorder()
	router.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusForbidden && rr2.Code != http.StatusNotFound {
		t.Errorf("expected 403 Forbidden on cancel, got %d", rr2.Code)
	}

	// 3. Attacker tries to download
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/bulk/jobs/"+job.ID+"/download", nil)
	req3.Header.Set("Authorization", "Bearer "+attackerToken)
	rr3 := httptest.NewRecorder()
	router.ServeHTTP(rr3, req3)
	if rr3.Code != http.StatusForbidden && rr3.Code != http.StatusNotFound {
		t.Errorf("expected 403 Forbidden on download, got %d", rr3.Code)
	}

	// 4. Attacker tries to obtain presigned download link
	req4 := httptest.NewRequest(http.MethodGet, "/api/v1/bulk/jobs/"+job.ID+"/presigned-download", nil)
	req4.Header.Set("Authorization", "Bearer "+attackerToken)
	rr4 := httptest.NewRecorder()
	router.ServeHTTP(rr4, req4)
	if rr4.Code != http.StatusForbidden && rr4.Code != http.StatusNotFound {
		t.Errorf("expected 403 Forbidden on presigned download, got %d", rr4.Code)
	}
}

func TestBulkUpload_MIMEValidation_ExecutableRejected(t *testing.T) {
	router, _, _, token := setupBulkAPITestEnv()

	// Construct multipart form with Windows PE executable magic bytes "MZ"
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "malicious.exe")
	if err != nil {
		t.Fatalf("failed to create form file: %v", err)
	}
	// Write MZ header
	_, _ = part.Write([]byte("MZ\x90\x00\x03\x00\x00\x00\x04\x00\x00\x00\xff\xff\x00\x00"))
	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/bulk/verify", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for executable file, got %d: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "invalid or prohibited MIME type") {
		t.Errorf("expected error message to mention MIME type, got: %s", rr.Body.String())
	}
}

func TestBulkJobs_PresignedDownload_Flow(t *testing.T) {
	router, verifySvc, bulkSvc, token := setupBulkAPITestEnv()
	ctx := context.Background()
	userID := "user-bulk-test"
	verifySvc.SetCredits(userID, 50)

	// Create job and record 1 deliverable result
	job, err := bulkSvc.CreateBulkJob(ctx, userID, "verified_batch.csv", []string{"test@domain.com"}, 1, 0)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	_ = bulkSvc.RecordJobResult(ctx, job.ID, &models.SingleVerificationResponse{
		Email:         "test@domain.com",
		Status:        "deliverable",
		Score:         98,
		RiskLevel:     "low",
		Reason:        "valid_mailbox",
		Domain:        "domain.com",
		IsDeliverable: true,
		VerifiedAt:    time.Now().UTC(),
	}, false)

	// 1. GET /api/v1/bulk/jobs/{id}/presigned-download
	reqPresign := httptest.NewRequest(http.MethodGet, "/api/v1/bulk/jobs/"+job.ID+"/presigned-download", nil)
	reqPresign.Header.Set("Authorization", "Bearer "+token)
	rrPresign := httptest.NewRecorder()
	router.ServeHTTP(rrPresign, reqPresign)

	if rrPresign.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on presigned-download, got %d: %s", rrPresign.Code, rrPresign.Body.String())
	}

	var presignWrapper models.APIResponse
	if err := json.Unmarshal(rrPresign.Body.Bytes(), &presignWrapper); err != nil {
		t.Fatalf("failed to parse JSON response: %v", err)
	}

	dataBytes, _ := json.Marshal(presignWrapper.Data)
	var presignResp models.PresignedDownloadResponse
	if err := json.Unmarshal(dataBytes, &presignResp); err != nil {
		t.Fatalf("failed to parse PresignedDownloadResponse: %v", err)
	}

	if presignResp.DownloadURL == "" {
		t.Fatal("expected non-empty download URL")
	}
	if !strings.Contains(presignResp.DownloadURL, "X-Amz-Signature=") {
		t.Errorf("expected presigned AWS signature in URL: %s", presignResp.DownloadURL)
	}
	if presignResp.ExpiresIn != 900 {
		t.Errorf("expected 900s expiration, got %d", presignResp.ExpiresIn)
	}

	// CRITICAL SECURITY ASSERTIONS:
	// Verify raw AWS secret keys or IDs are NEVER exposed in the JSON response
	bodyStr := rrPresign.Body.String()
	if strings.Contains(bodyStr, "secret_service_role_key") || strings.Contains(bodyStr, "AWS_SECRET_ACCESS_KEY") {
		t.Errorf("SECURITY LEAK: AWS secret key detected in response body: %s", bodyStr)
	}

	// 2. GET /api/v1/bulk/jobs/{id}/download?presigned=true
	reqQueryPresign := httptest.NewRequest(http.MethodGet, "/api/v1/bulk/jobs/"+job.ID+"/download?presigned=true", nil)
	reqQueryPresign.Header.Set("Authorization", "Bearer "+token)
	rrQueryPresign := httptest.NewRecorder()
	router.ServeHTTP(rrQueryPresign, reqQueryPresign)

	if rrQueryPresign.Code != http.StatusOK {
		t.Errorf("expected 200 OK with ?presigned=true, got %d", rrQueryPresign.Code)
	}

	// 3. GET /api/v1/bulk/jobs/{id}/download?redirect=true (should redirect 302 to presigned URL)
	reqRedirect := httptest.NewRequest(http.MethodGet, "/api/v1/bulk/jobs/"+job.ID+"/download?redirect=true", nil)
	reqRedirect.Header.Set("Authorization", "Bearer "+token)
	rrRedirect := httptest.NewRecorder()
	router.ServeHTTP(rrRedirect, reqRedirect)

	if rrRedirect.Code != http.StatusFound {
		t.Errorf("expected 302 Found with ?redirect=true, got %d", rrRedirect.Code)
	}
	loc := rrRedirect.Header().Get("Location")
	if loc == "" || !strings.Contains(loc, "X-Amz-Signature=") {
		t.Errorf("expected Location header with presigned URL on redirect, got: %s", loc)
	}
}
