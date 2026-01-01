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
echo "Testing WebSocket Host Latency..."
echo "--------------------------------"
WS_HOST="ws-subscriptions-clob.polymarket.com"

for i in {1..10}; do
    # Measure connection time to WebSocket host (TLS + TCP)
    # We use curl with -I flag to measure time to first response (includes TLS handshake)
    conn_time=$(curl -w "%{time_connect}" -o /dev/null -s --max-time 5 \
        -I "https://${WS_HOST}/" 2>/dev/null || echo "timeout")

    if [ "$conn_time" != "timeout" ]; then
        conn_ms=$(echo "$conn_time * 1000" | bc)
        echo "Request $i: ${conn_ms}ms (connection to WS host)"
    else
        echo "Request $i: TIMEOUT or ERROR (may indicate network issues)"
    fi
    sleep 0.2
done

echo
echo "Recommendation:"
echo "  REST API Latency:"
echo "    - If latency < 50ms: Excellent for arbitrage"
echo "    - If latency 50-100ms: Good for arbitrage"
echo "    - If latency > 100ms: Consider testing from us-east-2 (Ohio)"
echo
echo "  WebSocket vs REST Latency:"
echo "    - If WS latency ≈ REST latency: Same region/CDN"
echo "    - If WS latency >> REST latency: Potentially different infrastructure"
echo "    - Both should be < 100ms for optimal arbitrage trading"
