package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/internal/auth"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/pkg/apikeys"
)

func TestDeveloperAPI_KeyAuthAndCredits(t *testing.T) {
	router, jwtSecret := setupTestRouter()

	// 1. Authenticate user via JWT to create a test API Key
	userToken, err := auth.GenerateTestToken("usr_dev_100", "dev100@company.com", "user", jwtSecret, 1*time.Hour)
	if err != nil {
		t.Fatalf("failed to generate jwt: %v", err)
	}

	createKeyReqBody := `{"name": "Production Server Key", "scopes": ["verify:read", "verify:write"]}`
	reqKey := httptest.NewRequest("POST", "/api/v1/keys", strings.NewReader(createKeyReqBody))
	reqKey.Header.Set("Authorization", "Bearer "+userToken)
	reqKey.Header.Set("Content-Type", "application/json")
	wKey := httptest.NewRecorder()
	router.ServeHTTP(wKey, reqKey)

	if wKey.Result().StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created for key generation, got %d (body: %s)", wKey.Result().StatusCode, wKey.Body.String())
	}

	var apiResp models.APIResponse
	if err := json.NewDecoder(wKey.Body).Decode(&apiResp); err != nil {
		t.Fatalf("failed to parse key response: %v", err)
	}
	dataBytes, _ := json.Marshal(apiResp.Data)
	var keyResp apikeys.CreateKeyResponse
	if err := json.Unmarshal(dataBytes, &keyResp); err != nil {
		t.Fatalf("failed to unmarshal key data: %v", err)
	}
	rawAPIKey := keyResp.RawKey
	if !strings.HasPrefix(rawAPIKey, "vfy_live_") {
		t.Fatalf("expected key to start with 'vfy_live_', got %s", rawAPIKey)
	}

	// 2. Test GET /api/v1/credits using Authorization: Bearer <API_KEY>
	reqCredits := httptest.NewRequest("GET", "/api/v1/credits", nil)
	reqCredits.Header.Set("Authorization", "Bearer "+rawAPIKey)
	wCredits := httptest.NewRecorder()
	router.ServeHTTP(wCredits, reqCredits)

	respCredits := wCredits.Result()
	if respCredits.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK from /api/v1/credits using Bearer API Key, got %d (body: %s)", respCredits.StatusCode, wCredits.Body.String())
	}

	// Check rate limit headers
	if limit := respCredits.Header.Get("X-RateLimit-Limit"); limit == "" {
		t.Errorf("expected X-RateLimit-Limit header to be present")
	}
	if remaining := respCredits.Header.Get("X-RateLimit-Remaining"); remaining == "" {
		t.Errorf("expected X-RateLimit-Remaining header to be present")
	}

	var creditsResp models.APIResponse
	if err := json.NewDecoder(respCredits.Body).Decode(&creditsResp); err != nil {
		t.Fatalf("failed to decode credits json: %v", err)
	}

	if !creditsResp.Success {
		t.Errorf("expected success true in response envelope")
	}
	if creditsResp.RequestID == "" {
		t.Errorf("expected non-empty request_id in response envelope")
	}

	creditsData, _ := json.Marshal(creditsResp.Data)
	var creds DeveloperCreditsDTO
	if err := json.Unmarshal(creditsData, &creds); err != nil {
		t.Fatalf("failed to unmarshal credits DTO: %v", err)
	}

	if creds.Balance != 100 {
		t.Errorf("expected initial 100 default balance, got %d", creds.Balance)
	}
}

func TestDeveloperAPI_VerifyEndpoint(t *testing.T) {
	router, jwtSecret := setupTestRouter()
	userToken, _ := auth.GenerateTestToken("usr_dev_verify", "dev_verify@test.com", "user", jwtSecret, 1*time.Hour)

	// Case 1: Missing email validation error
	invalidReq := httptest.NewRequest("POST", "/api/v1/verify", strings.NewReader(`{"email": ""}`))
	invalidReq.Header.Set("Authorization", "Bearer "+userToken)
	invalidReq.Header.Set("Content-Type", "application/json")
	wInv := httptest.NewRecorder()
	router.ServeHTTP(wInv, invalidReq)

	if wInv.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", wInv.Result().StatusCode)
	}

	var errResp models.ErrorResponse
	if err := json.NewDecoder(wInv.Body).Decode(&errResp); err != nil {
		t.Fatalf("failed to decode error json: %v", err)
	}

	if errResp.Success {
		t.Errorf("expected success to be false")
	}
	if errResp.Code != "VALIDATION_ERROR" {
		t.Errorf("expected error code 'VALIDATION_ERROR', got %s", errResp.Code)
	}
	if len(errResp.Errors) == 0 || errResp.Errors[0].Field != "email" {
		t.Errorf("expected field validation error for 'email', got: %+v", errResp.Errors)
	}
	if errResp.RequestID == "" {
		t.Errorf("expected request_id in error response")
	}

	// Case 2: Illegal character validation error
	illegalReq := httptest.NewRequest("POST", "/api/v1/verify", strings.NewReader(`{"email": "bad\r\nemail@domain.com"}`))
	illegalReq.Header.Set("Authorization", "Bearer "+userToken)
	illegalReq.Header.Set("Content-Type", "application/json")
	wIll := httptest.NewRecorder()
	router.ServeHTTP(wIll, illegalReq)

	if wIll.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", wIll.Result().StatusCode)
	}

	// Case 3: Valid verification execution
	validReq := httptest.NewRequest("POST", "/api/v1/verify", strings.NewReader(`{"email": "valid.developer@example.com"}`))
	validReq.Header.Set("Authorization", "Bearer "+userToken)
	validReq.Header.Set("Content-Type", "application/json")
	wVal := httptest.NewRecorder()
	router.ServeHTTP(wVal, validReq)

	if wVal.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for valid verification, got %d (body: %s)", wVal.Result().StatusCode, wVal.Body.String())
	}

	var okResp models.APIResponse
	if err := json.NewDecoder(wVal.Body).Decode(&okResp); err != nil {
		t.Fatalf("failed to decode verification response: %v", err)
	}

	if !okResp.Success {
		t.Errorf("expected success true")
	}
	if okResp.RequestID == "" {
		t.Errorf("expected request_id in response")
	}
}

func TestDeveloperAPI_BulkAndJobsEndpoints(t *testing.T) {
	router, jwtSecret := setupTestRouter()
	userToken, _ := auth.GenerateTestToken("usr_dev_bulk", "dev_bulk@test.com", "user", jwtSecret, 1*time.Hour)

	// 1. Submit batch via POST /api/v1/bulk (JSON emails array)
	payload := `{"emails": ["alice@company.com", "bob@startup.io"], "file_name": "developer_test_list.csv"}`
	bulkReq := httptest.NewRequest("POST", "/api/v1/bulk", strings.NewReader(payload))
	bulkReq.Header.Set("Authorization", "Bearer "+userToken)
	bulkReq.Header.Set("Content-Type", "application/json")
	wBulk := httptest.NewRecorder()
	router.ServeHTTP(wBulk, bulkReq)

	if wBulk.Result().StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted, got %d (body: %s)", wBulk.Result().StatusCode, wBulk.Body.String())
	}

	var bulkResp models.APIResponse
	if err := json.NewDecoder(wBulk.Body).Decode(&bulkResp); err != nil {
		t.Fatalf("failed to decode bulk upload response: %v", err)
	}

	if !bulkResp.Success {
		t.Errorf("expected success true")
	}

	bData, _ := json.Marshal(bulkResp.Data)
	var uploadData models.BulkUploadResponse
	if err := json.Unmarshal(bData, &uploadData); err != nil {
		t.Fatalf("failed to unmarshal upload response data: %v", err)
	}

	if uploadData.JobID == "" {
		t.Fatalf("expected non-empty job_id")
	}
	if uploadData.UniqueEmails != 2 {
		t.Errorf("expected 2 unique emails, got %d", uploadData.UniqueEmails)
	}

	// 2. Fetch single job progress via GET /api/v1/jobs/{id}
	jobReq := httptest.NewRequest("GET", "/api/v1/jobs/"+uploadData.JobID, nil)
	jobReq.Header.Set("Authorization", "Bearer "+userToken)
	wJob := httptest.NewRecorder()
	router.ServeHTTP(wJob, jobReq)

	if wJob.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for job progress, got %d (body: %s)", wJob.Result().StatusCode, wJob.Body.String())
	}

	var jobProgResp models.APIResponse
	_ = json.NewDecoder(wJob.Body).Decode(&jobProgResp)
	if !jobProgResp.Success {
		t.Errorf("expected success true")
	}

	// 3. List jobs with pagination via GET /api/v1/jobs
	listJobsReq := httptest.NewRequest("GET", "/api/v1/jobs?page=1&limit=10", nil)
	listJobsReq.Header.Set("Authorization", "Bearer "+userToken)
	wListJobs := httptest.NewRecorder()
	router.ServeHTTP(wListJobs, listJobsReq)

	if wListJobs.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for jobs list, got %d", wListJobs.Result().StatusCode)
	}

	var paginatedJobs models.PaginatedResponse
	if err := json.NewDecoder(wListJobs.Body).Decode(&paginatedJobs); err != nil {
		t.Fatalf("failed to decode paginated jobs: %v", err)
	}
	if paginatedJobs.Pagination.Page != 1 {
		t.Errorf("expected page 1, got %d", paginatedJobs.Pagination.Page)
	}
	if paginatedJobs.Pagination.Limit != 10 {
		t.Errorf("expected limit 10, got %d", paginatedJobs.Pagination.Limit)
	}

	// 4. Non-existent job returns 404 with NOT_FOUND code
	badJobReq := httptest.NewRequest("GET", "/api/v1/jobs/non-existent-job-uuid", nil)
	badJobReq.Header.Set("Authorization", "Bearer "+userToken)
	wBadJob := httptest.NewRecorder()
	router.ServeHTTP(wBadJob, badJobReq)

	if wBadJob.Result().StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found, got %d", wBadJob.Result().StatusCode)
	}
	var notFoundErr models.ErrorResponse
	_ = json.NewDecoder(wBadJob.Body).Decode(&notFoundErr)
	if notFoundErr.Code != "NOT_FOUND" {
		t.Errorf("expected error code 'NOT_FOUND', got %s", notFoundErr.Code)
	}
}

func TestDeveloperAPI_ResultsPaginationAndNotFound(t *testing.T) {
	router, jwtSecret := setupTestRouter()
	userToken, _ := auth.GenerateTestToken("usr_dev_results", "dev_res@test.com", "user", jwtSecret, 1*time.Hour)

	// 1. List results paginated via GET /api/v1/results
	reqList := httptest.NewRequest("GET", "/api/v1/results?page=1&limit=5", nil)
	reqList.Header.Set("Authorization", "Bearer "+userToken)
	wList := httptest.NewRecorder()
	router.ServeHTTP(wList, reqList)

	if wList.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", wList.Result().StatusCode)
	}

	var paginatedResults models.PaginatedResponse
	if err := json.NewDecoder(wList.Body).Decode(&paginatedResults); err != nil {
		t.Fatalf("failed to decode paginated results: %v", err)
	}
	if paginatedResults.Pagination.Page != 1 {
		t.Errorf("expected page 1")
	}

	// 2. Non-existent result returns 404 with NOT_FOUND code
	reqBad := httptest.NewRequest("GET", "/api/v1/results/non-existent-uuid", nil)
	reqBad.Header.Set("Authorization", "Bearer "+userToken)
	wBad := httptest.NewRecorder()
	router.ServeHTTP(wBad, reqBad)

	if wBad.Result().StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found, got %d", wBad.Result().StatusCode)
	}
	var errResp models.ErrorResponse
	_ = json.NewDecoder(wBad.Body).Decode(&errResp)
	if errResp.Code != "NOT_FOUND" {
		t.Errorf("expected error code 'NOT_FOUND', got %s", errResp.Code)
	}
}

func TestDeveloperAPI_OpenAPIAndDocsEndpoints(t *testing.T) {
	router, _ := setupTestRouter()

	// 1. GET /openapi.json
	reqJSON := httptest.NewRequest("GET", "/openapi.json", nil)
	wJSON := httptest.NewRecorder()
	router.ServeHTTP(wJSON, reqJSON)

	if wJSON.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for /openapi.json, got %d", wJSON.Result().StatusCode)
	}
	if !strings.Contains(wJSON.Header().Get("Content-Type"), "application/json") {
		t.Errorf("expected application/json Content-Type, got %s", wJSON.Header().Get("Content-Type"))
	}

	var rawMap map[string]interface{}
	if err := json.Unmarshal(wJSON.Body.Bytes(), &rawMap); err != nil {
		t.Fatalf("failed to parse openapi json: %v", err)
	}
	if rawMap["openapi"] != "3.1.0" {
		t.Errorf("expected openapi 3.1.0, got %v", rawMap["openapi"])
	}

	// 2. GET /docs
	reqDocs := httptest.NewRequest("GET", "/docs", nil)
	wDocs := httptest.NewRecorder()
	router.ServeHTTP(wDocs, reqDocs)

	if wDocs.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for /docs, got %d", wDocs.Result().StatusCode)
	}
	if !strings.Contains(wDocs.Header().Get("Content-Type"), "text/html") {
		t.Errorf("expected text/html Content-Type, got %s", wDocs.Header().Get("Content-Type"))
	}
	if !bytes.Contains(wDocs.Body.Bytes(), []byte("SwaggerUIBundle")) {
		t.Errorf("expected /docs HTML to contain SwaggerUIBundle")
	}
}
