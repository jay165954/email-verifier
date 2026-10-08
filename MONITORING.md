# VerifyPro Production Monitoring & Observability Guide

This document defines the production observability, metrics tracking, structured logging, distributed tracing, health checking, alerting rules, and incident runbooks for the **VerifyPro** email verification platform.

---

## 1. Observability Architecture Overview

VerifyPro utilizes a multi-layered observability stack covering synchronous HTTP APIs, asynchronous distributed worker daemons, persistence backends, and host system resources:

```
                            ┌───────────────────────────────────┐
                            │      Prometheus / Datadog /       │
                            │        CloudWatch Agent           │
                            └─────────┬───────────────┬─────────┘
                                      │ Scrapes       │ Scrapes
                                      │ /metrics      │ /metrics
                                      ▼               ▼
                        ┌──────────────────┐    ┌──────────────────┐
                        │  Go Backend API  │    │  Worker Daemons  │
                        │ (HTTP & Storage) │    │(Async Pipeline)  │
                        └─────────┬────────┘    └─────────┬────────┘
                                  │                       │
                        ┌─────────┴────────┐    ┌─────────┴────────┐
                        │   PostgreSQL     │    │   Redis Cluster  │
                        │   (Supabase)     │    │  (Queues & HB)   │
                        └──────────────────┘    └──────────────────┘
```

---

## 2. Telemetry & Tracked Metrics

All metrics are collected in real-time by [`backend/pkg/monitoring`](file:///c:/Users/JAY/OneDrive/Pictures/Desktop/email-verifier-pro/backend/pkg/monitoring) and exposed at `/metrics` (Prometheus format) and `/api/v1/metrics` (JSON snapshot).

### Core Metrics Catalog

| Metric Name | Type | Labels / Dimensions | Description |
| :--- | :---: | :--- | :--- |
| `api_requests_total` | Counter | `method`, `path`, `status` | Total HTTP requests processed |
| `api_errors_total` | Counter | `code`, `type` | Total 4xx and 5xx API errors |
| `api_http_status_codes_total` | Counter | `code` | Response distribution by HTTP status code |
| `verification_duration_ms_avg` | Gauge | `type="single|bulk"` | Average verification duration in milliseconds |
| `verification_duration_ms_p95` | Gauge | `percentile="95"` | 95th percentile verification latency (ms) |
| `verification_duration_ms_p99` | Gauge | `percentile="99"` | 99th percentile verification latency (ms) |
| `verifications_total` | Counter | `status` | Total email verification requests processed |
| `worker_jobs_total` | Counter | `status="success|failed|retried|dead_letter"` | Async jobs processed by background workers |
| `worker_jobs_active` | Gauge | `worker_id` | Current in-flight verification jobs across fleet |
| `redis_queue_depth` | Gauge | `queue="pending|processing|delayed|dead_letter"` | Real-time queue item counts in Redis |
| `smtp_failures_total` | Counter | `reason` (timeout, greylisted, 550_reject, etc.) | Total SMTP handshake & delivery errors |
| `dns_failures_total` | Counter | `type` (nxdomain, timeout, servfail, no_mx) | Total DNS query & MX resolution failures |
| `database_errors_total` | Counter | `operation` (query, ping, tx, pool) | Total PostgreSQL errors |
| `system_cpu_usage_percent` | Gauge | — | Host / process CPU utilization percentage |
| `system_memory_alloc_bytes`| Gauge | — | Current heap allocated memory in bytes |
| `system_memory_sys_bytes`  | Gauge | — | Total system memory requested from OS |
| `system_disk_usage_percent` | Gauge | — | Filesystem disk utilization percentage |
| `system_goroutines_count`  | Gauge | — | Active Go goroutine count |

---

## 3. Structured Logging & Correlation / Request IDs

### Log Format
All components output structured JSON logs to `stdout` via `log/slog`. Every log line includes standardized metadata fields for ingestion by AWS CloudWatch, Datadog, Elastic, or Loki.

### Correlation ID Flow
1. **Client / Gateway Request**: Incoming HTTP requests may supply `X-Request-ID` and `X-Correlation-ID`.
2. **Middleware Injection**: [`backend/internal/middleware/request_id.go`](file:///c:/Users/JAY/OneDrive/Pictures/Desktop/email-verifier-pro/backend/internal/middleware/request_id.go) generates cryptographically secure IDs if missing (`req_...` and `corr_...`) and attaches them to `context.Context` and response headers.
3. **Log Attachment**: [`backend/internal/middleware/logger.go`](file:///c:/Users/JAY/OneDrive/Pictures/Desktop/email-verifier-pro/backend/internal/middleware/logger.go) stamps `request_id`, `correlation_id`, `user_id`, `duration_ms`, `status`, and `bytes` on every request log.
4. **Worker Job Propagation**: When bulk verification or async single verification tasks are queued, the `correlation_id` is serialized in the job payload. Worker logs maintain the same correlation trace.

### Structured Log Schema Example

```json
{
  "timestamp": "2026-10-07T12:30:00.123Z",
  "level": "INFO",
  "service": "email-verifier-api",
  "environment": "production",
  "request_id": "req_a1b2c3d4e5f6071829",
  "correlation_id": "corr_f9e8d7c6b5a41324",
  "user_id": "usr_99482711",
  "method": "POST",
  "path": "/api/v1/verify",
  "status": 200,
  "duration_ms": 42.15,
  "bytes": 512,
  "remote_addr": "203.0.113.195",
  "user_agent": "Mozilla/5.0 ...",
  "msg": "http_request"
}
```

---

## 4. Health Check Endpoints & Probe Configuration

| Endpoint | Method | Purpose | Response | Probe Type |
| :--- | :---: | :--- | :---: | :--- |
| `/livez` | `GET` | Process liveness & responsiveness | `200 OK (text)` | Kubernetes / ECS Liveness Probe |
| `/readyz` | `GET` | Dependency readiness (DB & Redis) | `200 OK` or `503` | Kubernetes / ALB Readiness Probe |
| `/health` | `GET` | Standard JSON service status | `200 OK (JSON)` | Load Balancer Health Check |
| `/api/v1/health/detailed` | `GET` | Full diagnostic report with latencies, worker heartbeats, and disk/CPU health | `200 OK` or `503` | SRE Dashboard / Synthetic Monitor |
| `/metrics` | `GET` | Prometheus text exposition | `200 OK (text)` | Prometheus / Agent Scraping |
| `/api/v1/metrics` | `GET` | Real-time JSON metrics snapshot | `200 OK (JSON)` | Admin Console / Status Page |

### Sample Detailed Diagnostic Output (`/api/v1/health/detailed`)

```json
{
  "status": "healthy",
  "service": "email-verifier-api",
  "version": "1.0.0",
  "environment": "production",
  "timestamp": "2026-10-07T12:30:00Z",
  "uptime_seconds": 128450.2,
  "components": {
    "database": {
      "status": "healthy",
      "latency_ms": 1.45,
      "message": "Connected to PostgreSQL database",
      "last_checked": "2026-10-07T12:30:00Z"
    },
    "redis": {
      "status": "healthy",
      "latency_ms": 0.82,
      "message": "Connected to Redis queue cluster",
      "details": {
        "queue_depths": {
          "pending": 12,
          "processing": 4,
          "delayed": 0,
          "dead_letter": 0
        }
      },
      "last_checked": "2026-10-07T12:30:00Z"
    },
    "workers": {
      "status": "healthy",
      "message": "4 active worker daemons processing jobs",
      "details": {
        "active_count": 4,
        "worker_ids": ["worker-prod-01", "worker-prod-02", "worker-prod-03", "worker-prod-04"]
      },
      "last_checked": "2026-10-07T12:30:00Z"
    },
    "system_resources": {
      "status": "healthy",
      "message": "Resources within normal operating thresholds",
      "details": {
        "cpu_percent": 14.2,
        "disk_used_percent": 38.5,
        "memory_alloc_mb": 48.6,
        "goroutines": 32
      },
      "last_checked": "2026-10-07T12:30:00Z"
    }
  },
  "system": {
    "num_cpu": 8,
    "goroutines_count": 32,
    "cpu_usage_percent": 14.2,
    "memory_alloc_bytes": 50960768,
    "memory_sys_bytes": 74547200,
    "disk_usage_percent": 38.5
  }
}
```

---

## 5. Alerting Thresholds & Rules

### P1 Alerts (Critical — Immediate PagerDuty / On-Call Action)

| Alert Rule | Condition | Duration | Mitigation Action |
| :--- | :--- | :---: | :--- |
| **API 5xx Error Spike** | `rate(api_errors_total[5m]) / rate(api_requests_total[5m]) > 0.02` (2%) | 2 min | Inspect error logs, verify DB connection pool, rollback recent deploy. |
| **Database Unreachable** | Component status `database == unhealthy` | 1 min | Inspect RDS / Supabase connectivity, check network security groups. |
| **Redis Queue Cluster Down** | Component status `redis == unhealthy` | 1 min | Verify Redis container / ElastiCache cluster health. |
| **Zero Active Workers** | `worker_jobs_active == 0` AND `redis_queue_depth{queue="pending"} > 50` | 3 min | Restart worker daemons via systemd/docker compose; inspect worker crash logs. |
| **Host Disk Saturation** | `system_disk_usage_percent > 90%` | 2 min | Rotate/purge old container logs, clean `/var/log` and `/tmp`. |

### P2 Alerts (Warning — Escalation within 15 Minutes)

| Alert Rule | Condition | Duration | Mitigation Action |
| :--- | :--- | :---: | :--- |
| **Elevated Verification Latency** | `verification_duration_ms_p95 > 5000ms` (5s) | 5 min | Check upstream SMTP server throttling or DNS resolver delays. |
| **Redis Queue Backlog** | `redis_queue_depth{queue="pending"} > 1000` | 10 min | Scale worker concurrency or spawn additional worker nodes. |
| **Dead Letter Queue Accumulation** | `redis_queue_depth{queue="dead_letter"} > 20` | 15 min | Inspect dead letter error reasons, trigger manual requeue. |
| **SMTP Rejection Spike** | `rate(smtp_failures_total[10m]) > 20%` of verifications | 10 min | Check if outbound IP is greylisted/blacklisted (Spamhaus, Barracuda). |
| **High Memory / CPU Usage** | `system_cpu_usage_percent > 85%` or `MemoryAlloc > 85%` | 10 min | Profile goroutines/memory via pprof; scale instance size. |

---

## 6. Prometheus Scrape Configuration

Add the following job to your `prometheus.yml`:

```yaml
scrape_configs:
  - job_name: 'verifypro_api'
    scrape_interval: 15s
    metrics_path: '/metrics'
    scheme: 'https'
    static_configs:
      - targets: ['api.emailverifierpro.com:443']
        labels:
          environment: 'production'
          service: 'verifypro-api'

  - job_name: 'verifypro_internal'
    scrape_interval: 10s
    metrics_path: '/metrics'
    static_configs:
      - targets: ['127.0.0.1:8080']
        labels:
          environment: 'production'
          service: 'verifypro-backend'
```

---

## 7. Incident Response Runbooks

### Runbook 1: Elevated 5xx API Errors
1. Query structured logs filtered by `level="ERROR"` and `status>=500`.
2. Group by `path` and `error` to identify the failing handler.
3. Check database pool health: query `/api/v1/health/detailed` to confirm DB latency $< 10\text{ ms}$.
4. If related to a recent deployment, trigger instantaneous rollback:
   ```bash
   docker compose -f infrastructure/docker/docker-compose.prod.yml rollback
   ```

### Runbook 2: Redis Queue Backlog (Worker Lag)
1. Inspect active worker fleet:
   ```bash
   curl -s https://api.emailverifierpro.com/api/v1/health/detailed | jq .components.workers
   ```
2. Check worker logs on EC2:
   ```bash
   docker logs --tail 200 -f verifypro-worker
   ```
3. If workers are healthy but overwhelmed by CSV volume, scale worker container instances:
   ```bash
   docker compose -f infrastructure/docker/docker-compose.prod.yml up -d --scale worker=4
   ```

### Runbook 3: SMTP & DNS Resolution Degradation
1. Check failure taxonomy metrics in `/api/v1/metrics` under `.failures.smtp_by_type` and `.failures.dns_by_type`.
2. If `timeout` or `servfail` dominates DNS failures, verify local caching DNS resolver (`1.1.1.1` / `8.8.8.8`).
3. If `greylisted` or `550_reject` dominates SMTP failures, check server outbound reverse DNS (PTR) and IP reputation.
