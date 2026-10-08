package monitoring

import (
	"context"
	"fmt"
	"time"
)

// ComponentStatus represents individual subsystem diagnostics
type ComponentStatus struct {
	Status      string                 `json:"status"` // "healthy", "degraded", "unhealthy"
	LatencyMs   float64                `json:"latency_ms,omitempty"`
	Message     string                 `json:"message,omitempty"`
	Details     map[string]interface{} `json:"details,omitempty"`
	LastChecked string                 `json:"last_checked"`
}

// DetailedHealthReport represents a complete system diagnostic report
type DetailedHealthReport struct {
	Status      string                     `json:"status"` // "healthy", "degraded", "unhealthy"
	Service     string                     `json:"service"`
	Version     string                     `json:"version"`
	Environment string                     `json:"environment"`
	Timestamp   string                     `json:"timestamp"`
	UptimeSec   float64                    `json:"uptime_seconds"`
	Components  map[string]ComponentStatus `json:"components"`
	System      SystemMetrics              `json:"system"`
}

// DatabaseProber defines DB health ping capability
type DatabaseProber interface {
	Ping(ctx context.Context) error
	IsConnected() bool
}

// RedisProber defines Redis health ping and connection capability
type RedisProber interface {
	Ping(ctx context.Context) error
	IsConnected() bool
}

// WorkerProber defines worker heartbeat query capability
type WorkerProber interface {
	GetActiveWorkers(ctx context.Context) (int, []string, error)
}

// HealthChecker orchestrates component health evaluation
type HealthChecker struct {
	serviceName string
	version     string
	environment string
	startTime   time.Time
	db          DatabaseProber
	redis       RedisProber
	workers     WorkerProber
	registry    *Registry
}

// NewHealthChecker initializes a health check coordinator
func NewHealthChecker(
	serviceName string,
	version string,
	environment string,
	db DatabaseProber,
	redis RedisProber,
	workers WorkerProber,
	reg *Registry,
) *HealthChecker {
	if reg == nil {
		reg = Default()
	}
	return &HealthChecker{
		serviceName: serviceName,
		version:     version,
		environment: environment,
		startTime:   time.Now().UTC(),
		db:          db,
		redis:       redis,
		workers:     workers,
		registry:    reg,
	}
}

// CheckLiveness performs a rapid non-blocking liveness probe
func (hc *HealthChecker) CheckLiveness() (bool, string) {
	// Liveness succeeds if HTTP server is responsive and process is not deadlocked
	return true, "healthy"
}

// CheckReadiness validates that all critical dependencies (DB & Redis) are operational
func (hc *HealthChecker) CheckReadiness(ctx context.Context) (bool, map[string]string) {
	results := make(map[string]string)
	ready := true

	// Check Database
	if hc.db != nil {
		probeCtx, cancel := context.WithTimeout(ctx, 1*time.Second)
		defer cancel()
		if !hc.db.IsConnected() || hc.db.Ping(probeCtx) != nil {
			results["database"] = "unhealthy"
			ready = false
		} else {
			results["database"] = "healthy"
		}
	} else {
		results["database"] = "disabled"
	}

	// Check Redis
	if hc.redis != nil {
		probeCtx, cancel := context.WithTimeout(ctx, 1*time.Second)
		defer cancel()
		if !hc.redis.IsConnected() || hc.redis.Ping(probeCtx) != nil {
			results["redis"] = "unhealthy"
			ready = false
		} else {
			results["redis"] = "healthy"
		}
	} else {
		results["redis"] = "disabled"
	}

	return ready, results
}

// CheckDetailed generates a complete diagnostic breakdown
func (hc *HealthChecker) CheckDetailed(ctx context.Context) DetailedHealthReport {
	now := time.Now().UTC()
	components := make(map[string]ComponentStatus)
	overallStatus := "healthy"

	// 1. Database Diagnostic
	if hc.db != nil {
		dbStart := time.Now()
		probeCtx, cancel := context.WithTimeout(ctx, 1*time.Second)
		err := hc.db.Ping(probeCtx)
		cancel()
		dbLatency := float64(time.Since(dbStart).Microseconds()) / 1000.0

		if err != nil || !hc.db.IsConnected() {
			overallStatus = "degraded"
			msg := "Database connection failed"
			if err != nil {
				msg = err.Error()
			}
			components["database"] = ComponentStatus{
				Status:      "unhealthy",
				LatencyMs:   dbLatency,
				Message:     msg,
				LastChecked: now.Format(time.RFC3339),
			}
		} else {
			components["database"] = ComponentStatus{
				Status:      "healthy",
				LatencyMs:   dbLatency,
				Message:     "Connected to PostgreSQL database",
				LastChecked: now.Format(time.RFC3339),
			}
		}
	} else {
		components["database"] = ComponentStatus{
			Status:      "healthy",
			Message:     "Mock/Embedded database mode",
			LastChecked: now.Format(time.RFC3339),
		}
	}

	// 2. Redis Diagnostic
	if hc.redis != nil {
		redisStart := time.Now()
		probeCtx, cancel := context.WithTimeout(ctx, 1*time.Second)
		err := hc.redis.Ping(probeCtx)
		cancel()
		redisLatency := float64(time.Since(redisStart).Microseconds()) / 1000.0

		if err != nil || !hc.redis.IsConnected() {
			overallStatus = "degraded"
			msg := "Redis connection failed"
			if err != nil {
				msg = err.Error()
			}
			components["redis"] = ComponentStatus{
				Status:      "unhealthy",
				LatencyMs:   redisLatency,
				Message:     msg,
				LastChecked: now.Format(time.RFC3339),
			}
		} else {
			snap := hc.registry.Snapshot()
			components["redis"] = ComponentStatus{
				Status:    "healthy",
				LatencyMs: redisLatency,
				Message:   "Connected to Redis queue cluster",
				Details: map[string]interface{}{
					"queue_depths": snap.QueueDepths,
				},
				LastChecked: now.Format(time.RFC3339),
			}
		}
	} else {
		components["redis"] = ComponentStatus{
			Status:      "healthy",
			Message:     "In-memory queue mode",
			LastChecked: now.Format(time.RFC3339),
		}
	}

	// 3. Worker Fleet Diagnostic
	if hc.workers != nil {
		count, workerIDs, err := hc.workers.GetActiveWorkers(ctx)
		if err != nil {
			components["workers"] = ComponentStatus{
				Status:      "degraded",
				Message:     fmt.Sprintf("Failed to query worker status: %v", err),
				LastChecked: now.Format(time.RFC3339),
			}
		} else if count == 0 {
			components["workers"] = ComponentStatus{
				Status:      "degraded",
				Message:     "No active worker daemon heartbeats detected",
				Details: map[string]interface{}{
					"active_count": 0,
					"worker_ids":   []string{},
				},
				LastChecked: now.Format(time.RFC3339),
			}
		} else {
			components["workers"] = ComponentStatus{
				Status:  "healthy",
				Message: fmt.Sprintf("%d active worker daemons processing jobs", count),
				Details: map[string]interface{}{
					"active_count": count,
					"worker_ids":   workerIDs,
				},
				LastChecked: now.Format(time.RFC3339),
			}
		}
	} else {
		components["workers"] = ComponentStatus{
			Status:      "healthy",
			Message:     "Synchronous/In-process verification mode",
			LastChecked: now.Format(time.RFC3339),
		}
	}

	// 4. System Resources Diagnostic
	sys := CollectSystemMetrics()
	sysStatus := "healthy"
	sysMsg := "Resources within normal operating thresholds"

	if sys.CPUUsagePercent > 90.0 || sys.DiskUsagePercent > 90.0 {
		sysStatus = "unhealthy"
		overallStatus = "degraded"
		sysMsg = "Critical resource utilization warning (CPU or Disk > 90%)"
	} else if sys.CPUUsagePercent > 80.0 || sys.DiskUsagePercent > 80.0 {
		sysStatus = "degraded"
		sysMsg = "High resource utilization warning (CPU or Disk > 80%)"
	}

	components["system_resources"] = ComponentStatus{
		Status:      sysStatus,
		Message:     sysMsg,
		LastChecked: now.Format(time.RFC3339),
		Details: map[string]interface{}{
			"cpu_percent":       sys.CPUUsagePercent,
			"disk_used_percent": sys.DiskUsagePercent,
			"memory_alloc_mb":   float64(sys.MemoryAllocBytes) / (1024 * 1024),
			"goroutines":        sys.GoroutinesCount,
		},
	}

	return DetailedHealthReport{
		Status:      overallStatus,
		Service:     hc.serviceName,
		Version:     hc.version,
		Environment: hc.environment,
		Timestamp:   now.Format(time.RFC3339),
		UptimeSec:   time.Since(hc.startTime).Seconds(),
		Components:  components,
		System:      sys,
	}
}
