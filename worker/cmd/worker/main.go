package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/emailverifierpro/backend/pkg/queue"
	"github.com/emailverifierpro/backend/pkg/verifier"
	"github.com/emailverifierpro/worker/internal/consumer"
	"github.com/emailverifierpro/worker/internal/store"
)

func main() {
	// 1. Structured JSON Logger Setup
	logLevel := slog.LevelInfo
	if os.Getenv("LOG_LEVEL") == "DEBUG" {
		logLevel = slog.LevelDebug
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel,
	}))
	slog.SetDefault(logger)

	logger.Info("Starting Email Verifier Pro Production Worker Daemon...")

	// 2. Configuration from Environment
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://localhost:6379/0"
	}

	supabaseURL := os.Getenv("SUPABASE_URL")
	supabaseKey := os.Getenv("SUPABASE_SERVICE_ROLE_KEY")

	concurrency := 4
	if cStr := os.Getenv("WORKER_CONCURRENCY"); cStr != "" {
		if c, err := strconv.Atoi(cStr); err == nil && c > 0 {
			concurrency = c
		}
	}

	perDomainConcurrency := 2
	if pdStr := os.Getenv("PER_DOMAIN_CONCURRENCY"); pdStr != "" {
		if pd, err := strconv.Atoi(pdStr); err == nil && pd > 0 {
			perDomainConcurrency = pd
		}
	}

	jobTimeoutSec := 15
	if toStr := os.Getenv("JOB_TIMEOUT_SEC"); toStr != "" {
		if to, err := strconv.Atoi(toStr); err == nil && to > 0 {
			jobTimeoutSec = to
		}
	}

	workerID := os.Getenv("WORKER_ID")
	if workerID == "" {
		workerID = "worker-" + strconv.Itoa(os.Getpid())
	}

	// 3. Queue Client Initialization
	redisClient := queue.NewRESPClient(redisURL, 3*time.Second)
	jobQueue := queue.NewRedisJobQueue(redisClient, queue.QueueConfig{
		BaseBackoff: 1 * time.Second,
		MaxBackoff:  30 * time.Minute,
		MaxAttempts: 3,
	})

	// 4. Supabase Result Store Initialization
	supabaseStore := store.NewSupabaseStore(store.SupabaseConfig{
		URL:            supabaseURL,
		ServiceRoleKey: supabaseKey,
		Timeout:        5 * time.Second,
	})

	// 5. Verification Pipeline & Domain Rate Limiter
	domainLimiter := verifier.NewDomainLimiter(perDomainConcurrency, 50*time.Millisecond)
	pipeline := verifier.NewPipeline(verifier.PipelineConfig{
		Timeout: time.Duration(jobTimeoutSec) * time.Second,
	})

	processor := consumer.NewVerificationProcessor(pipeline, domainLimiter, supabaseStore, logger)

	// 6. Worker Dispatcher Setup
	cfg := consumer.WorkerConfig{
		WorkerID:             workerID,
		Concurrency:          concurrency,
		PerDomainConcurrency: perDomainConcurrency,
		HeartbeatTTL:         10 * time.Second,
		PollTimeout:          1 * time.Second,
		JobTimeout:           time.Duration(jobTimeoutSec) * time.Second,
		DrainTimeout:         5 * time.Second,
		EnableReaper:         true,
		ReaperInterval:       5 * time.Second,
		ReaperLeaseTTL:       30 * time.Second,
	}

	dispatcher := consumer.NewDispatcher(cfg, jobQueue, processor, supabaseStore, logger)

	// 7. Signal Handling & Execution
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		sig := <-stopChan
		logger.Info("Shutdown signal captured, beginning graceful drain...", "signal", sig.String())
		cancel()
	}()

	if err := dispatcher.Start(ctx); err != nil {
		logger.Error("Fatal daemon error encountered", "error", err)
		os.Exit(1)
	}

	logger.Info("Worker daemon shutdown completed cleanly.")
}
