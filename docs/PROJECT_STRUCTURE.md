# Project Structure Specification

## 1. Monorepo Organization Overview

The platform uses a clean, decoupled monorepo pattern that organizes components across seven primary directories:

```
email-verifier-pro/
├── /frontend                        # Next.js 14+ Frontend (TypeScript, Tailwind CSS)
│   ├── app/                         # App Router pages and layout shells
│   │   ├── (auth)/                  # Login, register, auth callback
│   │   ├── (dashboard)/             # Protected SaaS dashboard
│   │   │   ├── verify/              # Single email verification view
│   │   │   ├── bulk/                # Bulk CSV/XLSX file upload & progress tracker
│   │   │   ├── domains/             # Domain intelligence & health explorer
│   │   │   ├── campaigns/           # Campaign pre-flight deliverability simulator
│   │   │   ├── api-keys/            # API key generation, hashing & permission scopes
│   │   │   ├── billing/             # Credit balance, top-up & usage analytics
│   │   │   ├── webhooks/            # Webhook endpoint manager & delivery logs
│   │   │   └── audit-logs/          # Security & activity audit logs
│   │   ├── layout.tsx               # Root layout shell & theme provider
│   │   └── page.tsx                 # Landing / marketing page
│   ├── components/                  # Modular React components
│   │   ├── ui/                      # Base design system tokens (buttons, dialogs, inputs)
│   │   ├── verifier/                # Verification result cards, badges, score gauge
│   │   ├── bulk/                    # Drag-and-drop CSV uploader, column mapper
│   │   └── layout/                  # Sidebar navigation, top header, user menu
│   ├── lib/                         # Frontend client utilities & Supabase client
│   ├── public/                      # Static assets & favicons
│   ├── package.json                 # Next.js frontend package definition
│   ├── tsconfig.json                # Strict TypeScript configuration
│   └── tailwind.config.ts           # Tailwind CSS design system tokens
│
├── /backend                         # Go REST API Server
│   ├── cmd/
│   │   └── api/
│   │       └── main.go              # REST API server entrypoint
│   ├── internal/
│   │   ├── handlers/                # HTTP route handlers (single verify, jobs, keys, health)
│   │   ├── middleware/              # Auth (JWT), API key (SHA-256), rate limiting, CORS
│   │   ├── service/                 # Business logic orchestration
│   │   └── repository/              # PostgreSQL data access layer (pgx)
│   ├── go.mod                       # Go module definition
│   └── go.sum                       # Go dependency checksums
│
├── /worker                          # Go Verification Worker Daemon
│   ├── cmd/
│   │   └── worker/
│   │       └── main.go              # Background worker entrypoint
│   ├── internal/
│   │   ├── consumer/                # Redis Stream consumer & job dispatcher
│   │   ├── engine/                  # Core Verification Engine (DNS, SMTP, syntax, scoring)
│   │   │   ├── syntax/              # RFC 5322 syntax validation
│   │   │   ├── dns/                 # DNS MX, SPF, DMARC resolver
│   │   │   ├── disposable/          # Disposable & burner domain blocklists
│   │   │   ├── role/                # Role-based prefix classifier
│   │   │   ├── smtp/                # Controlled Port 25 SMTP state machine & catch-all probe
│   │   │   └── risk/                # Deliverability score calculator (0-100)
│   │   └── storage/                 # AWS S3 CSV streaming parser & result exporter
│   ├── go.mod                       # Go worker module definition
│   └── go.sum                       # Go worker dependency checksums
│
├── /database                        # Supabase PostgreSQL Configuration
│   ├── migrations/                  # Versioned SQL migrations (RLS, indexes, triggers)
│   │   ├── 00001_create_users_and_profiles.sql
│   │   ├── 00002_create_api_keys.sql
│   │   ├── 00003_create_credits_ledger.sql
│   │   ├── 00004_create_verification_jobs.sql
│   │   ├── 00005_create_verification_records.sql
│   │   ├── 00006_create_domain_intelligence.sql
│   │   ├── 00007_create_audit_logs.sql
│   │   └── 00008_create_webhooks.sql
│   └── schema.sql                   # Master unified schema snapshot
│
├── /infrastructure                  # Deployment & Container Assets
│   ├── docker/                      # Multi-stage Dockerfiles and Docker Compose
│   │   ├── Dockerfile.api           # Go API container definition
│   │   ├── Dockerfile.worker        # Go Worker container definition
│   │   └── docker-compose.yml       # Local development cluster
│   ├── systemd/                     # Production EC2 systemd service units
│   └── cloudwatch/                  # CloudWatch agent and alarm templates
│
├── /scripts                         # Dev, Testing & Deployment Automation
│   ├── setup.bat                    # Setup local dev environment
│   ├── test.bat                     # Run automated tests across services
│   └── build.bat                    # Run production builds across services
│
├── /docs                            # Deep Architectural & Operational Specs
│   ├── ARCHITECTURE.md              # System design, data flows & failure matrices
│   ├── PROJECT_STRUCTURE.md         # Monorepo directory map (this document)
│   └── TECH_DECISIONS.md            # Architectural Decision Records (ADRs)
│
├── .env.example                     # Root environment variable template
├── .gitignore                       # Production gitignore
├── README.md                        # Master project README
└── AGENTS.md                        # Autonomous Senior Developer operational rules
```

---

## 2. Component Dependency & Boundary Rules

1. **Frontend (`/frontend`) Boundary:**
   - **Allowed:** Call the Go REST API over HTTPS using client-side tokens. Connect to Supabase Auth using the **Public Anon Key only**.
   - **Forbidden:** Never import Go packages, never connect directly to Redis or PostgreSQL, never hold AWS access keys, never access the Supabase `SERVICE_ROLE_KEY`.
2. **Backend (`/backend`) Boundary:**
   - **Allowed:** Read/write Supabase PostgreSQL, generate S3 presigned URLs, enqueue jobs into Redis, run synchronous single verification.
   - **Forbidden:** Never process large CSV files in memory or run background loops for bulk jobs. Bulk jobs must be handed off to Redis.
3. **Worker (`/worker`) Boundary:**
   - **Allowed:** Consume jobs from Redis, download/stream input CSVs from S3, stream verified CSVs back to S3, call verification engine, update job status in PostgreSQL.
   - **Forbidden:** Never bind to public HTTP ports. Worker runs exclusively as an internal background process.
4. **Storage (`AWS S3`) Boundary:**
   - All client uploads and downloads bypass API servers entirely via **Presigned S3 URLs**, keeping API server bandwidth and memory usage minimal.
