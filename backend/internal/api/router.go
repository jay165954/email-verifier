package api

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/emailverifierpro/backend/internal/config"
	"github.com/emailverifierpro/backend/internal/database"
	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/services"
	"github.com/emailverifierpro/backend/pkg/apikeys"
	"github.com/emailverifierpro/backend/pkg/credits"
	"github.com/emailverifierpro/backend/pkg/queue"
	"github.com/emailverifierpro/backend/pkg/storage"
	"github.com/emailverifierpro/backend/pkg/webhooks"
)

// RouterConfig contains all dependencies required to build the HTTP router
type RouterConfig struct {
	Config              *config.Config
	Database            database.Database
	RedisClient         queue.RedisClient
	JobQueue            queue.JobQueue
	UserService         services.UserService
	VerificationService services.VerificationService
	BulkService         services.BulkVerificationService
	DomainService       services.DomainService
	PreFlightService    services.PreFlightService
	CreditService       credits.CreditService
	ApiKeyService       apikeys.Service
	WebhookService      webhooks.Service
	Storage             storage.StorageService
	AuthMiddleware      *middleware.AuthMiddleware
	RateLimiter         *middleware.RateLimiter
	Logger              *slog.Logger
}

// NewRouter constructs the HTTP handler with all endpoints and middleware applied
func NewRouter(rc RouterConfig) http.Handler {
	mux := http.NewServeMux()

	healthH := HealthHandler(rc.Config, rc.Database, rc.RedisClient)
	meH := rc.AuthMiddleware.Handler(MeHandler(rc.UserService))

	verifySvc := rc.VerificationService
	if verifySvc == nil {
		verifySvc = services.NewVerificationService(services.VerificationServiceConfig{
			Database: rc.Database,
		})
	}
	verifyH := rc.AuthMiddleware.Handler(VerifyHandler(verifySvc))

	bulkSvc := rc.BulkService
	if bulkSvc == nil {
		bulkSvc = services.NewBulkVerificationService(services.BulkServiceConfig{
			Database:            rc.Database,
			JobQueue:            rc.JobQueue,
			RedisClient:         rc.RedisClient,
			VerificationService: verifySvc,
			Storage:             rc.Storage,
		})
	}
	bulkUploadH := rc.AuthMiddleware.Handler(BulkUploadHandler(bulkSvc))
	bulkJobsH := rc.AuthMiddleware.Handler(BulkJobsHandler(bulkSvc))
	verificationsH := rc.AuthMiddleware.Handler(VerificationsHandler(verifySvc))

	preFlightSvc := rc.PreFlightService
	if preFlightSvc == nil {
		preFlightSvc = services.NewPreFlightService(bulkSvc)
	}
	preFlightH := rc.AuthMiddleware.Handler(PreFlightHandler(preFlightSvc))

	domainSvc := rc.DomainService
	if domainSvc == nil {
		domainSvc = services.NewDomainService(services.DomainServiceConfig{
			Database: rc.Database,
		})
	}
	domainsH := rc.AuthMiddleware.Handler(DomainsHandler(domainSvc))

	// Health check & Monitoring endpoints
	mux.HandleFunc("/health", healthH)
	mux.HandleFunc("/healthz", healthH)
	mux.HandleFunc("/livez", LivenessHandler())
	mux.HandleFunc("/readyz", ReadinessHandler(rc.Database, rc.RedisClient))
	mux.HandleFunc("/api/v1/health", healthH)
	mux.HandleFunc("/api/v1/health/detailed", DetailedHealthHandler(rc.Config, rc.Database, rc.RedisClient, rc.JobQueue))
	mux.HandleFunc("/metrics", PrometheusMetricsHandler())
	mux.HandleFunc("/api/v1/metrics", JSONMetricsHandler())

	// Protected user API
	mux.HandleFunc("/api/v1/me", meH.ServeHTTP)

	// Protected verification API
	mux.HandleFunc("/api/v1/verify", verifyH.ServeHTTP)
	mux.HandleFunc("/api/v1/verifications", verificationsH.ServeHTTP)
	mux.HandleFunc("/api/v1/verifications/", verificationsH.ServeHTTP)

	// Protected bulk verification API
	mux.HandleFunc("/api/v1/bulk/verify", bulkUploadH.ServeHTTP)
	mux.HandleFunc("/api/v1/bulk/jobs", bulkJobsH.ServeHTTP)

	// Campaign Pre-Flight analysis & Bulk Jobs details
	// GET /api/v1/bulk/jobs/{id}/preflight or GET/POST/etc /api/v1/bulk/jobs/{id}
	mux.HandleFunc("/api/v1/bulk/jobs/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/preflight") {
			preFlightH.ServeHTTP(w, r)
			return
		}
		bulkJobsH.ServeHTTP(w, r)
	})

	// Protected domain intelligence API
	mux.HandleFunc("/api/v1/domains", domainsH.ServeHTTP)
	mux.HandleFunc("/api/v1/domains/", domainsH.ServeHTTP)

	// Protected credits & usage billing API
	creditSvc := rc.CreditService
	if creditSvc == nil {
		creditSvc = credits.NewCreditService(nil)
	}
	creditsBaseH := rc.AuthMiddleware.Handler(CreditsHandler(creditSvc))
	creditTxH := rc.AuthMiddleware.Handler(CreditTransactionsHandler(creditSvc))
	creditEstH := rc.AuthMiddleware.Handler(CreditEstimateHandler(creditSvc))
	creditBuyH := rc.AuthMiddleware.Handler(CreditPurchaseHandler(creditSvc))

	mux.HandleFunc("/api/v1/credits", creditsBaseH.ServeHTTP)
	mux.HandleFunc("/api/v1/credits/packages", creditsBaseH.ServeHTTP)
	mux.HandleFunc("/api/v1/credits/transactions", creditTxH.ServeHTTP)
	mux.HandleFunc("/api/v1/credits/estimate", creditEstH.ServeHTTP)
	mux.HandleFunc("/api/v1/credits/calculate-bulk", creditEstH.ServeHTTP)
	mux.HandleFunc("/api/v1/credits/purchase", creditBuyH.ServeHTTP)

	devBulkH := rc.AuthMiddleware.Handler(DeveloperBulkHandler(bulkSvc))
	devResultsH := rc.AuthMiddleware.Handler(DeveloperResultsHandler(verifySvc))
	devJobsH := rc.AuthMiddleware.Handler(DeveloperJobsHandler(bulkSvc))

	// Protected API key management
	apiKeySvc := rc.ApiKeyService
	if apiKeySvc == nil {
		apiKeySvc = apikeys.NewService(nil)
	}
	keysH := rc.AuthMiddleware.Handler(ApiKeysHandler(apiKeySvc))
	keyActionH := rc.AuthMiddleware.Handler(ApiKeyActionHandler(apiKeySvc))

	mux.HandleFunc("/api/v1/keys", keysH.ServeHTTP)
	mux.HandleFunc("/api/v1/keys/", keyActionH.ServeHTTP)

	// Protected Webhooks API
	whkSvc := rc.WebhookService
	if whkSvc == nil {
		whkCfg := webhooks.DefaultConfig()
		if rc.Config != nil && (rc.Config.Environment == "test" || rc.Config.Environment == "development") {
			whkCfg.AllowLocalhost = true
		}
		whkSvc = webhooks.NewService(nil, whkCfg)
	}
	whkH := rc.AuthMiddleware.Handler(WebhooksHandler(whkSvc))
	whkItemH := rc.AuthMiddleware.Handler(WebhookItemHandler(whkSvc))

	mux.HandleFunc("/api/v1/webhooks", whkH.ServeHTTP)
	mux.HandleFunc("/api/v1/webhooks/", whkItemH.ServeHTTP)

	// Standard Developer API Endpoints (v1)
	mux.HandleFunc("/api/v1/bulk", devBulkH.ServeHTTP)
	mux.HandleFunc("/api/v1/results", devResultsH.ServeHTTP)
	mux.HandleFunc("/api/v1/results/", devResultsH.ServeHTTP)
	mux.HandleFunc("/api/v1/jobs", devJobsH.ServeHTTP)
	mux.HandleFunc("/api/v1/jobs/", devJobsH.ServeHTTP)

	// Interactive OpenAPI Documentation & Spec
	mux.HandleFunc("/openapi.json", OpenAPISpecHandler())
	mux.HandleFunc("/docs", OpenAPIDocsHandler())
	mux.HandleFunc("/docs/", OpenAPIDocsHandler())

	// API Discovery / Root
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			NotFoundHandler()(w, r)
			return
		}
		middleware.RespondJSON(w, r, http.StatusOK, map[string]interface{}{
			"name":        "Email Verifier Pro API",
			"status":      "online",
			"version":     "1.0.0",
			"environment": rc.Config.Environment,
			"docs_url":    "/docs",
		})
	})

	// Wrap mux with middleware in order of execution:
	// RequestID -> Logger -> CORS -> RateLimiter -> Mux
	var handler http.Handler = mux

	if rc.RateLimiter != nil {
		handler = rc.RateLimiter.Handler(handler)
	}

	if rc.Config != nil && len(rc.Config.CORSOrigins) > 0 {
		handler = middleware.CORSMiddleware(rc.Config.CORSOrigins)(handler)
	}

	if rc.Logger != nil {
		handler = middleware.LoggerMiddleware(rc.Logger)(handler)
	}

	handler = middleware.RequestIDMiddleware(handler)

	return handler
}
