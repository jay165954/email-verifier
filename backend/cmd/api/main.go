package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/emailverifierpro/backend/internal/api"
	"github.com/emailverifierpro/backend/internal/config"
	"github.com/emailverifierpro/backend/internal/database"
	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/services"
	"github.com/emailverifierpro/backend/pkg/queue"
	"github.com/emailverifierpro/backend/pkg/storage"
)

func buildServer(cfg *config.Config, logger *slog.Logger) (*http.Server, database.Database) {
	if logger == nil {
		logger = slog.Default()
	}

	// Initialize core database client
	db := database.NewClient(cfg.DatabaseURL)

	// Initialize S3 Storage client (supports IAM role on EC2, env vars, or graceful in-memory mock fallback)
	var storageSvc storage.StorageService
	storageCfg := cfg.StorageConfig()
	s3Client, err := storage.NewS3Client(storageCfg, nil)
	if err == nil {
		storageSvc = s3Client
		logger.Info("s3_storage_initialized",
			slog.String("bucket", cfg.S3Bucket),
			slog.String("region", cfg.S3Region),
			slog.Bool("ssl", cfg.S3UseSSL),
		)
	} else {
		storageSvc = storage.NewMockStorageClient(cfg.S3Bucket)
		logger.Info("mock_storage_initialized",
			slog.String("bucket", cfg.S3Bucket),
			slog.String("mode", "in-memory-fallback"),
		)
	}

	// Initialize Redis client and job queue (survives outages gracefully without crashing)
	redisClient := queue.NewRESPClient(cfg.RedisURL, 2*time.Second)
	jobQueue := queue.NewRedisJobQueue(redisClient, queue.QueueConfig{})

	// Initialize application domain services
	verifySvc := services.NewVerificationService(services.VerificationServiceConfig{
		Database: db,
	})
	userSvc := services.NewUserService(db)
	userSvc.SetVerificationService(verifySvc)
	bulkSvc := services.NewBulkVerificationService(services.BulkServiceConfig{
		Database:            db,
		JobQueue:            jobQueue,
		RedisClient:         redisClient,
		VerificationService: verifySvc,
		Storage:             storageSvc,
	})
	domainSvc := services.NewDomainService(services.DomainServiceConfig{
		Database: db,
	})

	// Initialize security & traffic middleware
	authMw := middleware.NewAuthMiddleware(middleware.AuthMiddlewareConfig{
		JWTSecret: cfg.JWTSecret,
	})
	rateLimiter := middleware.NewRateLimiter(cfg.RateLimitRPM)

	// Build router with full middleware pipeline
	router := api.NewRouter(api.RouterConfig{
		Config:              cfg,
		Database:            db,
		RedisClient:         redisClient,
		JobQueue:            jobQueue,
		UserService:         userSvc,
		VerificationService: verifySvc,
		BulkService:         bulkSvc,
		DomainService:       domainSvc,
		Storage:             storageSvc,
		AuthMiddleware:      authMw,
		RateLimiter:         rateLimiter,
		Logger:              logger,
	})

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	return server, db
}

func main() {
	// 1. Structured Logging Initialization
	logHandler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	logger := slog.New(logHandler)
	slog.SetDefault(logger)

	// 2. Load Configuration (sanitized, zero secret leakage in logs)
	cfg := config.Load()
	logger.Info("starting_server",
		slog.String("service", "email-verifier-api"),
		slog.String("environment", cfg.Environment),
		slog.String("port", cfg.Port),
		slog.Int("rate_limit_rpm", cfg.RateLimitRPM),
		slog.Int("cors_allowed_count", len(cfg.CORSOrigins)),
	)

	// 3. Build HTTP Server & Core Dependencies
	server, _ := buildServer(cfg, logger)

	// 4. Graceful Shutdown Listener
	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM, syscall.SIGINT)

	go func() {
		logger.Info("server_listening", slog.String("addr", server.Addr))
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server_fatal_error", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	// Block until termination signal received
	sig := <-stopChan
	logger.Info("shutdown_signal_received", slog.String("signal", sig.String()))

	// Context for graceful drain (up to 10 seconds for active requests)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful_shutdown_failed", slog.String("error", err.Error()))
		os.Exit(1)
	}

	logger.Info("server_stopped_gracefully")
}
