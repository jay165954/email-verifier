#!/usr/bin/env bash
# ==============================================================================
# EMAIL VERIFIER PRO - AWS EC2 PRODUCTION BOOTSTRAP USER-DATA SCRIPT
# Target OS: Ubuntu 22.04 LTS / 24.04 LTS or Amazon Linux 2023
# ==============================================================================
set -euo pipefail

echo "==> [1/7] Updating system packages..."
export DEBIAN_FRONTEND=noninteractive
apt-get update -y && apt-get upgrade -y
apt-get install -y curl wget git unzip jq ufw apt-transport-https ca-certificates gnupg lsb-release

echo "==> [2/7] Installing Docker Engine & Docker Compose Plugin..."
install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/ubuntu/gpg | gpg --dearmor -o /etc/apt/keyrings/docker.gpg
chmod a+r /etc/apt/keyrings/docker.gpg

echo \
  "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/ubuntu \
  $(lsb_release -cs) stable" | tee /etc/apt/sources.list.d/docker.list > /dev/null

apt-get update -y
apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin

systemctl enable docker
systemctl start docker
usermod -aG docker ubuntu || true

echo "==> [3/7] Installing Amazon CloudWatch Unified Agent..."
wget -q https://s3.amazonaws.com/amazoncloudwatch-agent/ubuntu/amd64/latest/amazon-cloudwatch-agent.deb
dpkg -i -E ./amazon-cloudwatch-agent.deb
rm -f ./amazon-cloudwatch-agent.deb

echo "==> [4/7] Installing Nginx & Certbot for automated TLS..."
apt-get install -y nginx certbot python3-certbot-nginx

echo "==> [5/7] Creating application and log directories..."
mkdir -p /opt/email-verifier-pro
mkdir -p /var/log/email-verifier-pro
mkdir -p /var/www/certbot
chown -R ubuntu:ubuntu /opt/email-verifier-pro
chown -R ubuntu:ubuntu /var/log/email-verifier-pro

echo "==> [6/7] Configuring local host firewall (UFW)..."
ufw default deny incoming
ufw default allow outgoing
ufw allow 22/tcp comment 'SSH'
ufw allow 80/tcp comment 'HTTP'
ufw allow 443/tcp comment 'HTTPS'
# Port 25 Outbound is required for SMTP verification
ufw allow out 25/tcp comment 'SMTP Egress'
ufw --force enable

echo "==> [7/7] EC2 Bootstrap Complete!"
echo "Next steps: Clone repo to /opt/email-verifier-pro and run ./infrastructure/aws/deploy.sh"
