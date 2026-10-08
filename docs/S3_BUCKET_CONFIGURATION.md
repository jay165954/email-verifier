# S3 Object Storage Configuration & Architecture Guide

This document specifies the architecture, security policies, bucket configuration, lifecycle rules, and IAM policies for Email Verifier Pro's S3-compatible object storage.

---

## 1. Architecture & Design Principles

Email Verifier Pro utilizes S3-compatible object storage for storing raw uploaded CSV files, processed verification results, and customized exports.

```
                    +-----------------------------+
                    |           Client            |
                    | (Web Browser / Dashboard)   |
                    +--------------+--------------+
                                   |
         1. Multipart CSV Upload   | 4. Download Request
         (Server-Side Proxy)       | (GET /jobs/{id}/presigned-download)
                                   v
                    +--------------+--------------+
                    |    Backend API / Worker     |
                    |  - MIME Sniffing            |
                    |  - File Size Capping (50MB) |
                    |  - Filename Sanitization    |
                    |  - AWS SigV4 Signer         |
                    +-------+--------------+------+
                            |              |
      2. Server-Side AES256 |              | 5. Return Presigned URL
         PutObject          |              |    (15 min TTL, attachment)
                            v              |
               +------------+----+         v
               | Private S3      |<--------+
               | - Zero Public   | 6. Direct Authenticated
               |   Access        |    Download (TLS 1.3)
               | - SSE-S3 AES256 |
               +-----------------+
```

### Core Security Invariants
1. **100% Private Bucket**: Public read, write, list, and ACL permissions are strictly blocked at the AWS account and bucket levels.
2. **Server-Side Uploads**: Clients never upload directly to S3. All uploads pass through the backend where file size, MIME type, and magic bytes are validated before storage.
3. **Presigned Download URLs Only**: Result files are downloaded using time-limited (15-minute default) AWS SigV4 presigned URLs with forced `Content-Disposition: attachment`.
4. **Zero Credential Exposure**: `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` exist exclusively on the server runtime. They are never transmitted to the browser or logged.
5. **Never Expose Permanent S3 URLs**: All download endpoints generate short-lived, HMAC-SHA256 signed query URLs. Permanent bucket URLs are never returned.
6. **Multi-Tenant Key Partitioning**: Objects are strictly partitioned by tenant ID:
   - Uploads: `uploads/{userID}/{jobID}/{safeFilename}`
   - Processed: `processed/{userID}/{jobID}/verified_{safeFilename}`
   - Exports: `exports/{userID}/{exportID}/{safeFilename}`

---

## 2. Bucket Creation & "Block Public Access"

### AWS CLI Creation
```bash
# 1. Create S3 Bucket (choose your production region, e.g., us-east-1)
aws s3api create-bucket \
    --bucket email-verifier-pro-storage \
    --region us-east-1

# 2. Enable S3 Block Public Access (All 4 settings ON)
aws s3api put-public-access-block \
    --bucket email-verifier-pro-storage \
    --public-access-block-configuration '{
        "BlockPublicAcls": true,
        "IgnorePublicAcls": true,
        "BlockPublicPolicy": true,
        "RestrictPublicBuckets": true
    }'
```

### AWS Console Verification
Navigate to **Amazon S3 $\rightarrow$ Buckets $\rightarrow$ [your-bucket] $\rightarrow$ Permissions**:
- [x] **Block all public access**: **On**
  - Block public access to buckets and objects granted through *new* access control lists (ACLs): **On**
  - Block public access to buckets and objects granted through *any* access control lists (ACLs): **On**
  - Block public access to buckets and objects granted through *new* public bucket or access point policies: **On**
  - Block public and cross-account access to buckets and objects through *any* public bucket or access point policies: **On**

---

## 3. Server-Side Encryption (SSE)

All objects must be encrypted at rest using either SSE-S3 (AES-256) or AWS KMS.

```bash
# Enable default AES-256 encryption on the bucket
aws s3api put-bucket-encryption \
    --bucket email-verifier-pro-storage \
    --server-side-encryption-configuration '{
        "Rules": [
            {
                "ApplyServerSideEncryptionByDefault": {
                    "SSEAlgorithm": "AES256"
                },
                "BucketKeyEnabled": true
            }
        ]
    }'
```

---

## 4. Bucket Policy (HTTPS & Encryption Enforcement)

Apply this bucket policy to enforce TLS in transit and reject any unencrypted uploads:

```json
{
    "Version": "2012-10-17",
    "Statement": [
        {
            "Sid": "EnforceHTTPSOnly",
            "Effect": "Deny",
            "Principal": "*",
            "Action": "s3:*",
            "Resource": [
                "arn:aws:s3:::email-verifier-pro-storage",
                "arn:aws:s3:::email-verifier-pro-storage/*"
            ],
            "Condition": {
                "Bool": {
                    "aws:SecureTransport": "false"
                }
            }
        },
        {
            "Sid": "EnforceServerSideEncryption",
            "Effect": "Deny",
            "Principal": "*",
            "Action": "s3:PutObject",
            "Resource": "arn:aws:s3:::email-verifier-pro-storage/*",
            "Condition": {
                "StringNotEquals": {
                    "s3:x-amz-server-side-encryption": "AES256"
                }
            }
        }
    ]
}
```

Apply via CLI:
```bash
aws s3api put-bucket-policy \
    --bucket email-verifier-pro-storage \
    --policy file://bucket-policy.json
```

---

## 5. Lifecycle Rules & Retention Policy

To comply with data privacy policies (GDPR/CCPA) and eliminate unnecessary storage costs, automatic lifecycle rules are configured:

| Prefix | Content | Retention | Action |
| :--- | :--- | :--- | :--- |
| `uploads/` | Original customer CSV uploads | **14 Days** | Permanent Expiration |
| `processed/` | Verified output CSV results | **30 Days** | Permanent Expiration |
| `exports/` | Filtered download exports | **7 Days** | Permanent Expiration |
| `*` (Global) | Incomplete multipart uploads | **1 Day** | Abort Multipart Upload |

### Lifecycle Policy JSON (`lifecycle.json`)
```json
{
    "Rules": [
        {
            "ID": "expire-raw-uploads-14d",
            "Filter": {
                "Prefix": "uploads/"
            },
            "Status": "Enabled",
            "Expiration": {
                "Days": 14
            },
            "AbortIncompleteMultipartUpload": {
                "DaysAfterInitiation": 1
            }
        },
        {
            "ID": "expire-processed-results-30d",
            "Filter": {
                "Prefix": "processed/"
            },
            "Status": "Enabled",
            "Expiration": {
                "Days": 30
            },
            "AbortIncompleteMultipartUpload": {
                "DaysAfterInitiation": 1
            }
        },
        {
            "ID": "expire-temporary-exports-7d",
            "Filter": {
                "Prefix": "exports/"
            },
            "Status": "Enabled",
            "Expiration": {
                "Days": 7
            },
            "AbortIncompleteMultipartUpload": {
                "DaysAfterInitiation": 1
            }
        }
    ]
}
```

Apply via CLI:
```bash
aws s3api put-bucket-lifecycle-configuration \
    --bucket email-verifier-pro-storage \
    --lifecycle-configuration file://lifecycle.json
```

---

## 6. IAM Least-Privilege Policy

The backend service runs with a dedicated IAM user or IAM role (`EmailVerifierProBackendRole`). It is granted the minimum required permissions to read, write, and delete objects inside the bucket:

```json
{
    "Version": "2012-10-17",
    "Statement": [
        {
            "Sid": "BucketLevelAccess",
            "Effect": "Allow",
            "Action": [
                "s3:ListBucket",
                "s3:GetBucketLocation"
            ],
            "Resource": "arn:aws:s3:::email-verifier-pro-storage"
        },
        {
            "Sid": "ObjectLevelOperations",
            "Effect": "Allow",
            "Action": [
                "s3:PutObject",
                "s3:GetObject",
                "s3:DeleteObject",
                "s3:AbortMultipartUpload"
            ],
            "Resource": "arn:aws:s3:::email-verifier-pro-storage/*"
        }
    ]
}
```

> [!IMPORTANT]
> Never attach administrative policies like `AmazonS3FullAccess` to the application credentials.

---

## 7. Application Security & Validation Controls

The backend enforces validation before any byte reaches S3:

### 1. Safe Filename Sanitization (`storage.SanitizeFilename`)
- Replaces path traversal sequences (`../`, `..\`, `~/`, `/`, `\`).
- Strips ASCII control characters (`\x00` through `\x1f`).
- Enforces strict character allowlist: `[a-zA-Z0-9._-]`.
- Guarantees valid `.csv` extension.
- Caps maximum filename length to 200 characters.

### 2. MIME & Content Validation (`storage.ValidateAndBufferCSV`)
- Reads initial 512 bytes using `http.DetectContentType`.
- Scans for dangerous executable magic bytes:
  - Windows PE: `MZ`
  - Linux/Unix: `\x7fELF`
  - macOS Mach-O: `\xfe\xed\xfa\xce`, `\xfe\xed\xfa\xcf`, `\xcf\xfa\xed\xfe`
  - Java Class: `\xca\xfe\xba\xbe`
  - ZIP / JAR: `PK\x03\x04`
- Rejects HTML/Script injections (`<script>`, `<html>`).
- Rejects binary null-byte padding.

### 3. Strict File Size Caps
- Hard limit of **50 MB** (`DefaultMaxFileSize`).
- Streaming limit readers (`io.LimitReader`) prevent memory exhaustion attacks.

### 4. Presigned Download URLs (`storage.GeneratePresignedDownloadURL`)
- Generated with AWS Signature Version 4 (HMAC-SHA256).
- Signed query parameters include:
  - `X-Amz-Algorithm=AWS4-HMAC-SHA256`
  - `X-Amz-Credential=...`
  - `X-Amz-Date=...`
  - `X-Amz-Expires=900` (15 minutes)
  - `X-Amz-SignedHeaders=host`
  - `response-content-disposition=attachment; filename="verified_<safe_name>.csv"`
  - `response-content-type=text/csv; charset=utf-8`
  - `X-Amz-Signature=...`

---

## 8. Configuration Environment Variables

| Variable | Required | Default | Description |
| :--- | :--- | :--- | :--- |
| `S3_BUCKET` | Yes | `email-verifier-pro-storage` | Target private S3 bucket name |
| `S3_REGION` | Yes | `us-east-1` | AWS Region |
| `S3_ACCESS_KEY_ID` | Production | `""` | AWS IAM Access Key ID |
| `S3_SECRET_ACCESS_KEY` | Production | `""` | AWS IAM Secret Access Key |
| `S3_ENDPOINT` | Optional | `""` | Custom endpoint for MinIO, Cloudflare R2, or LocalStack |
| `S3_USE_SSL` | Optional | `true` | Set to `false` only for local unencrypted MinIO |
| `S3_FORCE_PATH_STYLE` | Optional | `false` | Set to `true` for MinIO / LocalStack |

### S3-Compatible Alternatives Setup

#### Cloudflare R2
```env
S3_BUCKET=email-verifier-storage
S3_REGION=auto
S3_ENDPOINT=https://<ACCOUNT_ID>.r2.cloudflarestorage.com
S3_ACCESS_KEY_ID=<R2_ACCESS_KEY_ID>
S3_SECRET_ACCESS_KEY=<R2_SECRET_ACCESS_KEY>
S3_USE_SSL=true
S3_FORCE_PATH_STYLE=false
```

#### MinIO (Local Development / Self-Hosted)
```env
S3_BUCKET=email-verifier-storage
S3_REGION=us-east-1
S3_ENDPOINT=http://localhost:9000
S3_ACCESS_KEY_ID=minioadmin
S3_SECRET_ACCESS_KEY=minioadmin
S3_USE_SSL=false
S3_FORCE_PATH_STYLE=true
```

#### In-Memory Mock Fallback
When running locally without `S3_ACCESS_KEY_ID` or `S3_SECRET_ACCESS_KEY` configured, the API and workers automatically fall back to `storage.NewMockStorageClient`, providing seamless zero-dependency developer testing without cloud credentials.
