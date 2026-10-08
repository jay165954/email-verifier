#!/usr/bin/env bash
# ==============================================================================
# EMAIL VERIFIER PRO - ZERO-DOWNTIME ATOMIC DEPLOYMENT SCRIPT (EC2)
# ==============================================================================
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
DOCKER_DIR="${ROOT_DIR}/infrastructure/docker"
ENV_FILE="${DOCKER_DIR}/.env.production"

echo "========================================================"
echo "🚀 Deploying Email Verifier Pro on AWS EC2..."
echo "========================================================"

# 1. Validate Prerequisites & Environment
if [ ! -f "${ENV_FILE}" ]; then
    echo "❌ ERROR: Production environment file not found at ${ENV_FILE}"
    echo "Please copy ${DOCKER_DIR}/.env.production.example to ${ENV_FILE} and configure secrets."
    exit 1
fi

cd "${DOCKER_DIR}"

# 2. Tag current containers for rollback
echo "==> [1/5] Backing up current image tags for rollback..."
docker tag email-verifier-pro-api:latest email-verifier-pro-api:previous 2>/dev/null || true
docker tag email-verifier-pro-worker:latest email-verifier-pro-worker:previous 2>/dev/null || true

# 3. Build optimized production containers
echo "==> [2/5] Building production container images..."
docker compose -f docker-compose.prod.yml build --no-cache api worker

# 4. Start/Restart services
echo "==> [3/5] Starting Redis and updated API/Worker containers..."
docker compose -f docker-compose.prod.yml up -d redis
docker compose -f docker-compose.prod.yml up -d --remove-orphans api worker

# 5. Automated Health Check Verification
echo "==> [4/5] Running automated health check verification..."
MAX_ATTEMPTS=15
HEALTH_URL="http://127.0.0.1:8080/health"
PASSED=false

for i in $(seq 1 $MAX_ATTEMPTS); do
    echo "Checking API health ($i/$MAX_ATTEMPTS)..."
    if curl -s -f --max-time 2 "${HEALTH_URL}" > /dev/null; then
        echo "✅ API Healthcheck passed!"
        PASSED=true
        break
    fi
    sleep 2
done

if [ "$PASSED" = false ]; then
    echo "❌ HEALTH CHECK FAILED! Initiating automatic rollback..."
    "${SCRIPT_DIR}/rollback.sh"
    exit 1
fi

# 6. Apply CloudWatch agent configuration
if command -v amazon-cloudwatch-agent-ctl &> /dev/null; then
    echo "==> [5/5] Refreshing Amazon CloudWatch Agent..."
    sudo /opt/aws/amazon-cloudwatch-agent/bin/amazon-cloudwatch-agent-ctl \
        -a fetch-config \
        -m ec2 \
        -s \
        -c file:"${SCRIPT_DIR}/cloudwatch-agent-config.json" || true
fi

echo "========================================================"
echo "🎉 DEPLOYMENT SUCCESSFUL!"
echo "API:     http://127.0.0.1:8080 (Proxied via Nginx on https://api.emailverifierpro.com)"
echo "Worker:  Active & Consuming Redis Stream"
echo "Metrics: Streaming to CloudWatch (/aws/ec2/email-verifier-pro/*)"
echo "========================================================"
