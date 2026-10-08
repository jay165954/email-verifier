# Project Structure Specification

## 1. Monorepo Organization Overview

The platform uses a structured monorepo pattern that cleanly decouples the **Next.js Frontend (Vercel)**, the **Go REST API (AWS EC2)**, the **Go Verification Workers (AWS EC2)**, and the **Supabase Database Schemas**.

```
email-verifier-pro/
├── apps/
│   ├── web/                         # Next.js 14+ Frontend (TypeScript, Tailwind CSS)
│   │   ├── app/                     # App Router pages and route handlers
│   │   │   ├── (auth)/              # Login, register, forgot-password, callback
│   │   │   ├── (dashboard)/         # Protected SaaS dashboard
│   │   │   │   ├── verify/          # Single email verification view
│   │   │   │   ├── bulk/            # Bulk CSV/XLSX file upload & progress tracker
│   │   │   │   ├── domains/         # Domain intelligence & health explorer
│   │   │   │   ├── campaigns/       # Campaign pre-flight deliverability simulator
│   │   │   │   ├── api-keys/        # API key generation, hashing & permission scopes
│   │   │   │   ├── billing/         # Credit balance, top-up & usage analytics
│   │   │   │   ├── webhooks/        # Webhook endpoint manager & delivery logs
│   │   │   │   └── audit-logs/      # Security & activity audit logs
│   │   │   ├── api/                 # Next.js BFF proxy routes (if needed)
│   │   │   ├── layout.tsx           # Global shell & theme provider
│   │   │   └── page.tsx             # Marketing / landing page
│   │   ├── components/              # Modular, reusable React components
│   │   │   ├── ui/                  # Button, Dialog, Input, Progress, Tooltip
│   │   │   ├── verifier/            # Verification results display, badges, score gauge
│   │   │   ├── bulk/                # Drag-and-drop CSV uploader, column mapper
│   │   │   ├── charts/              # Deliverability breakdown, historical volume
│   │   │   └── layout/              # Sidebar, Header, UserMenu, Breadcrumbs
│   │   ├── lib/                     # Frontend client utilities
│   │   │   ├── supabase/            # Browser & server Supabase client (anon key only)
│   │   │   ├── api-client.ts        # Typed fetch client for the Go REST API
│   │   │   └── utils.ts             # Formatters, CSV helpers, sanitizers
│   │   ├── styles/                  # Tailwind CSS configuration and custom styles
│   │   ├── package.json             # Frontend dependencies
│   │   ├── tsconfig.json            # Strict TypeScript configuration
│   │   └── tailwind.config.ts       # Tailwind CSS design system tokens
│   │
│   ├── api/                         # Go REST API Server
│   │   ├── cmd/
│   │   │   └── api/
│   │   │       └── main.go          # REST API server entrypoint
│   │   ├── internal/
│   │   │   ├── handlers/            # HTTP request handlers
│   │   │   │   ├── verify_handler.go    # POST /api/v1/verify
│   │   │   │   ├── job_handler.go       # POST /api/v1/jobs/upload-url, /jobs/start
│   │   │   │   ├── key_handler.go       # POST /api/v1/keys, DELETE /keys/:id
│   │   │   │   ├── domain_handler.go    # GET /api/v1/domains/:domain/health
│   │   │   │   ├── webhook_handler.go   # CRUD endpoints for webhook endpoints
│   │   │   │   └── health_handler.go    # GET /healthz, /readyz
│   │   │   ├── middleware/          # HTTP middlewares
│   │   │   │   ├── auth.go          # Supabase JWT token validation
│   │   │   │   ├── apikey.go        # SHA-256 API key hashing & quota lookup
│   │   │   │   ├── ratelimit.go     # Redis token-bucket per-client limiter
│   │   │   │   ├── audit.go         # Structured audit log capture to CloudWatch
│   │   │   │   └── cors.go          # Strict whitelist CORS
│   │   │   ├── service/             # Business logic layer
│   │   │   │   ├── verify_service.go
│   │   │   │   ├── job_service.go
│   │   │   │   ├── credit_service.go
│   │   │   │   └── storage_service.go
│   │   │   └── repository/          # PostgreSQL database access (pgx)
│   │   │       ├── user_repo.go
│   │   │       ├── key_repo.go
│   │   │       ├── job_repo.go
│   │   │       └── credit_repo.go
│   │   └── Dockerfile               # Production multi-stage Docker build for API
│   │
│   └── worker/                      # Go Verification Worker Daemon
│       ├── cmd/
│       │   └── worker/
│       │       └── main.go          # Background worker entrypoint
│       ├── internal/
│       │   ├── consumer/            # Redis Queue consumer & stream processor
│       │   │   ├── dispatcher.go    # Reads Redis stream, groups jobs, schedules batches
│       │   │   ├── batch_runner.go  # Streams CSV from S3, verifies, streams results
│       │   │   └── recovery.go      # Reclaims stalled/orphaned jobs via XAUTOCLAIM
│       │   └── exporter/            # CSV/XLSX builder & S3 multipart stream uploader
│       └── Dockerfile               # Production multi-stage Docker build for Worker
│
├── packages/
│   ├── engine/                      # Core Verification Engine (Shared Go package)
│   │   ├── syntax/                  # RFC 5322 syntax and regex validator
│   │   ├── dns/                     # DNS resolver, MX prioritization, SPF/DMARC lookup
│   │   ├── disposable/              # Fast in-memory disposable & burner domain sets
│   │   ├── role/                    # Role-based prefix classifier (admin, sales, etc.)
│   │   ├── smtp/                    # Controlled Port 25 SMTP state machine
│   │   │   ├── client.go            # RFC 5321 handshake (EHLO, MAIL FROM, RCPT TO)
│   │   │   ├── pool.go              # Per-domain concurrency & rate throttler
│   │   │   ├── catchall.go          # Randomized probe detector
│   │   │   └── responses.go         # RFC 3463 enhanced status code parser
│   │   ├── risk/                    # Multi-factor score calculator (0-100) & reason assigner
│   │   └── engine.go                # Master orchestrator combining all sub-checks
│   │
│   └── shared/                      # Shared Go models, types & utilities
│       ├── models/                  # Common structs (VerificationResult, Job, User)
│       ├── telemetry/               # CloudWatch logger & metric emitter
│       └── errors/                  # Standard domain error definitions
│
├── supabase/                        # Supabase PostgreSQL Configuration
│   ├── migrations/                  # Versioned SQL migrations
│   │   ├── 00001_create_users_and_profiles.sql
│   │   ├── 00002_create_api_keys.sql
│   │   ├── 00003_create_credits_ledger.sql
│   │   ├── 00004_create_verification_jobs.sql
│   │   ├── 00005_create_verification_records.sql
│   │   ├── 00006_create_domain_intelligence.sql
│   │   ├── 00007_create_audit_logs.sql
│   │   └── 00008_create_webhooks.sql
│   └── seed.sql                     # Seed data for local tests and development
│
├── deploy/                          # Infrastructure & Deployment Assets
│   ├── docker/                      # Local and staging compose files
│   │   └── docker-compose.yml       # Spins up Go API, Worker, Redis, Mock S3
│   ├── systemd/                     # Production EC2 systemd service units
│   │   ├── email-verifier-api.service
│   │   └── email-verifier-worker.service
│   └── cloudwatch/                  # CloudWatch agent configs and alarm definitions
│       └── cloudwatch-config.json
│
├── .gsd/                            # GSD (Get Shit Done) Task Tracking Workspace
│   └── tasks/                       # Modular task breakdown & execution logs
│
├── docs/                            # Deep Architectural & Operational Guides
│   ├── ARCHITECTURE.md              # System design, data flows & failure matrices
│   ├── PROJECT_STRUCTURE.md         # Monorepo directory map (this document)
│   └── TECH_DECISIONS.md            # Architectural Decision Records (ADRs)
│
├── .env.example                     # Root environment variable template
├── go.mod                           # Go workspace module
├── go.sum                           # Go dependency checksums
├── README.md                        # Project landing documentation & quickstart
└── AGENTS.md                        # Autonomous Senior Developer operational rules
```

---

## 2. Component Dependency & Boundary Rules

To prevent spaghetti dependencies and preserve tight security boundaries, code within this repository must adhere to the following strict isolation rules:

1. **Frontend (`apps/web`) Boundary:**
   - **Allowed:** Call the Go REST API over HTTPS using client-side tokens. Connect to Supabase Auth using the **Public Anon Key only**.
   - **Forbidden:** Never import Go packages, never connect directly to Redis or PostgreSQL, never hold AWS access keys, never access the Supabase `SERVICE_ROLE_KEY`.
2. **API (`apps/api`) Boundary:**
   - **Allowed:** Read/write Supabase PostgreSQL, generate S3 presigned URLs, enqueue jobs into Redis, run synchronous single verification via `packages/engine`.
   - **Forbidden:** Never process large CSV files in memory or run background loops for bulk jobs. Bulk jobs must be handed off to Redis.
3. **Worker (`apps/worker`) Boundary:**
   - **Allowed:** Consume jobs from Redis, download/stream input CSVs from S3, stream verified CSVs back to S3, call `packages/engine`, update job status in PostgreSQL.
   - **Forbidden:** Never bind to public HTTP ports. Worker runs exclusively as an internal background process.
4. **Engine (`packages/engine`) Boundary:**
   - **Allowed:** Execute pure email verification logic (DNS, SMTP socket communication, syntax regex, scoring).
   - **Forbidden:** Never import HTTP frameworks, never talk directly to Supabase or Redis. The engine must remain a pure, stateless library.
5. **Storage (`AWS S3`) Boundary:**
   - All client uploads and downloads bypass API servers entirely via **Presigned S3 URLs**, keeping API server bandwidth and memory usage minimal.
