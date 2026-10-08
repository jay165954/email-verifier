# Phase 15: S3 Storage Implementation

## Objective
Implement a secure, production-grade S3 storage engine for Email Verifier Pro with zero credential leakage, server-side uploads, presigned download URLs, strict MIME and file size enforcement, safe filename sanitization, lifecycle/retention policy rules, and private bucket isolation.

## Storage Flow & Architecture
```
User / API Request (POST /api/v1/bulk/verify)
   ↓
File Size & MIME Sniffing Validation (text/csv, <= 50MB)
   ↓
Safe Filename Sanitization (UUID-prefix, path traversal prevention, strict charset)
   ↓
Server-Side S3 Upload (uploads/{user_id}/{job_id}/{safe_filename})
   [Private Bucket, Encrypted Server-Side AES-256, No Public Access]
   ↓
Bulk Verification Job Queued (S3 Key recorded in job metadata)
   ↓
Workers Process Job & Generate Results CSV
   ↓
Server-Side S3 Upload for Processed CSV (processed/{user_id}/{job_id}/results.csv)
   ↓
Download Request (GET /api/v1/bulk/jobs/{id}/download)
   ↓
Generate Presigned S3 Download URL (TTL: 15 minutes, AWS SigV4 query authentication)
   [Direct S3 download with Content-Disposition attachment, credentials NEVER exposed]
```

## Requirements Checklist
- [x] Implement `storage.StorageService` interface in `backend/pkg/storage`:
  - `Upload(ctx, key, body, contentType, metadata)`
  - `Download(ctx, key)`
  - `GetPresignedDownloadURL(ctx, key, fileName, ttl)`
  - `Delete(ctx, key)`
  - `Exists(ctx, key)`
  - `GetLifecyclePolicy()`
- [x] AWS SigV4 (Signature Version 4) Signing Engine:
  - Canonical request generation, HMAC-SHA256 signing key derivation, Authorization header & query-param presigning
  - Compatible with AWS S3, Cloudflare R2, MinIO, and LocalStack
- [x] Safe Filename Sanitizer:
  - Strip directory traversal sequences (`../`, `..\`, control chars)
  - Enforce alphanumeric, dots, underscores, dashes
  - Append collision-resistant UUID prefixes
- [x] MIME & Size Validator:
  - Sniff initial bytes (`http.DetectContentType`) + magic byte executable detection
  - Reject non-CSV / binary / executable content
  - Enforce configurable max file size (50MB default)
- [x] Retention & Lifecycle Configuration:
  - Retention rules: auto-expire uploaded source CSVs after 14 days
  - Retention rules: auto-expire processed results after 30 days
  - Retention rules: auto-expire temporary exports after 7 days
  - Retention rules: abort incomplete multipart uploads after 1 day
- [x] Mock S3 Storage Client for unit & integration testing:
  - In-memory object store with presigned URL simulation, validation, and error injection
- [x] Integrate S3 Storage with `BulkVerificationService` and `BulkUploadHandler`:
  - Upload raw CSV on job creation (`CreateBulkJobWithSource`)
  - Upload processed results CSV on job completion / download (`DownloadResultsCSV`)
  - Return presigned download URL on GET `/api/v1/bulk/jobs/{id}/download` (with `?presigned=true` and `?redirect=true`)
  - Dedicated endpoint: GET `/api/v1/bulk/jobs/{id}/presigned-download`
- [x] Documentation:
  - `docs/S3_BUCKET_CONFIGURATION.md` detailing AWS S3 private bucket policy, Block Public Access, server-side encryption (SSE-S3/KMS), and lifecycle rules
- [x] Comprehensive Unit & Integration Tests:
  - Safe filename sanitization
  - MIME validation & size limits
  - SigV4 canonicalization & presigning
  - Upload, download, presigned URL flow
  - Mock S3 storage operations
  - API handler integration tests
- [x] Full regression check (`go test ./...` and `go build ./...`)
