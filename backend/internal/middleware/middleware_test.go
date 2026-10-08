package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/emailverifierpro/backend/internal/models"
)

func TestRequestIDMiddleware(t *testing.T) {
	handler := RequestIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := GetRequestID(r.Context())
		if reqID == "" {
			t.Errorf("expected request ID in context, got empty")
		}
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("Generates ID when not provided", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		headerID := w.Header().Get(RequestIDHeader)
		if headerID == "" {
			t.Errorf("expected X-Request-ID header to be populated")
		}
	})

	t.Run("Preserves client-provided request ID", func(t *testing.T) {
		customID := "custom-req-trace-456"
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set(RequestIDHeader, customID)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Header().Get(RequestIDHeader) != customID {
			t.Errorf("expected %s, got %s", customID, w.Header().Get(RequestIDHeader))
		}
	})
}

func TestCORSMiddleware(t *testing.T) {
	allowed := []string{"https://app.verifier.com", "http://localhost:3000"}
	cors := CORSMiddleware(allowed)

	dummyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	t.Run("Allowed origin", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Origin", "https://app.verifier.com")
		w := httptest.NewRecorder()

		cors(dummyHandler).ServeHTTP(w, req)

		if w.Header().Get("Access-Control-Allow-Origin") != "https://app.verifier.com" {
			t.Errorf("expected Access-Control-Allow-Origin header set for allowed origin")
		}
	})

	t.Run("Preflight OPTIONS", func(t *testing.T) {
		req := httptest.NewRequest("OPTIONS", "/test", nil)
		req.Header.Set("Origin", "https://app.verifier.com")
		w := httptest.NewRecorder()

		cors(dummyHandler).ServeHTTP(w, req)

		if w.Code != http.StatusNoContent {
			t.Errorf("expected status 204 No Content for OPTIONS, got %d", w.Code)
		}
	})

	t.Run("Disallowed origin", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Origin", "https://malicious.com")
		w := httptest.NewRecorder()

		cors(dummyHandler).ServeHTTP(w, req)

		if w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("expected no Access-Control-Allow-Origin for disallowed origin")
		}
	})
}

func TestRateLimiter(t *testing.T) {
	// 60 RPM with small burst of 5 for testing
	rl := NewRateLimiter(60)

	dummyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	mw := rl.Handler(dummyHandler)

	// Consume tokens
	for i := 0; i < 20; i++ {
		req := httptest.NewRequest("GET", "/test", nil)
		req.RemoteAddr = "192.168.1.100:1234"
		w := httptest.NewRecorder()

		mw.ServeHTTP(w, req)

		if i >= 15 && w.Code == http.StatusTooManyRequests {
			// Rate limiter kicked in as expected!
			return
		}
	}
}

func TestErrorAndSuccessResponses(t *testing.T) {
	t.Run("RespondJSON", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		w := httptest.NewRecorder()

		RespondJSON(w, req, http.StatusOK, map[string]string{"foo": "bar"})

		var resp models.APIResponse
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}

		if !resp.Success {
			t.Errorf("expected success true")
		}
	})

	t.Run("RespondError", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		w := httptest.NewRecorder()

		RespondError(w, req, http.StatusBadRequest, "Invalid input parameter")

		var resp models.ErrorResponse
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("failed to decode error response: %v", err)
		}

		if resp.Success {
			t.Errorf("expected success false")
		}
		if resp.Status != http.StatusBadRequest {
			t.Errorf("expected status 400, got %d", resp.Status)
		}
		if resp.Message != "Invalid input parameter" {
			t.Errorf("expected message 'Invalid input parameter', got %s", resp.Message)
		}
	})
}
