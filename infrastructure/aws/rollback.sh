#!/usr/bin/env bash
# ==============================================================================
# EMAIL VERIFIER PRO - EMERGENCY ROLLBACK SCRIPT (EC2)
# ==============================================================================
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
DOCKER_DIR="${ROOT_DIR}/infrastructure/docker"

echo "========================================================"
echo "⚠️  EXECUTING EMERGENCY ROLLBACK TO PREVIOUS STABLE BUILD"
echo "========================================================"

cd "${DOCKER_DIR}"

# Check if previous image tags exist
if ! docker image inspect email-verifier-pro-api:previous >/dev/null 2>&1; then
    echo "❌ No previous image tag found. Restarting current containers..."
    docker compose -f docker-compose.prod.yml restart
    exit 1
fi

echo "==> Re-tagging previous stable images to :latest..."
docker tag email-verifier-pro-api:previous email-verifier-pro-api:latest
docker tag email-verifier-pro-worker:previous email-verifier-pro-worker:latest

echo "==> Restarting services with previous stable images..."
docker compose -f docker-compose.prod.yml up -d --no-build api worker

echo "==> Verifying health after rollback..."
sleep 3
if curl -s -f --max-time 3 http://127.0.0.1:8080/health > /dev/null; then
    echo "✅ Rollback successful. System restored to healthy state."
else
    echo "❌ CRITICAL: Rollback healthcheck failed. Inspect logs: docker compose logs api"
    exit 1
fi
