package monitoring

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// MetricType defines the metric category
type MetricType string

const (
	MetricTypeCounter   MetricType = "counter"
	MetricTypeGauge     MetricType = "gauge"
	MetricTypeHistogram MetricType = "histogram"
)

var defaultLatencyBuckets = []float64{5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000, 10000}

// Counter represents a monotonically increasing value
type Counter struct {
	value uint64
}

func (c *Counter) Inc() {
	atomic.AddUint64(&c.value, 1)
}

func (c *Counter) Add(v uint64) {
	atomic.AddUint64(&c.value, v)
}

func (c *Counter) Get() uint64 {
	return atomic.LoadUint64(&c.value)
}

// Gauge represents a value that can go up or down
type Gauge struct {
	value int64
}

func (g *Gauge) Set(v int64) {
	atomic.StoreInt64(&g.value, v)
}

func (g *Gauge) Inc() {
	atomic.AddInt64(&g.value, 1)
}

func (g *Gauge) Dec() {
	atomic.AddInt64(&g.value, -1)
}

func (g *Gauge) Add(v int64) {
	atomic.AddInt64(&g.value, v)
}

func (g *Gauge) Get() int64 {
	return atomic.LoadInt64(&g.value)
}

// Histogram tracks duration / size distributions with quantiles and buckets
type Histogram struct {
	mu      sync.RWMutex
	buckets []float64
	counts  []uint64
	count   uint64
	sum     float64
	min     float64
	max     float64
	samples []float64
}

func NewHistogram(buckets []float64) *Histogram {
	if len(buckets) == 0 {
		buckets = defaultLatencyBuckets
	}
	sortedBuckets := make([]float64, len(buckets))
	copy(sortedBuckets, buckets)
	sort.Float64s(sortedBuckets)

	return &Histogram{
		buckets: sortedBuckets,
		counts:  make([]uint64, len(sortedBuckets)),
		min:     math.MaxFloat64,
		samples: make([]float64, 0, 1024),
	}
}

func (h *Histogram) Observe(val float64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.count++
	h.sum += val
	if val < h.min {
		h.min = val
	}
	if val > h.max {
		h.max = val
	}

	for i, b := range h.buckets {
		if val <= b {
			h.counts[i]++
		}
	}

	if len(h.samples) < 2048 {
		h.samples = append(h.samples, val)
	} else {
		// Reservoir sampling
		h.samples[h.count%2048] = val
	}
}

type HistogramStats struct {
	Count float64            `json:"count"`
	Sum   float64            `json:"sum"`
	Min   float64            `json:"min"`
	Max   float64            `json:"max"`
	Avg   float64            `json:"avg"`
	P50   float64            `json:"p50"`
	P90   float64            `json:"p90"`
	P95   float64            `json:"p95"`
	P99   float64            `json:"p99"`
	Buckets map[string]uint64 `json:"buckets"`
}

func (h *Histogram) Stats() HistogramStats {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if h.count == 0 {
		return HistogramStats{
			Buckets: make(map[string]uint64),
		}
	}

	avg := h.sum / float64(h.count)
	minVal := h.min
	if minVal == math.MaxFloat64 {
		minVal = 0
	}

	// Calculate quantiles from samples
	sorted := make([]float64, len(h.samples))
	copy(sorted, h.samples)
	sort.Float64s(sorted)

	getQuantile := func(q float64) float64 {
		if len(sorted) == 0 {
			return 0
		}
		idx := int(float64(len(sorted)-1) * q)
		return sorted[idx]
	}

	bucketMap := make(map[string]uint64)
	for i, b := range h.buckets {
		bucketMap[fmt.Sprintf("<=%.1f", b)] = h.counts[i]
	}

	return HistogramStats{
		Count:   float64(h.count),
		Sum:     h.sum,
		Min:     minVal,
		Max:     h.max,
		Avg:     avg,
		P50:     getQuantile(0.50),
		P90:     getQuantile(0.90),
		P95:     getQuantile(0.95),
		P99:     getQuantile(0.99),
		Buckets: bucketMap,
	}
}

// Registry stores and manages all production metrics
type Registry struct {
	mu sync.RWMutex

	// API Metrics
	apiRequestsTotal *Counter
	apiErrorsTotal   *Counter
	apiStatusCounters map[int]*Counter
	apiLatencyHist   *Histogram

	// Verification Pipeline Metrics
	verificationLatencyHist *Histogram
	verificationCount       *Counter
	verificationErrors      *Counter

	// Worker Metrics
	workerJobsTotal      *Counter
	workerJobsSuccess    *Counter
	workerJobsFailed     *Counter
	workerJobsRetried    *Counter
	workerJobsDeadLetter *Counter
	workerActiveJobs     *Gauge

	// Failure Taxonomy Metrics
	smtpFailuresTotal *Counter
	smtpFailureTypes  map[string]*Counter

	dnsFailuresTotal *Counter
	dnsFailureTypes  map[string]*Counter

	databaseErrorsTotal *Counter
	databaseErrorTypes  map[string]*Counter

	// Queue Metrics
	redisQueueDepths map[string]*Gauge

	startTime time.Time
}

var (
	defaultRegistry *Registry
	registryOnce    sync.Once
)

// Default returns the global metrics registry singleton
func Default() *Registry {
	registryOnce.Do(func() {
		defaultRegistry = NewRegistry()
	})
	return defaultRegistry
}

// NewRegistry initializes an isolated metrics registry
func NewRegistry() *Registry {
	return &Registry{
		apiRequestsTotal:        &Counter{},
		apiErrorsTotal:          &Counter{},
		apiStatusCounters:       make(map[int]*Counter),
		apiLatencyHist:          NewHistogram(defaultLatencyBuckets),
		verificationLatencyHist: NewHistogram([]float64{10, 50, 100, 250, 500, 1000, 2000, 5000, 10000, 15000}),
		verificationCount:       &Counter{},
		verificationErrors:      &Counter{},
		workerJobsTotal:         &Counter{},
		workerJobsSuccess:       &Counter{},
		workerJobsFailed:        &Counter{},
		workerJobsRetried:       &Counter{},
		workerJobsDeadLetter:    &Counter{},
		workerActiveJobs:        &Gauge{},
		smtpFailuresTotal:       &Counter{},
		smtpFailureTypes:        make(map[string]*Counter),
		dnsFailuresTotal:        &Counter{},
		dnsFailureTypes:         make(map[string]*Counter),
		databaseErrorsTotal:     &Counter{},
		databaseErrorTypes:      make(map[string]*Counter),
		redisQueueDepths: map[string]*Gauge{
			"pending":     &Gauge{},
			"processing":  &Gauge{},
			"delayed":     &Gauge{},
			"dead_letter": &Gauge{},
		},
		startTime: time.Now().UTC(),
	}
}

// API Metrics Methods
func (r *Registry) RecordAPIRequest(method, path string, statusCode int, durationMs float64) {
	r.apiRequestsTotal.Inc()
	r.apiLatencyHist.Observe(durationMs)

	if statusCode >= 400 {
		r.apiErrorsTotal.Inc()
	}

	r.mu.Lock()
	if c, ok := r.apiStatusCounters[statusCode]; ok {
		c.Inc()
	} else {
		newCounter := &Counter{}
		newCounter.Inc()
		r.apiStatusCounters[statusCode] = newCounter
	}
	r.mu.Unlock()
}

// Verification Latency & Failures Methods
func (r *Registry) RecordVerification(durationMs float64, err error) {
	r.verificationCount.Inc()
	r.verificationLatencyHist.Observe(durationMs)
	if err != nil {
		r.verificationErrors.Inc()
	}
}

// SMTP Failure Tracking
func (r *Registry) RecordSMTPFailure(reason string) {
	r.smtpFailuresTotal.Inc()
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.smtpFailureTypes[reason]; ok {
		c.Inc()
	} else {
		newC := &Counter{}
		newC.Inc()
		r.smtpFailureTypes[reason] = newC
	}
}

// DNS Failure Tracking
func (r *Registry) RecordDNSFailure(errorType string) {
	r.dnsFailuresTotal.Inc()
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.dnsFailureTypes[errorType]; ok {
		c.Inc()
	} else {
		newC := &Counter{}
		newC.Inc()
		r.dnsFailureTypes[errorType] = newC
	}
}

// Database Error Tracking
func (r *Registry) RecordDatabaseError(op string) {
	r.databaseErrorsTotal.Inc()
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.databaseErrorTypes[op]; ok {
		c.Inc()
	} else {
		newC := &Counter{}
		newC.Inc()
		r.databaseErrorTypes[op] = newC
	}
}

// Worker Metrics Methods
func (r *Registry) RecordWorkerJob(status string) {
	r.workerJobsTotal.Inc()
	switch status {
	case "completed", "success":
		r.workerJobsSuccess.Inc()
	case "failed":
		r.workerJobsFailed.Inc()
	case "retry", "retried":
		r.workerJobsRetried.Inc()
	case "dead_letter":
		r.workerJobsDeadLetter.Inc()
	}
}

func (r *Registry) SetWorkerActiveJobs(count int64) {
	r.workerActiveJobs.Set(count)
}

// Redis Queue Depth Methods
func (r *Registry) SetQueueDepth(queueName string, depth int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if g, ok := r.redisQueueDepths[queueName]; ok {
		g.Set(depth)
	} else {
		newG := &Gauge{}
		newG.Set(depth)
		r.redisQueueDepths[queueName] = newG
	}
}

// MetricsSnapshot represents complete JSON metrics snapshot
type MetricsSnapshot struct {
	UptimeSeconds float64 `json:"uptime_seconds"`
	Timestamp     string  `json:"timestamp"`

	API struct {
		RequestsTotal uint64            `json:"requests_total"`
		ErrorsTotal   uint64            `json:"errors_total"`
		StatusCodes   map[int]uint64    `json:"status_codes"`
		LatencyStats  HistogramStats    `json:"latency_ms"`
	} `json:"api"`

	Verification struct {
		TotalCount   uint64         `json:"total_count"`
		ErrorCount   uint64         `json:"error_count"`
		LatencyStats HistogramStats `json:"latency_ms"`
	} `json:"verification"`

	Worker struct {
		JobsTotal      uint64 `json:"jobs_total"`
		JobsSuccess    uint64 `json:"jobs_success"`
		JobsFailed     uint64 `json:"jobs_failed"`
		JobsRetried    uint64 `json:"jobs_retried"`
		JobsDeadLetter uint64 `json:"jobs_dead_letter"`
		ActiveJobs     int64  `json:"active_jobs"`
	} `json:"worker"`

	Failures struct {
		SMTPTotal   uint64            `json:"smtp_total"`
		SMTPByType  map[string]uint64 `json:"smtp_by_type"`
		DNSTotal    uint64            `json:"dns_total"`
		DNSByType   map[string]uint64 `json:"dns_by_type"`
		DBErrors    uint64            `json:"database_total"`
		DBByOp      map[string]uint64 `json:"database_by_op"`
	} `json:"failures"`

	QueueDepths map[string]int64 `json:"queue_depths"`
	System      SystemMetrics    `json:"system"`
}

// Snapshot generates a complete metrics snapshot for JSON reporting
func (r *Registry) Snapshot() MetricsSnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()

	snap := MetricsSnapshot{
		UptimeSeconds: time.Since(r.startTime).Seconds(),
		Timestamp:     time.Now().UTC().Format(time.RFC3339),
		QueueDepths:   make(map[string]int64),
	}

	// API
	snap.API.RequestsTotal = r.apiRequestsTotal.Get()
	snap.API.ErrorsTotal = r.apiErrorsTotal.Get()
	snap.API.StatusCodes = make(map[int]uint64)
	for code, cnt := range r.apiStatusCounters {
		snap.API.StatusCodes[code] = cnt.Get()
	}
	snap.API.LatencyStats = r.apiLatencyHist.Stats()

	// Verification
	snap.Verification.TotalCount = r.verificationCount.Get()
	snap.Verification.ErrorCount = r.verificationErrors.Get()
	snap.Verification.LatencyStats = r.verificationLatencyHist.Stats()

	// Worker
	snap.Worker.JobsTotal = r.workerJobsTotal.Get()
	snap.Worker.JobsSuccess = r.workerJobsSuccess.Get()
	snap.Worker.JobsFailed = r.workerJobsFailed.Get()
	snap.Worker.JobsRetried = r.workerJobsRetried.Get()
	snap.Worker.JobsDeadLetter = r.workerJobsDeadLetter.Get()
	snap.Worker.ActiveJobs = r.workerActiveJobs.Get()

	// Failures
	snap.Failures.SMTPTotal = r.smtpFailuresTotal.Get()
	snap.Failures.SMTPByType = make(map[string]uint64)
	for k, v := range r.smtpFailureTypes {
		snap.Failures.SMTPByType[k] = v.Get()
	}

	snap.Failures.DNSTotal = r.dnsFailuresTotal.Get()
	snap.Failures.DNSByType = make(map[string]uint64)
	for k, v := range r.dnsFailureTypes {
		snap.Failures.DNSByType[k] = v.Get()
	}

	snap.Failures.DBErrors = r.databaseErrorsTotal.Get()
	snap.Failures.DBByOp = make(map[string]uint64)
	for k, v := range r.databaseErrorTypes {
		snap.Failures.DBByOp[k] = v.Get()
	}

	for q, g := range r.redisQueueDepths {
		snap.QueueDepths[q] = g.Get()
	}

	snap.System = CollectSystemMetrics()

	return snap
}

// PrometheusFormat serializes all metrics into standard Prometheus exposition text format
func (r *Registry) PrometheusFormat() string {
	snap := r.Snapshot()
	var b strings.Builder

	// Uptime
	b.WriteString("# HELP process_uptime_seconds Total seconds since process launch\n")
	b.WriteString("# TYPE process_uptime_seconds gauge\n")
	b.WriteString(fmt.Sprintf("process_uptime_seconds %.2f\n\n", snap.UptimeSeconds))

	// API Requests
	b.WriteString("# HELP api_requests_total Total number of processed HTTP requests\n")
	b.WriteString("# TYPE api_requests_total counter\n")
	b.WriteString(fmt.Sprintf("api_requests_total %d\n\n", snap.API.RequestsTotal))

	// API Errors
	b.WriteString("# HELP api_errors_total Total number of HTTP 4xx and 5xx errors\n")
	b.WriteString("# TYPE api_errors_total counter\n")
	b.WriteString(fmt.Sprintf("api_errors_total %d\n\n", snap.API.ErrorsTotal))

	// API Status Codes
	b.WriteString("# HELP api_http_status_codes_total HTTP responses by status code\n")
	b.WriteString("# TYPE api_http_status_codes_total counter\n")
	for code, count := range snap.API.StatusCodes {
		b.WriteString(fmt.Sprintf("api_http_status_codes_total{code=\"%d\"} %d\n", code, count))
	}
	b.WriteString("\n")

	// Verification Latency
	b.WriteString("# HELP verification_duration_ms_avg Average email verification latency in milliseconds\n")
	b.WriteString("# TYPE verification_duration_ms_avg gauge\n")
	b.WriteString(fmt.Sprintf("verification_duration_ms_avg %.2f\n\n", snap.Verification.LatencyStats.Avg))

	b.WriteString("# HELP verification_duration_ms_p95 95th percentile email verification latency in milliseconds\n")
	b.WriteString("# TYPE verification_duration_ms_p95 gauge\n")
	b.WriteString(fmt.Sprintf("verification_duration_ms_p95 %.2f\n\n", snap.Verification.LatencyStats.P95))

	b.WriteString("# HELP verification_duration_ms_p99 99th percentile email verification latency in milliseconds\n")
	b.WriteString("# TYPE verification_duration_ms_p99 gauge\n")
	b.WriteString(fmt.Sprintf("verification_duration_ms_p99 %.2f\n\n", snap.Verification.LatencyStats.P99))

	b.WriteString("# HELP verifications_total Total email verification requests processed\n")
	b.WriteString("# TYPE verifications_total counter\n")
	b.WriteString(fmt.Sprintf("verifications_total %d\n\n", snap.Verification.TotalCount))

	// Worker Jobs
	b.WriteString("# HELP worker_jobs_total Total asynchronous verification jobs processed by workers\n")
	b.WriteString("# TYPE worker_jobs_total counter\n")
	b.WriteString(fmt.Sprintf("worker_jobs_total{status=\"success\"} %d\n", snap.Worker.JobsSuccess))
	b.WriteString(fmt.Sprintf("worker_jobs_total{status=\"failed\"} %d\n", snap.Worker.JobsFailed))
	b.WriteString(fmt.Sprintf("worker_jobs_total{status=\"retried\"} %d\n", snap.Worker.JobsRetried))
	b.WriteString(fmt.Sprintf("worker_jobs_total{status=\"dead_letter\"} %d\n\n", snap.Worker.JobsDeadLetter))

	b.WriteString("# HELP worker_jobs_active Current number of in-flight jobs being processed\n")
	b.WriteString("# TYPE worker_jobs_active gauge\n")
	b.WriteString(fmt.Sprintf("worker_jobs_active %d\n\n", snap.Worker.ActiveJobs))

	// Queue Depths
	b.WriteString("# HELP redis_queue_depth Current item depth per Redis job queue\n")
	b.WriteString("# TYPE redis_queue_depth gauge\n")
	for q, depth := range snap.QueueDepths {
		b.WriteString(fmt.Sprintf("redis_queue_depth{queue=\"%s\"} %d\n", q, depth))
	}
	b.WriteString("\n")

	// Failure Taxonomies
	b.WriteString("# HELP smtp_failures_total Total SMTP connection/handshake/mailbox failures\n")
	b.WriteString("# TYPE smtp_failures_total counter\n")
	b.WriteString(fmt.Sprintf("smtp_failures_total %d\n", snap.Failures.SMTPTotal))
	for reason, cnt := range snap.Failures.SMTPByType {
		b.WriteString(fmt.Sprintf("smtp_failures_total{reason=\"%s\"} %d\n", reason, cnt))
	}
	b.WriteString("\n")

	b.WriteString("# HELP dns_failures_total Total DNS lookup errors (MX/A/TXT)\n")
	b.WriteString("# TYPE dns_failures_total counter\n")
	b.WriteString(fmt.Sprintf("dns_failures_total %d\n", snap.Failures.DNSTotal))
	for errType, cnt := range snap.Failures.DNSByType {
		b.WriteString(fmt.Sprintf("dns_failures_total{type=\"%s\"} %d\n", errType, cnt))
	}
	b.WriteString("\n")

	b.WriteString("# HELP database_errors_total Total PostgreSQL errors encountered\n")
	b.WriteString("# TYPE database_errors_total counter\n")
	b.WriteString(fmt.Sprintf("database_errors_total %d\n", snap.Failures.DBErrors))
	for op, cnt := range snap.Failures.DBByOp {
		b.WriteString(fmt.Sprintf("database_errors_total{operation=\"%s\"} %d\n", op, cnt))
	}
	b.WriteString("\n")

	// System Resources
	b.WriteString("# HELP system_cpu_usage_percent Process CPU utilization percentage\n")
	b.WriteString("# TYPE system_cpu_usage_percent gauge\n")
	b.WriteString(fmt.Sprintf("system_cpu_usage_percent %.2f\n\n", snap.System.CPUUsagePercent))

	b.WriteString("# HELP system_memory_alloc_bytes Current allocated heap memory in bytes\n")
	b.WriteString("# TYPE system_memory_alloc_bytes gauge\n")
	b.WriteString(fmt.Sprintf("system_memory_alloc_bytes %d\n\n", snap.System.MemoryAllocBytes))

	b.WriteString("# HELP system_memory_sys_bytes Total system memory obtained from OS in bytes\n")
	b.WriteString("# TYPE system_memory_sys_bytes gauge\n")
	b.WriteString(fmt.Sprintf("system_memory_sys_bytes %d\n\n", snap.System.MemorySysBytes))

	b.WriteString("# HELP system_goroutines_count Current number of active goroutines\n")
	b.WriteString("# TYPE system_goroutines_count gauge\n")
	b.WriteString(fmt.Sprintf("system_goroutines_count %d\n\n", snap.System.GoroutinesCount))

	b.WriteString("# HELP system_disk_usage_percent Disk utilization percentage\n")
	b.WriteString("# TYPE system_disk_usage_percent gauge\n")
	b.WriteString(fmt.Sprintf("system_disk_usage_percent %.2f\n\n", snap.System.DiskUsagePercent))

	return b.String()
}
