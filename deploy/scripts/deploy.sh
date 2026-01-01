#!/bin/bash
# deploy.sh - Deploy arbitrage bot to EC2

set -e

# Configuration
EC2_HOST="${EC2_HOST:-ec2-user@your-ec2-ip}"
REMOTE_DIR="/opt/arbitrage-bot"
BINARY_NAME="arbitrage-bot"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo "================================================"
echo "Polymarket Arbitrage Bot - Deployment"
echo "================================================"
echo

# Check if EC2_HOST is set correctly
if [[ "$EC2_HOST" == "ec2-user@your-ec2-ip" ]]; then
    echo -e "${RED}Error: EC2_HOST not configured${NC}"
    echo "Set it via: export EC2_HOST=ec2-user@your-ec2-ip"
    echo "Or pass it as argument: EC2_HOST=ec2-user@1.2.3.4 ./deploy.sh"
    exit 1
fi

echo -e "${YELLOW}Target: ${EC2_HOST}${NC}"
echo

# Build binary for Linux AMD64
echo "[1/5] Building binary for Linux AMD64..."
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w" \
    -o "bin/${BINARY_NAME}" \
    ./cmd/main.go

echo -e "${GREEN}✓ Build complete${NC}"
echo

# Upload binary
echo "[2/5] Uploading binary..."
scp "bin/${BINARY_NAME}" "${EC2_HOST}:${REMOTE_DIR}/"
echo -e "${GREEN}✓ Binary uploaded${NC}"
echo

# Upload config
echo "[3/5] Uploading configuration..."
if [ -f "envs/config.yaml" ]; then
    scp envs/config.yaml "${EC2_HOST}:${REMOTE_DIR}/"
    echo -e "${GREEN}✓ Config uploaded${NC}"
else
    echo -e "${YELLOW}⚠ config.yaml not found, skipping${NC}"
fi
echo

# Restart service
echo "[4/5] Restarting service..."
ssh "${EC2_HOST}" << 'EOF'
    sudo systemctl restart arbitrage-bot
    sleep 2
    sudo systemctl status arbitrage-bot --no-pager
EOF

echo -e "${GREEN}✓ Service restarted${NC}"
echo

# Show recent logs
echo "[5/5] Recent logs:"
echo "-------------------"
ssh "${EC2_HOST}" "sudo journalctl -u arbitrage-bot -n 20 --no-pager"

echo
echo "================================================"
echo -e "${GREEN}Deployment Complete!${NC}"
echo "================================================"
echo
echo "Useful commands:"
echo "  ssh ${EC2_HOST} 'sudo systemctl status arbitrage-bot'"
echo "  ssh ${EC2_HOST} 'sudo journalctl -u arbitrage-bot -f'"
echo "  ssh ${EC2_HOST} 'curl -s http://localhost:8080/metrics | grep arbitrage'"
echo
