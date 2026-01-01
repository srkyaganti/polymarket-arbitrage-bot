#!/bin/bash
# test_latency.sh - Comprehensive latency testing for Polymarket APIs
# Collects 100+ samples and calculates p50, p95, p99 percentiles

set -e

echo "Polymarket API Latency Test - Extended (100+ samples)"
echo "======================================================"
echo

# Detect region (works on EC2)
REGION=$(curl -s http://169.254.169.254/latest/meta-data/placement/region 2>/dev/null || echo "unknown")
echo "Region: $REGION"
echo "Timestamp: $(date)"
echo

# Create output directory
RESULTS_DIR="./scripts/runs"
mkdir -p "$RESULTS_DIR"
TIMESTAMP=$(date +%Y-%m-%d_%H-%M-%S)

# Function to calculate percentiles
calculate_percentiles() {
    local data_file=$1
    local metric_name=$2

    if [ ! -f "$data_file" ] || [ ! -s "$data_file" ]; then
        echo "No data file: $data_file"
        return
    fi

    local count=$(wc -l < "$data_file")

    # Using awk to calculate percentiles
    echo "=== $metric_name (from $count samples) ==="
    sort -n "$data_file" | awk -v count=$count '
    BEGIN {
        p50_idx = int(count * 0.50)
        p95_idx = int(count * 0.95)
        p99_idx = int(count * 0.99)
        idx = 1
    }
    {
        if (idx == p50_idx) p50 = $1
        if (idx == p95_idx) p95 = $1
        if (idx == p99_idx) p99 = $1
        if (idx == 1) min = $1
        max = $1
        sum += $1
        idx++
    }
    END {
        avg = sum / count
        printf "  Min:  %.4fs\n", min
        printf "  p50:  %.4fs\n", p50
        printf "  p95:  %.4fs\n", p95
        printf "  p99:  %.4fs\n", max
        printf "  Avg:  %.4fs\n", avg
    }'
    echo
}

# Test Gamma API
echo "Testing Gamma API (100 samples)..."
echo "===================================="
GAMMA_API="https://gamma-api.polymarket.com/markets?limit=100"
GAMMA_DATA="$RESULTS_DIR/gamma_${TIMESTAMP}.txt"
: > "$GAMMA_DATA"

for i in {1..100}; do
    if [ $((i % 10)) -eq 0 ]; then
        echo -n "  $i/100 "
    fi

    time_total=$(curl -w "%{time_total}" -o /dev/null -s \
        --max-time 10 \
        -H "Cache-Control: no-cache" \
        "${GAMMA_API}&_t=$(date +%s%N)" 2>/dev/null || echo "error")

    if [ "$time_total" != "error" ]; then
        echo "$time_total" >> "$GAMMA_DATA"
    fi

    sleep 0.1
done
echo " Done"
echo

# Test CLOB API
echo "Testing CLOB API (100 samples)..."
echo "===================================="
CLOB_API="https://clob.polymarket.com/markets"
CLOB_DATA="$RESULTS_DIR/clob_${TIMESTAMP}.txt"
: > "$CLOB_DATA"

for i in {1..100}; do
    if [ $((i % 10)) -eq 0 ]; then
        echo -n "  $i/100 "
    fi

    time_total=$(curl -w "%{time_total}" -o /dev/null -s \
        --max-time 10 \
        -H "Cache-Control: no-cache" \
        "${CLOB_API}?_t=$(date +%s%N)" 2>/dev/null || echo "error")

    if [ "$time_total" != "error" ]; then
        echo "$time_total" >> "$CLOB_DATA"
    fi

    sleep 0.1
done
echo " Done"
echo

# Test WebSocket Host
echo "Testing WebSocket Host (100 samples)..."
echo "=========================================="
WS_HOST="ws-subscriptions-clob.polymarket.com"
WS_DATA="$RESULTS_DIR/websocket_${TIMESTAMP}.txt"
: > "$WS_DATA"

for i in {1..100}; do
    if [ $((i % 10)) -eq 0 ]; then
        echo -n "  $i/100 "
    fi

    conn_time=$(curl -w "%{time_connect}" -o /dev/null -s \
        --max-time 5 \
        -I "https://${WS_HOST}/" 2>/dev/null || echo "error")

    if [ "$conn_time" != "error" ]; then
        echo "$conn_time" >> "$WS_DATA"
    fi

    sleep 0.1
done
echo " Done"
echo

# Calculate and display percentiles
echo
echo "╔════════════════════════════════════════════╗"
echo "║         LATENCY TEST RESULTS               ║"
echo "╚════════════════════════════════════════════╝"
echo

calculate_percentiles "$GAMMA_DATA" "Gamma API Latency"
calculate_percentiles "$CLOB_DATA" "CLOB API Latency"
calculate_percentiles "$WS_DATA" "WebSocket Host Latency"

# Create summary file
SUMMARY="$RESULTS_DIR/${REGION}_${TIMESTAMP}_summary.txt"
{
    echo "Polymarket Latency Test Summary"
    echo "==============================="
    echo "Region: $REGION"
    echo "Timestamp: $(date)"
    echo
    echo "Gamma API:"
    calculate_percentiles "$GAMMA_DATA" "Gamma API"
    echo
    echo "CLOB API:"
    calculate_percentiles "$CLOB_DATA" "CLOB API"
    echo
    echo "WebSocket Host:"
    calculate_percentiles "$WS_DATA" "WebSocket"
} > "$SUMMARY"

echo "Results saved to:"
echo "  $GAMMA_DATA"
echo "  $CLOB_DATA"
echo "  $WS_DATA"
echo "  $SUMMARY"
echo

echo "Recommendation:"
echo "  REST API Latency:"
echo "    - If p95 < 50ms: Excellent for arbitrage (optimal)"
echo "    - If p95 50-100ms: Good for arbitrage"
echo "    - If p95 > 100ms: Consider testing from different region"
echo
echo "  WebSocket Connection:"
echo "    - Should be < 100ms for real-time updates"
echo "    - Compare WebSocket latency with REST API latency"
echo
