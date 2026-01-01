#!/bin/bash
# test_latency.sh - Quick latency test for Polymarket API

set -e

echo "Polymarket API Latency Test"
echo "==========================="
echo

# Detect region (works on EC2)
REGION=$(curl -s http://169.254.169.254/latest/meta-data/placement/region 2>/dev/null || echo "unknown")
echo "Region: $REGION"
echo

# Test endpoints
GAMMA_API="https://gamma-api.polymarket.com/markets"
CLOB_API="https://clob.polymarket.com/markets"

echo "Testing Gamma API..."
echo "--------------------"
for i in {1..10}; do
    time_total=$(curl -w "%{time_total}" -o /dev/null -s \
        -H "Cache-Control: no-cache" \
        "${GAMMA_API}?_t=$(date +%s%N)")
    echo "Request $i: ${time_total}s"
    sleep 0.2
done

echo
echo "Testing CLOB API..."
echo "-------------------"
for i in {1..10}; do
    time_total=$(curl -w "%{time_total}" -o /dev/null -s \
        -H "Cache-Control: no-cache" \
        "${CLOB_API}?_t=$(date +%s%N)")
    echo "Request $i: ${time_total}s"
    sleep 0.2
done

echo
echo "Recommendation:"
echo "  - If latency < 50ms: Excellent for arbitrage"
echo "  - If latency 50-100ms: Good for arbitrage"
echo "  - If latency > 100ms: Consider testing from us-east-2 (Ohio)"
