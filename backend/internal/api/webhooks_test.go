package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/internal/auth"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/pkg/webhooks"
)

func TestWebhooksAPI_Create_List_Get_Update_Delete(t *testing.T) {
	router, jwtSecret := setupTestRouter()
	userToken, err := auth.GenerateTestToken("usr_whk_flow", "whk@test.com", "user", jwtSecret, 1*time.Hour)
	if err != nil {
		t.Fatalf("failed to generate jwt: %v", err)
	}

	// 1. Create Webhook: POST /api/v1/webhooks
	createPayload := `{"url": "https://api.mycrm.com/webhooks/listener", "events": ["verification.completed", "bulk.completed"]}`
	reqCreate := httptest.NewRequest("POST", "/api/v1/webhooks", strings.NewReader(createPayload))
	reqCreate.Header.Set("Authorization", "Bearer "+userToken)
	reqCreate.Header.Set("Content-Type", "application/json")
	wCreate := httptest.NewRecorder()
	router.ServeHTTP(wCreate, reqCreate)

	if wCreate.Result().StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d (body: %s)", wCreate.Result().StatusCode, wCreate.Body.String())
	}

	var createAPIResp models.APIResponse
	if err := json.NewDecoder(wCreate.Body).Decode(&createAPIResp); err != nil {
		t.Fatalf("failed to decode create response: %v", err)
	}

	createBytes, _ := json.Marshal(createAPIResp.Data)
	var createRes webhooks.CreateWebhookResponse
	if err := json.Unmarshal(createBytes, &createRes); err != nil {
		t.Fatalf("failed to unmarshal create response data: %v", err)
	}

	if createRes.Secret == "" || !strings.HasPrefix(createRes.Secret, "whsec_") {
		t.Fatalf("expected valid signing secret in create response, got: %s", createRes.Secret)
	}
	webhookID := createRes.Webhook.ID
	if webhookID == "" {
		t.Fatalf("expected non-empty webhook id")
	}

	// 2. List Webhooks: GET /api/v1/webhooks (Never expose secrets)
	reqList := httptest.NewRequest("GET", "/api/v1/webhooks", nil)
	reqList.Header.Set("Authorization", "Bearer "+userToken)
	wList := httptest.NewRecorder()
	router.ServeHTTP(wList, reqList)

	if wList.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", wList.Result().StatusCode)
	}
	if strings.Contains(wList.Body.String(), createRes.Secret) {
		t.Fatalf("SECURITY VIOLATION: webhook secret leaked in GET /api/v1/webhooks!")
	}

	// 3. Get Single Webhook: GET /api/v1/webhooks/{id}
	reqGet := httptest.NewRequest("GET", "/api/v1/webhooks/"+webhookID, nil)
	reqGet.Header.Set("Authorization", "Bearer "+userToken)
	wGet := httptest.NewRecorder()
	router.ServeHTTP(wGet, reqGet)

	if wGet.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", wGet.Result().StatusCode)
	}
	if strings.Contains(wGet.Body.String(), createRes.Secret) {
		t.Fatalf("SECURITY VIOLATION: webhook secret leaked in GET /api/v1/webhooks/{id}!")
	}

	// 4. Update Webhook: PUT /api/v1/webhooks/{id}
	updatePayload := `{"url": "https://api.mycrm.com/webhooks/updated", "is_active": true}`
	reqUpdate := httptest.NewRequest("PUT", "/api/v1/webhooks/"+webhookID, strings.NewReader(updatePayload))
	reqUpdate.Header.Set("Authorization", "Bearer "+userToken)
	reqUpdate.Header.Set("Content-Type", "application/json")
	wUpdate := httptest.NewRecorder()
	router.ServeHTTP(wUpdate, reqUpdate)

	if wUpdate.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d (body: %s)", wUpdate.Result().StatusCode, wUpdate.Body.String())
	}

	// 5. Delete Webhook: DELETE /api/v1/webhooks/{id}
	reqDel := httptest.NewRequest("DELETE", "/api/v1/webhooks/"+webhookID, nil)
	reqDel.Header.Set("Authorization", "Bearer "+userToken)
	wDel := httptest.NewRecorder()
	router.ServeHTTP(wDel, reqDel)

	if wDel.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", wDel.Result().StatusCode)
	}
}

func TestWebhooksAPI_RotateSecret(t *testing.T) {
	router, jwtSecret := setupTestRouter()
	userToken, _ := auth.GenerateTestToken("usr_whk_rot", "rot@test.com", "user", jwtSecret, 1*time.Hour)

	// Create webhook
	reqCreate := httptest.NewRequest("POST", "/api/v1/webhooks", strings.NewReader(`{"url": "https://example.com/whk"}`))
	reqCreate.Header.Set("Authorization", "Bearer "+userToken)
	reqCreate.Header.Set("Content-Type", "application/json")
	wCreate := httptest.NewRecorder()
	router.ServeHTTP(wCreate, reqCreate)

	var apiResp models.APIResponse
	_ = json.NewDecoder(wCreate.Body).Decode(&apiResp)
	b, _ := json.Marshal(apiResp.Data)
	var cr webhooks.CreateWebhookResponse
	_ = json.Unmarshal(b, &cr)
	oldSecret := cr.Secret
	webhookID := cr.Webhook.ID

	// Rotate secret: POST /api/v1/webhooks/{id}/rotate
	reqRot := httptest.NewRequest("POST", "/api/v1/webhooks/"+webhookID+"/rotate", nil)
	reqRot.Header.Set("Authorization", "Bearer "+userToken)
	wRot := httptest.NewRecorder()
	router.ServeHTTP(wRot, reqRot)

	if wRot.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", wRot.Result().StatusCode)
	}

	var rotAPIResp models.APIResponse
	_ = json.NewDecoder(wRot.Body).Decode(&rotAPIResp)
	rotBytes, _ := json.Marshal(rotAPIResp.Data)
	var rotRes webhooks.RotateSecretResponse
	_ = json.Unmarshal(rotBytes, &rotRes)

	if rotRes.Secret == "" || rotRes.Secret == oldSecret {
		t.Fatalf("expected new distinct secret upon rotation")
	}
}

func TestWebhooksAPI_TestPing_And_Deliveries(t *testing.T) {
	var pingReceived int32
	var receivedSig string

	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&pingReceived, 1)
		receivedSig = r.Header.Get("X-Verifier-Signature")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"received":true}`))
	}))
	defer receiver.Close()

	router, jwtSecret := setupTestRouter()
	userToken, _ := auth.GenerateTestToken("usr_whk_ping", "ping@test.com", "user", jwtSecret, 1*time.Hour)

	// Create webhook pointing to test receiver
	createBody := `{"url": "` + receiver.URL + `"}`
	reqCreate := httptest.NewRequest("POST", "/api/v1/webhooks", strings.NewReader(createBody))
	reqCreate.Header.Set("Authorization", "Bearer "+userToken)
	reqCreate.Header.Set("Content-Type", "application/json")
	wCreate := httptest.NewRecorder()
	router.ServeHTTP(wCreate, reqCreate)

	var apiResp models.APIResponse
	_ = json.NewDecoder(wCreate.Body).Decode(&apiResp)
	b, _ := json.Marshal(apiResp.Data)
	var cr webhooks.CreateWebhookResponse
	_ = json.Unmarshal(b, &cr)
	webhookID := cr.Webhook.ID

	// Test Ping: POST /api/v1/webhooks/{id}/ping
	reqPing := httptest.NewRequest("POST", "/api/v1/webhooks/"+webhookID+"/ping", nil)
	reqPing.Header.Set("Authorization", "Bearer "+userToken)
	wPing := httptest.NewRecorder()
	router.ServeHTTP(wPing, reqPing)

	if wPing.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for test ping, got %d (body: %s)", wPing.Result().StatusCode, wPing.Body.String())
	}
	if atomic.LoadInt32(&pingReceived) != 1 {
		t.Fatalf("expected receiver to receive ping request")
	}
	if receivedSig == "" || !strings.Contains(receivedSig, "v1=") {
		t.Fatalf("expected valid X-Verifier-Signature header, got: %s", receivedSig)
	}

	// List Deliveries: GET /api/v1/webhooks/{id}/deliveries
	reqDeliv := httptest.NewRequest("GET", "/api/v1/webhooks/"+webhookID+"/deliveries", nil)
	reqDeliv.Header.Set("Authorization", "Bearer "+userToken)
	wDeliv := httptest.NewRecorder()
	router.ServeHTTP(wDeliv, reqDeliv)

	if wDeliv.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for deliveries, got %d", wDeliv.Result().StatusCode)
	}

	var delivAPIResp models.APIResponse
	_ = json.NewDecoder(wDeliv.Body).Decode(&delivAPIResp)
	delivMap, _ := delivAPIResp.Data.(map[string]interface{})
	total, _ := delivMap["total"].(float64)
	if int(total) != 1 {
		t.Errorf("expected 1 delivery record in history, got %v", total)
	}

	// Fetch single delivery detail: GET /api/v1/webhooks/deliveries/{delivery_id}
	deliveriesList, _ := delivMap["deliveries"].([]interface{})
	firstDeliv, _ := deliveriesList[0].(map[string]interface{})
	deliveryID, _ := firstDeliv["id"].(string)

	reqSingleDeliv := httptest.NewRequest("GET", "/api/v1/webhooks/deliveries/"+deliveryID, nil)
	reqSingleDeliv.Header.Set("Authorization", "Bearer "+userToken)
	wSingleDeliv := httptest.NewRecorder()
	router.ServeHTTP(wSingleDeliv, reqSingleDeliv)

	if wSingleDeliv.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for single delivery, got %d", wSingleDeliv.Result().StatusCode)
	}

	// Manual Retry: POST /api/v1/webhooks/deliveries/{delivery_id}/retry
	reqRetry := httptest.NewRequest("POST", "/api/v1/webhooks/deliveries/"+deliveryID+"/retry", nil)
	reqRetry.Header.Set("Authorization", "Bearer "+userToken)
	wRetry := httptest.NewRecorder()
	router.ServeHTTP(wRetry, reqRetry)

	if wRetry.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for manual retry, got %d (body: %s)", wRetry.Result().StatusCode, wRetry.Body.String())
	}
	if atomic.LoadInt32(&pingReceived) != 2 {
		t.Fatalf("expected receiver to receive 2 requests after manual retry")
	}
}

func TestWebhooksAPI_ValidationErrors(t *testing.T) {
	router, jwtSecret := setupTestRouter()
	userToken, _ := auth.GenerateTestToken("usr_whk_err", "err@test.com", "user", jwtSecret, 1*time.Hour)

	// 1. Missing URL
	reqNoURL := httptest.NewRequest("POST", "/api/v1/webhooks", strings.NewReader(`{"url": ""}`))
	reqNoURL.Header.Set("Authorization", "Bearer "+userToken)
	reqNoURL.Header.Set("Content-Type", "application/json")
	wNoURL := httptest.NewRecorder()
	router.ServeHTTP(wNoURL, reqNoURL)

	if wNoURL.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", wNoURL.Result().StatusCode)
	}

	var errResp models.ErrorResponse
	_ = json.NewDecoder(wNoURL.Body).Decode(&errResp)
	if errResp.Code != "VALIDATION_ERROR" {
		t.Errorf("expected VALIDATION_ERROR code, got %s", errResp.Code)
	}

	// 2. Invalid URL format (missing scheme)
	reqBadURL := httptest.NewRequest("POST", "/api/v1/webhooks", strings.NewReader(`{"url": "not-a-valid-url"}`))
	reqBadURL.Header.Set("Authorization", "Bearer "+userToken)
	reqBadURL.Header.Set("Content-Type", "application/json")
	wBadURL := httptest.NewRecorder()
	router.ServeHTTP(wBadURL, reqBadURL)

	if wBadURL.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for invalid url, got %d", wBadURL.Result().StatusCode)
	}

	// 3. Invalid Event Subscription
	reqBadEvent := httptest.NewRequest("POST", "/api/v1/webhooks", strings.NewReader(`{"url": "https://example.com/whk", "events": ["nonexistent.event"]}`))
	reqBadEvent.Header.Set("Authorization", "Bearer "+userToken)
	reqBadEvent.Header.Set("Content-Type", "application/json")
	wBadEvent := httptest.NewRecorder()
	router.ServeHTTP(wBadEvent, reqBadEvent)

	if wBadEvent.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for invalid event, got %d", wBadEvent.Result().StatusCode)
	}
}
