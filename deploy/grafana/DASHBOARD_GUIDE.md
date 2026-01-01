# Grafana Dashboard Guide

This guide helps you create dashboards to monitor the arbitrage bot performance.

## Access Grafana

1. Start the monitoring stack:
   ```bash
   cd deploy
   docker-compose -f docker-compose.monitoring.yml up -d
   ```

2. Open Grafana: http://localhost:3000
   - Username: `admin`
   - Password: `admin` (change on first login)

## Key Metrics & Queries

### WebSocket Performance

**Message Processing Latency (p50, p90, p99)**
```promql
histogram_quantile(0.50, rate(ws_message_processing_microseconds_bucket[1m]))
histogram_quantile(0.90, rate(ws_message_processing_microseconds_bucket[1m]))
histogram_quantile(0.99, rate(ws_message_processing_microseconds_bucket[1m]))
```

**Messages Received Rate**
```promql
rate(ws_messages_received_total[1m])
```

**Connection Status**
```promql
ws_connection_status
```

**Reconnections**
```promql
rate(ws_reconnections_total[5m])
```

### Arbitrage Opportunities

**Opportunities Detected (by type)**
```promql
rate(arbitrage_opportunities_total[1m])
```

**Opportunities by Profitability**
```promql
sum by(profitable) (rate(arbitrage_opportunities_total[1m]))
```

**Current Arbitrage Spreads**
```promql
arbitrage_spread
```

**Profit Distribution**
```promql
histogram_quantile(0.95, rate(arbitrage_profit_bps_bucket[5m]))
```

### Order Execution

**Order Placement Latency (p99)**
```promql
histogram_quantile(0.99, rate(order_latency_microseconds_bucket[1m]))
```

**Orders Placed (by status)**
```promql
sum by(status) (rate(orders_placed_total[1m]))
```

**Order Success Rate**
```promql
rate(orders_placed_total{status="success"}[5m]) /
rate(orders_placed_total[5m])
```

### Blockchain Operations

**Transaction Count (by type)**
```promql
rate(blockchain_transactions_total[5m])
```

**Transaction Latency**
```promql
histogram_quantile(0.99, rate(blockchain_tx_latency_milliseconds_bucket[5m]))
```

**Gas Usage**
```promql
rate(blockchain_gas_used_sum[5m]) / rate(blockchain_gas_used_count[5m])
```

**Transaction Success Rate**
```promql
rate(blockchain_transactions_total{status="success"}[5m]) /
rate(blockchain_transactions_total[5m])
```

### System Performance

**Goroutine Count**
```promql
goroutines_count
```

**Heap Allocation**
```promql
heap_alloc_bytes / 1024 / 1024  # Convert to MB
```

**GC Pause Time (p99)**
```promql
histogram_quantile(0.99, rate(gc_pause_microseconds_bucket[1m]))
```

**JSON Parse Latency**
```promql
histogram_quantile(0.99, rate(json_parse_latency_microseconds_bucket[1m]))
```

### Order Book Depth

**Average Order Book Depth**
```promql
avg(orderbook_depth)
```

**Order Book Depth by Market**
```promql
orderbook_depth
```

## Recommended Dashboard Panels

### Row 1: Overview
1. **Total Opportunities (Today)** - Single stat
   ```promql
   sum(increase(arbitrage_opportunities_total{profitable="true"}[24h]))
   ```

2. **Success Rate** - Gauge
   ```promql
   rate(orders_placed_total{status="success"}[5m]) / rate(orders_placed_total[5m]) * 100
   ```

3. **WebSocket Status** - Single stat
   ```promql
   ws_connection_status
   ```

4. **Active Goroutines** - Single stat
   ```promql
   goroutines_count
   ```

### Row 2: Latency
1. **Message Processing (p50/p90/p99)** - Graph
   - Use queries from "WebSocket Performance" above
   - Show as time series

2. **Order Latency (p99)** - Graph
   ```promql
   histogram_quantile(0.99, rate(order_latency_microseconds_bucket[1m]))
   ```

### Row 3: Arbitrage
1. **Opportunities by Type** - Graph
   ```promql
   sum by(type) (rate(arbitrage_opportunities_total{profitable="true"}[1m]))
   ```

2. **Profit Distribution** - Heatmap
   ```promql
   rate(arbitrage_profit_bps_bucket[1m])
   ```

3. **Current Spreads** - Table
   ```promql
   arbitrage_spread > 0
   ```

### Row 4: Execution
1. **Orders Placed** - Graph
   ```promql
   sum by(status) (rate(orders_placed_total[1m]))
   ```

2. **Blockchain Transactions** - Graph
   ```promql
   sum by(type, status) (rate(blockchain_transactions_total[1m]))
   ```

### Row 5: System Health
1. **Heap Allocation** - Graph
   ```promql
   heap_alloc_bytes / 1024 / 1024
   ```

2. **GC Pause Time** - Graph
   ```promql
   histogram_quantile(0.99, rate(gc_pause_microseconds_bucket[1m]))
   ```

3. **Goroutines** - Graph
   ```promql
   goroutines_count
   ```

## Alerts

Create alerts for critical conditions:

### High Latency Alert
```yaml
- alert: HighMessageLatency
  expr: histogram_quantile(0.99, rate(ws_message_processing_microseconds_bucket[1m])) > 5000
  for: 5m
  annotations:
    summary: "Message processing latency above 5ms (p99)"
```

### WebSocket Disconnected
```yaml
- alert: WebSocketDisconnected
  expr: ws_connection_status == 0
  for: 1m
  annotations:
    summary: "WebSocket disconnected"
```

### High GC Pressure
```yaml
- alert: HighGCPause
  expr: histogram_quantile(0.99, rate(gc_pause_microseconds_bucket[1m])) > 1000
  for: 5m
  annotations:
    summary: "GC pause time above 1ms (p99)"
```

### Low Order Success Rate
```yaml
- alert: LowOrderSuccessRate
  expr: rate(orders_placed_total{status="success"}[5m]) / rate(orders_placed_total[5m]) < 0.9
  for: 5m
  annotations:
    summary: "Order success rate below 90%"
```

## Quick Start

1. **Start monitoring stack**:
   ```bash
   cd deploy
   docker-compose -f docker-compose.monitoring.yml up -d
   ```

2. **Access Grafana**: http://localhost:3000

3. **Create dashboard**:
   - Click "+" → "Dashboard"
   - Add panels using the queries above
   - Save dashboard

4. **Import pre-built dashboards** (optional):
   - Dashboard ID 1860 (Node Exporter Full)
   - Dashboard ID 3662 (Prometheus 2.0 Overview)

## Troubleshooting

**Prometheus can't scrape bot metrics**:
- Check bot is running: `curl http://localhost:8080/metrics`
- Check docker network: Use `host.docker.internal` on macOS/Windows
- On Linux: Use host IP or run with `--network=host`

**Grafana shows "No data"**:
- Verify Prometheus datasource: Configuration → Data Sources → Prometheus
- Test connection
- Check query syntax in Query Inspector

**High memory usage in Prometheus**:
- Reduce retention: `--storage.tsdb.retention.time=7d`
- Reduce scrape frequency
- Limit metrics with relabeling
