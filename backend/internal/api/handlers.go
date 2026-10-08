package api

import (
	"context"
	"net/http"
	"time"

	"github.com/emailverifierpro/backend/internal/config"
	"github.com/emailverifierpro/backend/internal/database"
	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/internal/services"
	"github.com/emailverifierpro/backend/pkg/monitoring"
	"github.com/emailverifierpro/backend/pkg/queue"
)

// HealthHandler returns system health status and component availability
func HealthHandler(cfg *config.Config, db database.Database, redisClient ...queue.RedisClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		dbStatus := "healthy"
		if db != nil {
			if !db.IsConnected() {
				dbStatus = "unreachable"
			}
		}

		redisStatus := "healthy"
		if len(redisClient) > 0 && redisClient[0] != nil {
			rc := redisClient[0]
			if !rc.IsConnected() || rc.Ping(r.Context()) != nil {
				redisStatus = "unreachable"
			}
		}

		env := "production"
		if cfg != nil {
			env = cfg.Environment
		}

		health := models.HealthStatus{
			Status:      "healthy",
			Service:     "email-verifier-api",
			Version:     "1.0.0",
			Environment: env,
			Timestamp:   time.Now().UTC(),
			Components: map[string]string{
				"database": dbStatus,
				"redis":    redisStatus,
				"auth":     "healthy",
			},
		}

		if dbStatus != "healthy" || redisStatus == "unreachable" {
			health.Status = "degraded"
		}

		middleware.RespondJSON(w, r, http.StatusOK, health)
	}
}

// LivenessHandler responds immediately to Kubernetes / AWS ALB liveness probes
func LivenessHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	}
}

// ReadinessHandler validates that critical storage and queue dependencies are reachable
func ReadinessHandler(db database.Database, redisClient queue.RedisClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if db != nil && !db.IsConnected() {
			http.Error(w, "database unreachable", http.StatusServiceUnavailable)
			return
		}
		if redisClient != nil {
			if !redisClient.IsConnected() || redisClient.Ping(r.Context()) != nil {
				http.Error(w, "redis unreachable", http.StatusServiceUnavailable)
				return
			}
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready\n"))
	}
}

// DetailedHealthHandler returns a comprehensive component diagnostic report
func DetailedHealthHandler(cfg *config.Config, db database.Database, redisClient queue.RedisClient, jobQueue queue.JobQueue) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		env := "production"
		if cfg != nil {
			env = cfg.Environment
		}

		var workerProber monitoring.WorkerProber
		if jobQueue != nil {
			workerProber = &queueWorkerProber{jq: jobQueue}
		}

		hc := monitoring.NewHealthChecker(
			"email-verifier-api",
			"1.0.0",
			env,
			db,
			redisClient,
			workerProber,
			monitoring.Default(),
		)

		report := hc.CheckDetailed(r.Context())
		status := http.StatusOK
		if report.Status == "unhealthy" {
			status = http.StatusServiceUnavailable
		}

		middleware.RespondJSON(w, r, status, report)
	}
}

type queueWorkerProber struct {
	jq queue.JobQueue
}

func (q *queueWorkerProber) GetActiveWorkers(ctx context.Context) (int, []string, error) {
	if q.jq == nil {
		return 0, nil, nil
	}
	workers, err := q.jq.GetActiveWorkers(ctx)
	if err != nil {
		return 0, nil, err
	}
	ids := make([]string, len(workers))
	for i, w := range workers {
		ids[i] = w.WorkerID
	}
	return len(workers), ids, nil
}

// PrometheusMetricsHandler exposes metrics in Prometheus text exposition format
func PrometheusMetricsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		metricsText := monitoring.Default().PrometheusFormat()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(metricsText))
	}
}

// JSONMetricsHandler exposes metrics snapshot as JSON
func JSONMetricsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		snap := monitoring.Default().Snapshot()
		middleware.RespondJSON(w, r, http.StatusOK, snap)
	}
}

// MeHandler returns the authenticated user's profile and credits
func MeHandler(userService services.UserService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondError(w, r, http.StatusUnauthorized, "Authentication required")
			return
		}

		profile, err := userService.GetUserProfile(r.Context(), authUser.ID, authUser.Email, authUser.Role)
		if err != nil {
			middleware.RespondError(w, r, http.StatusInternalServerError, "Failed to retrieve user profile")
			return
		}

		middleware.RespondJSON(w, r, http.StatusOK, profile)
	}
}

// NotFoundHandler returns a standardized 404 JSON error
func NotFoundHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		middleware.RespondError(w, r, http.StatusNotFound, "Resource not found: "+r.URL.Path)
	}
}
