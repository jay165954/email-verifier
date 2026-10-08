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

func TestApiKeys_Create_List_Flow(t *testing.T) {
	router, jwtSecret := setupTestRouter()
	token, _ := auth.GenerateTestToken("usr_key_flow", "dev@example.com", "user", jwtSecret, 1*time.Hour)

	// 1. Create a new key
	createPayload, _ := json.Marshal(map[string]interface{}{
		"name":            "CI Pipeline Key",
		"scopes":          []string{"verify:single", "verify:bulk"},
		"expires_in_days": 90,
	})
	reqCreate := httptest.NewRequest("POST", "/api/v1/keys", bytes.NewReader(createPayload))
	reqCreate.Header.Set("Authorization", "Bearer "+token)
	reqCreate.Header.Set("Content-Type", "application/json")
	wCreate := httptest.NewRecorder()
	router.ServeHTTP(wCreate, reqCreate)

	if wCreate.Result().StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", wCreate.Result().StatusCode)
	}

	var createResp models.APIResponse
	_ = json.NewDecoder(wCreate.Body).Decode(&createResp)
	dataBytes, _ := json.Marshal(createResp.Data)
	var keyResp apikeys.CreateKeyResponse
	_ = json.Unmarshal(dataBytes, &keyResp)

	if !strings.HasPrefix(keyResp.RawKey, "vfy_live_") {
		t.Fatalf("expected raw key to start with 'vfy_live_', got: %s", keyResp.RawKey)
	}
	if keyResp.Key.Name != "CI Pipeline Key" {
		t.Errorf("expected name 'CI Pipeline Key', got %s", keyResp.Key.Name)
	}

	// 2. List keys
	reqList := httptest.NewRequest("GET", "/api/v1/keys", nil)
	reqList.Header.Set("Authorization", "Bearer "+token)
	wList := httptest.NewRecorder()
	router.ServeHTTP(wList, reqList)

	if wList.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", wList.Result().StatusCode)
	}

	var listResp models.APIResponse
	_ = json.NewDecoder(wList.Body).Decode(&listResp)
	listMap, ok := listResp.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map in listResp.Data")
	}

	keysList, ok := listMap["keys"].([]interface{})
	if !ok || len(keysList) != 1 {
		t.Fatalf("expected 1 key in list, got %v", keysList)
	}

	// Verify raw key is NOT present anywhere in list payload
	listBytes, _ := json.Marshal(listResp)
	if strings.Contains(string(listBytes), keyResp.RawKey) {
		t.Fatalf("CRITICAL SECURITY ERROR: Raw API key was exposed in list metadata!")
	}
}

func TestApiKeys_AuthenticateWithXApiKeyHeader(t *testing.T) {
	router, jwtSecret := setupTestRouter()
	token, _ := auth.GenerateTestToken("usr_auth_key", "authtest@example.com", "user", jwtSecret, 1*time.Hour)

	// Create an API key
	createPayload, _ := json.Marshal(map[string]interface{}{"name": "Integration Key"})
	reqCreate := httptest.NewRequest("POST", "/api/v1/keys", bytes.NewReader(createPayload))
	reqCreate.Header.Set("Authorization", "Bearer "+token)
	wCreate := httptest.NewRecorder()
	router.ServeHTTP(wCreate, reqCreate)

	var createResp models.APIResponse
	_ = json.NewDecoder(wCreate.Body).Decode(&createResp)
	dataBytes, _ := json.Marshal(createResp.Data)
	var keyResp apikeys.CreateKeyResponse
	_ = json.Unmarshal(dataBytes, &keyResp)

	rawKey := keyResp.RawKey

	// 1. Call protected endpoint /api/v1/credits using X-API-Key header
	reqCredits := httptest.NewRequest("GET", "/api/v1/credits", nil)
	reqCredits.Header.Set("X-API-Key", rawKey)
	wCredits := httptest.NewRecorder()
	router.ServeHTTP(wCredits, reqCredits)

	if wCredits.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK authenticating via X-API-Key, got %d", wCredits.Result().StatusCode)
	}

	// 2. Call protected endpoint using Authorization: Bearer vfy_live_...
	reqBearer := httptest.NewRequest("GET", "/api/v1/credits", nil)
	reqBearer.Header.Set("Authorization", "Bearer "+rawKey)
	wBearer := httptest.NewRecorder()
	router.ServeHTTP(wBearer, reqBearer)

	if wBearer.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK authenticating via Bearer vfy_..., got %d", wBearer.Result().StatusCode)
	}
}

func TestApiKeys_Revoke_Flow(t *testing.T) {
	router, jwtSecret := setupTestRouter()
	token, _ := auth.GenerateTestToken("usr_revoke_flow", "revoke@example.com", "user", jwtSecret, 1*time.Hour)

	createPayload, _ := json.Marshal(map[string]interface{}{"name": "Key To Revoke"})
	reqCreate := httptest.NewRequest("POST", "/api/v1/keys", bytes.NewReader(createPayload))
	reqCreate.Header.Set("Authorization", "Bearer "+token)
	wCreate := httptest.NewRecorder()
	router.ServeHTTP(wCreate, reqCreate)

	var createResp models.APIResponse
	_ = json.NewDecoder(wCreate.Body).Decode(&createResp)
	dataBytes, _ := json.Marshal(createResp.Data)
	var keyResp apikeys.CreateKeyResponse
	_ = json.Unmarshal(dataBytes, &keyResp)

	keyID := keyResp.Key.ID
	rawKey := keyResp.RawKey

	// Revoke the key: POST /api/v1/keys/{id}/revoke
	reqRevoke := httptest.NewRequest("POST", "/api/v1/keys/"+keyID+"/revoke", nil)
	reqRevoke.Header.Set("Authorization", "Bearer "+token)
	wRevoke := httptest.NewRecorder()
	router.ServeHTTP(wRevoke, reqRevoke)

	if wRevoke.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for revoke, got %d", wRevoke.Result().StatusCode)
	}

	// Now try using the revoked key -> must be 401 Unauthorized
	reqAttempt := httptest.NewRequest("GET", "/api/v1/credits", nil)
	reqAttempt.Header.Set("X-API-Key", rawKey)
	wAttempt := httptest.NewRecorder()
	router.ServeHTTP(wAttempt, reqAttempt)

	if wAttempt.Result().StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for revoked key, got %d", wAttempt.Result().StatusCode)
	}
}

func TestApiKeys_Rotate_Flow(t *testing.T) {
	router, jwtSecret := setupTestRouter()
	token, _ := auth.GenerateTestToken("usr_rotate_flow", "rotate@example.com", "user", jwtSecret, 1*time.Hour)

	createPayload, _ := json.Marshal(map[string]interface{}{"name": "Key To Rotate"})
	reqCreate := httptest.NewRequest("POST", "/api/v1/keys", bytes.NewReader(createPayload))
	reqCreate.Header.Set("Authorization", "Bearer "+token)
	wCreate := httptest.NewRecorder()
	router.ServeHTTP(wCreate, reqCreate)

	var createResp models.APIResponse
	_ = json.NewDecoder(wCreate.Body).Decode(&createResp)
	dataBytes, _ := json.Marshal(createResp.Data)
	var keyResp apikeys.CreateKeyResponse
	_ = json.Unmarshal(dataBytes, &keyResp)

	oldKeyID := keyResp.Key.ID
	oldRawKey := keyResp.RawKey

	// Rotate key: POST /api/v1/keys/{id}/rotate
	reqRotate := httptest.NewRequest("POST", "/api/v1/keys/"+oldKeyID+"/rotate", nil)
	reqRotate.Header.Set("Authorization", "Bearer "+token)
	wRotate := httptest.NewRecorder()
	router.ServeHTTP(wRotate, reqRotate)

	if wRotate.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for rotate, got %d", wRotate.Result().StatusCode)
	}

	var rotateResp models.APIResponse
	_ = json.NewDecoder(wRotate.Body).Decode(&rotateResp)
	rotateDataBytes, _ := json.Marshal(rotateResp.Data)
	var rotResp apikeys.RotateKeyResponse
	_ = json.Unmarshal(rotateDataBytes, &rotResp)

	newRawKey := rotResp.RawKey

	// 1. Old raw key MUST be rejected
	reqOld := httptest.NewRequest("GET", "/api/v1/credits", nil)
	reqOld.Header.Set("X-API-Key", oldRawKey)
	wOld := httptest.NewRecorder()
	router.ServeHTTP(wOld, reqOld)

	if wOld.Result().StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for old key after rotation, got %d", wOld.Result().StatusCode)
	}

	// 2. New raw key MUST be accepted
	reqNew := httptest.NewRequest("GET", "/api/v1/credits", nil)
	reqNew.Header.Set("X-API-Key", newRawKey)
	wNew := httptest.NewRecorder()
	router.ServeHTTP(wNew, reqNew)

	if wNew.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for new rotated key, got %d", wNew.Result().StatusCode)
	}
}
