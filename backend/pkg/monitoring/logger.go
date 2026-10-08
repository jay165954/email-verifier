package monitoring

import (
	"context"
	"log/slog"
	"os"
)

type contextKey string

const (
	RequestIDKey     = contextKey("request_id")
	CorrelationIDKey = contextKey("correlation_id")
	UserIDKey        = contextKey("user_id")
	LoggerKey        = contextKey("logger")

	HeaderRequestID     = "X-Request-ID"
	HeaderCorrelationID = "X-Correlation-ID"
)

// StructuredHandlerOptions defines logging configuration
type LoggingConfig struct {
	Level       string // "DEBUG", "INFO", "WARN", "ERROR"
	Format      string // "json", "text"
	ServiceName string
	Environment string
}

// NewStructuredLogger creates a production slog.Logger configured with standard attributes
func NewStructuredLogger(cfg LoggingConfig) *slog.Logger {
	var level slog.Level
	switch stringsToUpper(cfg.Level) {
	case "DEBUG":
		level = slog.LevelDebug
	case "WARN":
		level = slog.LevelWarn
	case "ERROR":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			// Format time as ISO 8601 UTC
			if a.Key == slog.TimeKey {
				if t, ok := a.Value.Any().(slog.Value); ok {
					return slog.String("timestamp", t.String())
				}
			}
			return a
		},
	}

	var handler slog.Handler
	if stringsToUpper(cfg.Format) == "TEXT" {
		handler = slog.NewTextHandler(os.Stdout, opts)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}

	serviceName := cfg.ServiceName
	if serviceName == "" {
		serviceName = "email-verifier-pro"
	}
	env := cfg.Environment
	if env == "" {
		env = "production"
	}

	logger := slog.New(handler).With(
		slog.String("service", serviceName),
		slog.String("environment", env),
	)

	return logger
}

func stringsToUpper(s string) string {
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		} else {
			b[i] = c
		}
	}
	return string(b)
}

// WithCorrelationContext injects request_id and correlation_id into context
func WithCorrelationContext(ctx context.Context, requestID, correlationID string) context.Context {
	ctx = context.WithValue(ctx, RequestIDKey, requestID)
	ctx = context.WithValue(ctx, CorrelationIDKey, correlationID)
	return ctx
}

// GetRequestID extracts request ID from context
func GetRequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if val, ok := ctx.Value(RequestIDKey).(string); ok {
		return val
	}
	return ""
}

// GetCorrelationID extracts correlation ID from context, falling back to RequestID
func GetCorrelationID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if val, ok := ctx.Value(CorrelationIDKey).(string); ok && val != "" {
		return val
	}
	return GetRequestID(ctx)
}

// ContextLogger returns a contextual slog.Logger with request and correlation IDs attached
func ContextLogger(ctx context.Context, baseLogger *slog.Logger) *slog.Logger {
	if baseLogger == nil {
		baseLogger = slog.Default()
	}
	if ctx == nil {
		return baseLogger
	}

	reqID := GetRequestID(ctx)
	corrID := GetCorrelationID(ctx)

	attrs := make([]any, 0, 4)
	if reqID != "" {
		attrs = append(attrs, slog.String("request_id", reqID))
	}
	if corrID != "" {
		attrs = append(attrs, slog.String("correlation_id", corrID))
	}
	if userID, ok := ctx.Value(UserIDKey).(string); ok && userID != "" {
		attrs = append(attrs, slog.String("user_id", userID))
	}

	if len(attrs) == 0 {
		return baseLogger
	}

	return baseLogger.With(attrs...)
}
