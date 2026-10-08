# ☁️ AWS EC2 Production Deployment & Operations Guide

**Application:** Email Verifier Pro  
**Target Platform:** AWS EC2 Linux (Ubuntu 22.04 / 24.04 LTS or Amazon Linux 2023)  
**Architecture:** Containerized Multi-Service (Go API + Go Background Daemon + Redis Stream Queue + Nginx Reverse Proxy + Supabase DB + AWS S3 + AWS CloudWatch)  

---

## 1. Architecture Overview

```
                          Internet (HTTPS / Port 443)
                                      │
                                      ▼
                        ┌───────────────────────────┐
                        │   AWS Security Group      │
                        │   • Inbound: 80, 443 (Pub)│
                        │   • Inbound: 22 (Admin IP)│
                        │   • Outbound: 25 (SMTP MX)│
                        │   • Outbound: 443 (HTTPS) │
                        └─────────────┬─────────────┘
                                      │
                                      ▼
                        ┌───────────────────────────┐
                        │ Nginx Reverse Proxy (Host)│
                        │ • Automated TLS (Certbot) │
                        │ • Rate Limiting (30 req/s)│
                        │ • Security Headers (HSTS) │
                        └──────┬─────────────┬──────┘
                               │             │
                    Proxy Pass │ 127.0.0.1   │ Proxy Pass 127.0.0.1
                    :8080      ▼             ▼ :3000
                ┌──────────────────┐    ┌──────────────────┐
                │ Go REST API      │    │ Next.js Frontend │
                │ (Container)      │    │ (Container)      │
                │ Non-root UID 1001│    │ Non-root UID 1001│
                └────────┬─────────┘    └──────────────────┘
                         │
        Redis Stream     │ Read/Write Jobs
                         ▼
                ┌──────────────────┐
                │ Redis 7.2-Alpine │
                │ (Internal Net)   │
                └────────┬─────────┘
                         │ Consumer Group Stream
                         ▼
                ┌──────────────────┐
                │ Go Worker Daemon │
                │ (Container)      │
                │ Concurrency: 8   │
                └────────┬─────────┘
                         │
      ┌──────────────────┼──────────────────┐
      ▼                  ▼                  ▼
┌──────────────┐  ┌──────────────┐  ┌──────────────┐
│ Supabase     │  │ AWS S3       │  │ CloudWatch   │
│ PostgreSQL   │  │ Bulk CSV     │  │ Logs & Stats │
│ (Port 5432)  │  │ (SigV4 Auth) │  │ (/aws/ec2/..)│
└──────────────┘  └──────────────┘  └──────────────┘
```

---

## 2. Infrastructure Requirements & Sizing

### 2.1 EC2 Instance Recommendations
| Workload Scale | Recommended Instance | vCPUs | RAM | Storage |
|---|---|---|---|---|
| **Starter / Testing** | `t4g.small` or `t3.small` | 2 | 2 GB | 30 GB gp3 |
| **Production (Standard)** | `t4g.medium` or `t3.medium` | 2 | 4 GB | 50 GB gp3 |
| **High Throughput Bulk** | `c6g.large` or `c6i.large` | 2–4 | 4–8 GB | 100 GB gp3 (IOPS 3000) |

> ⚠️ **CRITICAL AWS Requirement for SMTP Port 25:**  
> By default, AWS throttles/blocks outbound traffic on **Port 25** from EC2 instances to prevent spam.  
> You **MUST submit an AWS Support Request** ("Request to Remove Email Sending Limitations / Port 25 restriction") for your AWS account and EC2 Elastic IP before live SMTP mailbox probing will succeed.

---

## 3. AWS Security Groups Configuration

Configure an AWS EC2 Security Group (`sg-email-verifier-pro`) with strict least-privilege exposure:

### 3.1 Inbound Rules
| Type | Protocol | Port Range | Source | Description |
|---|---|---|---|---|
| **HTTPS** | TCP | `443` | `0.0.0.0/0` & `::/0` | Public Web & API traffic |
| **HTTP** | TCP | `80` | `0.0.0.0/0` & `::/0` | Let's Encrypt verification & HTTPS redirect |
| **SSH** | TCP | `22` | `YOUR_STATIC_IP/32` | Administrative SSH access only (Never 0.0.0.0/0) |

> 🔒 **Zero Public Exposure for Databases:**  
> • PostgreSQL (`5432`) and Redis (`6379`) **MUST NEVER** be present in inbound rules.  
> • Redis runs inside Docker bound strictly to the private internal bridge network (`127.0.0.1` / Docker virtual network).

### 3.2 Outbound Rules
| Type | Protocol | Port Range | Destination | Description |
|---|---|---|---|---|
| **SMTP** | TCP | `25` | `0.0.0.0/0` | Outbound Mailbox probing to MX servers |
| **HTTPS** | TCP | `443` | `0.0.0.0/0` | Supabase API, AWS S3 API, CloudWatch API |
| **DNS** | UDP/TCP | `53` | `0.0.0.0/0` | Real-time DNS, MX, SPF, DMARC lookups |
| **PostgreSQL**| TCP | `5432`| Supabase Host IP | Database migrations and queries |

---

## 4. Least-Privilege IAM Instance Role

Attach an **EC2 IAM Role** to the instance instead of embedding long-lived AWS Access Keys.

Policy Definition: [`infrastructure/aws/iam-policy-least-privilege.json`](file:///c:/Users/JAY/OneDrive/Pictures/Desktop/email-verifier-pro/infrastructure/aws/iam-policy-least-privilege.json)

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "S3BucketLevelAccess",
      "Effect": "Allow",
      "Action": ["s3:ListBucket", "s3:GetBucketLocation"],
      "Resource": "arn:aws:s3:::email-verifier-pro-prod-storage"
    },
    {
      "Sid": "S3ObjectLevelAccess",
      "Effect": "Allow",
      "Action": [
        "s3:GetObject",
        "s3:PutObject",
        "s3:DeleteObject",
        "s3:AbortMultipartUpload"
      ],
      "Resource": "arn:aws:s3:::email-verifier-pro-prod-storage/*"
    },
    {
      "Sid": "CloudWatchLogsAccess",
      "Effect": "Allow",
      "Action": [
        "logs:CreateLogGroup",
        "logs:CreateLogStream",
        "logs:PutLogEvents",
        "logs:DescribeLogStreams",
        "logs:DescribeLogGroups"
      ],
      "Resource": "arn:aws:logs:*:*:log-group:/aws/ec2/email-verifier-pro/*"
    },
    {
      "Sid": "CloudWatchMetricsAccess",
      "Effect": "Allow",
      "Action": ["cloudwatch:PutMetricData"],
      "Resource": "*",
      "Condition": {
        "StringEquals": {
          "cloudwatch:namespace": "EmailVerifierPro/EC2"
        }
      }
    }
  ]
}
```

---

## 5. Step-by-Step EC2 Provisioning & Bootstrap

### Step 1: Launch EC2 Instance with User-Data
In AWS EC2 Console:
1. Launch an Ubuntu 22.04 or 24.04 LTS instance.
2. Attach the IAM Role created in Section 4.
3. Attach the Security Group created in Section 3.
4. Under **Advanced Details -> User Data**, paste the contents of [`infrastructure/aws/ec2-user-data.sh`](file:///c:/Users/JAY/OneDrive/Pictures/Desktop/email-verifier-pro/infrastructure/aws/ec2-user-data.sh).
5. Launch and assign an **Elastic IP**.

### Step 2: Configure DNS A Records
In Route 53 or your DNS provider, create A records pointing to your Elastic IP:
- `api.emailverifierpro.com` $\rightarrow$ `YOUR_ELASTIC_IP`
- `app.emailverifierpro.com` $\rightarrow$ `YOUR_ELASTIC_IP`

### Step 3: Obtain SSL Certificates (Certbot)
SSH into your instance:
```bash
ssh -i your-key.pem ubuntu@YOUR_ELASTIC_IP

# Obtain certificates via Let's Encrypt
sudo certbot certonly --standalone -d api.emailverifierpro.com -d app.emailverifierpro.com
```

### Step 4: Clone Codebase & Configure Environment
```bash
sudo git clone https://github.com/your-org/email-verifier-pro.git /opt/email-verifier-pro
sudo chown -R ubuntu:ubuntu /opt/email-verifier-pro
cd /opt/email-verifier-pro/infrastructure/docker

# Copy environment template
cp .env.production.example .env.production
chmod 600 .env.production

# Edit production credentials
nano .env.production
```

### Step 5: Configure Nginx Reverse Proxy
```bash
sudo cp /opt/email-verifier-pro/infrastructure/aws/nginx-ec2.conf /etc/nginx/sites-available/email-verifier-pro.conf
sudo ln -sf /etc/nginx/sites-available/email-verifier-pro.conf /etc/nginx/sites-enabled/
sudo rm -f /etc/nginx/sites-enabled/default
sudo nginx -t && sudo systemctl reload nginx
```

---

## 6. Zero-Downtime Deployment Protocol

Execute the automated deployment script on EC2:
```bash
cd /opt/email-verifier-pro/infrastructure/aws
chmod +x deploy.sh rollback.sh
./deploy.sh
```

### What `deploy.sh` Does Automatically:
1. **Backs up** existing container image tags (`:latest` $\rightarrow$ `:previous`).
2. **Builds** clean, multi-stage, non-root production images with zero cache.
3. **Spins up** Redis and new API/Worker containers.
4. **Verifies** application health via `http://127.0.0.1:8080/health` up to 15 attempts.
5. **Auto-Rolls Back** immediately if the health check fails.
6. **Syncs** CloudWatch Agent configurations.

---

## 7. Amazon CloudWatch Observability & Monitoring

The unified agent automatically streams:

### 7.1 Log Groups
- `/aws/ec2/email-verifier-pro/api` $\rightarrow$ Go API request logs & errors.
- `/aws/ec2/email-verifier-pro/worker` $\rightarrow$ Background worker queue execution & pipeline diagnostics.
- `/aws/ec2/email-verifier-pro/nginx-access` $\rightarrow$ HTTP request latency and client IPs.
- `/aws/ec2/email-verifier-pro/nginx-error` $\rightarrow$ Upstream drops and SSL handshake alerts.

### 7.2 Recommended CloudWatch Alarms
| Metric Alarm | Threshold | Action |
|---|---|---|
| **High API Error Rate (5xx)** | $> 5\%$ over 5 minutes | SNS Alert to PagerDuty/Slack |
| **High CPU Utilization** | $> 80\%$ for 10 minutes | SNS Alert / Auto-scaling trigger |
| **High Memory Usage** | $> 85\%$ for 5 minutes | SNS Alert |
| **Redis Dead-Letter Spikes** | $> 10$ jobs in 15 minutes | Engineering Notification |

---

## 8. Emergency Rollback Protocol

If an unexpected runtime regression occurs in production:

```bash
cd /opt/email-verifier-pro/infrastructure/aws
./rollback.sh
```

### What `rollback.sh` Does:
1. Re-tags `:previous` stable Docker images to `:latest`.
2. Restarts API and Worker containers instantly using the pre-tested stable build without rebuilding.
3. Probes the `/health` endpoint to verify service restoration.

---

## 9. Disaster Recovery & Maintenance Runbook

### Routine Updates
```bash
cd /opt/email-verifier-pro
git pull origin main
./infrastructure/aws/deploy.sh
```

### Inspect Live Container Logs
```bash
cd /opt/email-verifier-pro/infrastructure/docker

# View API logs
docker compose -f docker-compose.prod.yml logs -f api

# View Worker queue logs
docker compose -f docker-compose.prod.yml logs -f worker
```

### SSL Certificate Auto-Renewal Check
Let's Encrypt certificates renew automatically via systemd timer. Test renewal manually:
```bash
sudo certbot renew --dry-run
```
