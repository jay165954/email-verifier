package middleware

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/emailverifierpro/backend/pkg/monitoring"
)

type responseWriterInterceptor struct {
	http.ResponseWriter
	statusCode int
	bytes      int
}

func (w *responseWriterInterceptor) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *responseWriterInterceptor) Write(b []byte) (int, error) {
	if w.statusCode == 0 {
		w.statusCode = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += n
	return n, err
}

// LoggerMiddleware emits structured JSON logs and records telemetry for each HTTP request
func LoggerMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))
	}

	metrics := monitoring.Default()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			interceptor := &responseWriterInterceptor{ResponseWriter: w}

			next.ServeHTTP(interceptor, r)

			duration := time.Since(start)
			durationMs := float64(duration.Microseconds()) / 1000.0
			reqID := GetRequestID(r.Context())
			corrID := GetCorrelationID(r.Context())

			// Record in metrics registry
			metrics.RecordAPIRequest(r.Method, r.URL.Path, interceptor.statusCode, durationMs)

			// Extract user identity if authenticated
			userID := ""
			if user, ok := GetUserFromContext(r.Context()); ok && user != nil {
				userID = user.ID
			}

			logAttrs := []any{
				slog.String("request_id", reqID),
				slog.String("correlation_id", corrID),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", interceptor.statusCode),
				slog.Float64("duration_ms", durationMs),
				slog.Int("bytes", interceptor.bytes),
				slog.String("remote_addr", r.RemoteAddr),
				slog.String("user_agent", r.UserAgent()),
			}
			if userID != "" {
				logAttrs = append(logAttrs, slog.String("user_id", userID))
			}

			if interceptor.statusCode >= 500 {
				logger.Error("http_request_error", logAttrs...)
			} else if interceptor.statusCode >= 400 {
				logger.Warn("http_request_client_error", logAttrs...)
			} else {
				logger.Info("http_request", logAttrs...)
			}
		})
	}
}
