package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"

	"github.com/emailverifierpro/backend/pkg/monitoring"
)

const (
	RequestIDHeader     = "X-Request-ID"
	CorrelationIDHeader = "X-Correlation-ID"
	RequestIDKey        = contextKey("request_id")
	CorrelationIDKey    = contextKey("correlation_id")
)

// RequestIDMiddleware injects unique request and correlation IDs into the context and response headers
func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := r.Header.Get(RequestIDHeader)
		if reqID == "" {
			reqID = generateTraceID("req_")
		}

		corrID := r.Header.Get(CorrelationIDHeader)
		if corrID == "" {
			corrID = r.Header.Get(RequestIDHeader)
			if corrID == "" {
				corrID = generateTraceID("corr_")
			}
		}

		ctx := context.WithValue(r.Context(), RequestIDKey, reqID)
		ctx = context.WithValue(ctx, CorrelationIDKey, corrID)
		ctx = monitoring.WithCorrelationContext(ctx, reqID, corrID)

		w.Header().Set(RequestIDHeader, reqID)
		w.Header().Set(CorrelationIDHeader, corrID)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// GetRequestID extracts the request ID from context
func GetRequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if id, ok := ctx.Value(RequestIDKey).(string); ok && id != "" {
		return id
	}
	return monitoring.GetRequestID(ctx)
}

// GetCorrelationID extracts the correlation ID from context
func GetCorrelationID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if id, ok := ctx.Value(CorrelationIDKey).(string); ok && id != "" {
		return id
	}
	return monitoring.GetCorrelationID(ctx)
}

func generateTraceID(prefix string) string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}
