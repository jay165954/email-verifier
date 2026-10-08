package monitoring

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type mockDB struct {
	connected bool
	pingErr   error
}

func (m *mockDB) Ping(ctx context.Context) error {
	return m.pingErr
}

func (m *mockDB) IsConnected() bool {
	return m.connected
}

type mockRedis struct {
	connected bool
	pingErr   error
}

func (m *mockRedis) Ping(ctx context.Context) error {
	return m.pingErr
}

func (m *mockRedis) IsConnected() bool {
	return m.connected
}

type mockWorkers struct {
	count int
	ids   []string
	err   error
}

func (m *mockWorkers) GetActiveWorkers(ctx context.Context) (int, []string, error) {
	return m.count, m.ids, m.err
}

func TestRegistryMetrics(t *testing.T) {
	reg := NewRegistry()

	// 1. API Requests & Latency
	reg.RecordAPIRequest("GET", "/api/v1/verify", 200, 45.2)
	reg.RecordAPIRequest("POST", "/api/v1/verify", 500, 120.5)
	reg.RecordAPIRequest("GET", "/api/v1/me", 401, 10.0)

	// 2. Verification Latencies
	reg.RecordVerification(150.0, nil)
	reg.RecordVerification(2500.0, errors.New("timeout"))

	// 3. Failure Taxonomies
	reg.RecordSMTPFailure("greylisted")
	reg.RecordSMTPFailure("greylisted")
	reg.RecordSMTPFailure("mailbox_unavailable_550")

	reg.RecordDNSFailure("nxdomain")
	reg.RecordDNSFailure("timeout")

	reg.RecordDatabaseError("connection_pool_timeout")

	// 4. Worker Jobs
	reg.RecordWorkerJob("success")
	reg.RecordWorkerJob("success")
	reg.RecordWorkerJob("failed")
	reg.SetWorkerActiveJobs(4)

	// 5. Redis Queue Depths
	reg.SetQueueDepth("pending", 42)
	reg.SetQueueDepth("dead_letter", 3)

	snap := reg.Snapshot()

	if snap.API.RequestsTotal != 3 {
		t.Fatalf("expected 3 API requests, got %d", snap.API.RequestsTotal)
	}
	if snap.API.ErrorsTotal != 2 {
		t.Fatalf("expected 2 API errors, got %d", snap.API.ErrorsTotal)
	}
	if snap.Failures.SMTPTotal != 3 {
		t.Fatalf("expected 3 SMTP failures, got %d", snap.Failures.SMTPTotal)
	}
	if snap.Failures.DNSTotal != 2 {
		t.Fatalf("expected 2 DNS failures, got %d", snap.Failures.DNSTotal)
	}
	if snap.Worker.JobsSuccess != 2 {
		t.Fatalf("expected 2 worker successes, got %d", snap.Worker.JobsSuccess)
	}
	if snap.QueueDepths["pending"] != 42 {
		t.Fatalf("expected pending depth 42, got %d", snap.QueueDepths["pending"])
	}

	// Test Prometheus Exposition Output
	prom := reg.PrometheusFormat()
	if !strings.Contains(prom, "api_requests_total 3") {
		t.Errorf("Prometheus output missing api_requests_total")
	}
	if !strings.Contains(prom, "smtp_failures_total 3") {
		t.Errorf("Prometheus output missing smtp_failures_total")
	}
	if !strings.Contains(prom, "redis_queue_depth{queue=\"pending\"} 42") {
		t.Errorf("Prometheus output missing redis_queue_depth")
	}
}

func TestHealthChecker(t *testing.T) {
	reg := NewRegistry()
	db := &mockDB{connected: true}
	redis := &mockRedis{connected: true}
	workers := &mockWorkers{count: 3, ids: []string{"worker-1", "worker-2", "worker-3"}}

	hc := NewHealthChecker("test-service", "1.0.0", "test", db, redis, workers, reg)

	// Liveness
	live, msg := hc.CheckLiveness()
	if !live || msg != "healthy" {
		t.Errorf("expected healthy liveness probe")
	}

	// Readiness
	ready, components := hc.CheckReadiness(context.Background())
	if !ready || components["database"] != "healthy" || components["redis"] != "healthy" {
		t.Errorf("expected healthy readiness check, got %v", components)
	}

	// Detailed Diagnostic
	detailed := hc.CheckDetailed(context.Background())
	if detailed.Status != "healthy" {
		t.Errorf("expected overall status healthy, got %s", detailed.Status)
	}
	if detailed.Components["workers"].Status != "healthy" {
		t.Errorf("expected worker status healthy, got %s", detailed.Components["workers"].Status)
	}
	if detailed.Components["database"].Status != "healthy" {
		t.Errorf("expected database status healthy, got %s", detailed.Components["database"].Status)
	}

	// Test Degraded state when DB fails
	db.pingErr = errors.New("connection refused")
	detailedDegraded := hc.CheckDetailed(context.Background())
	if detailedDegraded.Status != "degraded" {
		t.Errorf("expected degraded status when DB down, got %s", detailedDegraded.Status)
	}
}

func TestCorrelationIDContext(t *testing.T) {
	ctx := context.Background()
	ctx = WithCorrelationContext(ctx, "req-123", "corr-456")

	if GetRequestID(ctx) != "req-123" {
		t.Errorf("expected req-123, got %s", GetRequestID(ctx))
	}
	if GetCorrelationID(ctx) != "corr-456" {
		t.Errorf("expected corr-456, got %s", GetCorrelationID(ctx))
	}

	logger := ContextLogger(ctx, nil)
	if logger == nil {
		t.Errorf("expected non-nil context logger")
	}
}
