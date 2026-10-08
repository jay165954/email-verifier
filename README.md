# Email Verifier Pro 🛡️

**Enterprise Email Verification & Email Intelligence SaaS Platform**

A production-grade, distributed email verification and domain deliverability platform built with Next.js, Go (Golang), Supabase PostgreSQL, Redis Streams, and AWS (S3 & CloudWatch).

---

## 🏛️ Monorepo Architecture

```
email-verifier-pro/
├── frontend/               # Next.js 14+ Frontend (TypeScript, Tailwind CSS, Vercel-ready)
├── backend/                # Go REST API Server (AWS EC2 deployment)
├── worker/                 # Go Verification Background Daemon (Redis stream consumer)
├── database/               # Supabase PostgreSQL migrations & schemas
├── docs/                   # Architecture, system boundaries, and technical decisions
├── infrastructure/         # Docker Compose, Dockerfiles, and deployment assets
└── scripts/                # Development, build, and testing automation
```

---

## 🚀 Key Features

1. **RFC 5322 Syntax & Grammar Validation**
2. **Real-Time DNS & MX Record Lookup**
3. **50,000+ Disposable & Burner Domain Blocklist**
4. **Role-Based Account Detection** (`admin@`, `support@`, `sales@`)
5. **Controlled Port 25 SMTP Mailbox Ping** (RFC 5321 with per-domain concurrency caps)
6. **Catch-All Domain Probing** (Randomized mailbox test)
7. **Deliverability Health Scoring (0–100%)**
8. **Explicit `UNKNOWN` and `RISKY` States** (Zero false claims of 100% accuracy or zero bounce)
9. **High-Throughput Bulk CSV/XLSX Processing** via direct AWS S3 presigned streaming
10. **Redis Stream Queue & Automatic Worker Recovery**
11. **Cryptographically Hashed API Keys (SHA-256)**
12. **Transactional Supabase Credit Ledgers & Audit Logging**

---

## 🛠️ Quick Start

### 1. Prerequisites
- Node.js >= 18.x
- Go >= 1.22.x
- Docker & Docker Compose (optional for local Redis/database)

### 2. Environment Configuration
Copy `.env.example` to `.env` and fill in your development placeholders:
```bash
copy .env.example .env
```

### 3. Run Automated Tests
```cmd
scripts\test.bat
```

### 4. Build All Services
```cmd
scripts\build.bat
```

---

## 📚 Architectural Documentation

- [System Architecture Specification](file:///c:/Users/JAY/OneDrive/Pictures/Desktop/email-verifier-pro/docs/ARCHITECTURE.md)
- [Monorepo Project Structure](file:///c:/Users/JAY/OneDrive/Pictures/Desktop/email-verifier-pro/docs/PROJECT_STRUCTURE.md)
- [Technical Decisions & ADRs](file:///c:/Users/JAY/OneDrive/Pictures/Desktop/email-verifier-pro/docs/TECH_DECISIONS.md)

---

## 🔒 Security Principles
- Never expose server secrets (`SUPABASE_SERVICE_ROLE_KEY`, AWS credentials, Redis URLs) to client bundles.
- All bulk file ingestion flows bypass API server memory via short-lived S3 Presigned URLs.
- API keys are hashed with SHA-256 and never stored in plaintext.
- All CSV outputs are sanitized against formula injection (`=`, `+`, `-`, `@`).
