#!/bin/bash
# setup_instance.sh - EC2 instance setup for arbitrage bot
# Run this on a fresh EC2 instance (Amazon Linux 2023 recommended)

set -e

echo "================================================"
echo "Polymarket Arbitrage Bot - Instance Setup"
echo "================================================"
echo

# Check if running as root
if [ "$EUID" -eq 0 ]; then
    echo "Please run this script as ec2-user, not root"
    exit 1
fi

# Update system
echo "[1/7] Updating system packages..."
sudo dnf update -y

# Install monitoring tools
echo "[2/7] Installing monitoring tools..."
sudo dnf install -y htop iotop sysstat perf

# Kernel tuning for low latency
echo "[3/7] Applying kernel tuning for low latency..."
sudo tee -a /etc/sysctl.conf > /dev/null <<'EOF'

# Polymarket Arbitrage Bot - Network Optimizations
# Added by setup_instance.sh

# Network buffer sizes
net.core.rmem_max=16777216
net.core.wmem_max=16777216
net.core.rmem_default=1048576
net.core.wmem_default=1048576
net.ipv4.tcp_rmem=4096 1048576 16777216
net.ipv4.tcp_wmem=4096 1048576 16777216

# TCP tuning
net.ipv4.tcp_fastopen=3
net.ipv4.tcp_tw_reuse=1
net.ipv4.tcp_fin_timeout=15

# Disable TCP slow start after idle
net.ipv4.tcp_slow_start_after_idle=0

# Enable TCP window scaling
net.ipv4.tcp_window_scaling=1

# Increase connection tracking table size
net.netfilter.nf_conntrack_max=1048576

# Reduce swappiness
vm.swappiness=10
EOF

# Apply sysctl settings
sudo sysctl -p

# Set CPU governor to performance mode (if supported)
echo "[4/7] Setting CPU governor to performance mode..."
if [ -d /sys/devices/system/cpu/cpu0/cpufreq ]; then
    echo performance | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor > /dev/null
    echo "CPU governor set to performance mode"
else
    echo "CPU frequency scaling not supported on this instance type"
fi

# Create application directory
echo "[5/7] Creating application directory..."
sudo mkdir -p /opt/arbitrage-bot
sudo chown ec2-user:ec2-user /opt/arbitrage-bot

# Install systemd service
echo "[6/7] Installing systemd service..."
if [ -f "$(dirname "$0")/../systemd/arbitrage-bot.service" ]; then
    sudo cp "$(dirname "$0")/../systemd/arbitrage-bot.service" /etc/systemd/system/
    sudo systemctl daemon-reload
    sudo systemctl enable arbitrage-bot
    echo "Systemd service installed and enabled"
else
    echo "Warning: systemd service file not found. Please copy manually."
fi

# Configure log rotation
echo "[7/7] Configuring log rotation..."
sudo tee /etc/logrotate.d/arbitrage-bot > /dev/null <<'EOF'
/var/log/arbitrage-bot/*.log {
    daily
    rotate 7
    compress
    delaycompress
    missingok
    notifempty
    create 0640 ec2-user ec2-user
    sharedscripts
    postrotate
        systemctl reload arbitrage-bot > /dev/null 2>&1 || true
    endscript
}
EOF

echo
echo "================================================"
echo "Setup Complete!"
echo "================================================"
echo
echo "Next steps:"
echo "  1. Copy the arbitrage-bot binary to /opt/arbitrage-bot/"
echo "  2. Copy config.yaml to /opt/arbitrage-bot/"
echo "  3. Create /opt/arbitrage-bot/.env with environment variables:"
echo "     - PRIVATE_KEY=<your_private_key>"
echo "     - ALCHEMY_RPC_URL=<your_alchemy_url>"
echo "     - QUICKNODE_RPC_URL=<your_quicknode_url>"
echo "     - BLOXROUTE_KEY=<optional>"
echo "  4. Start the service: sudo systemctl start arbitrage-bot"
echo "  5. Check status: sudo systemctl status arbitrage-bot"
echo "  6. View logs: journalctl -u arbitrage-bot -f"
echo
echo "Performance checks:"
echo "  - sysctl net.ipv4.tcp_slow_start_after_idle  # Should be 0"
echo "  - cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor  # Should be 'performance'"
echo "  - ulimit -n  # Should be 65535 or higher"
echo
