# Polymarket Arbitrage Bot: Performance Optimization Guide

> **Document Purpose**: This guide captures all performance optimization strategies, library recommendations, and infrastructure decisions discussed for building a high-performance Polymarket arbitrage bot in Go.
>
> **Key Finding**: With ~1.3ms network latency to Cloudflare edge and Polymarket's likely origin in us-east-2 (Ohio), aggressive optimizations are justified. Every millisecond matters.

---

## Table of Contents

1. [Current Architecture Assessment](#1-current-architecture-assessment)
2. [Library Recommendations Analysis](#2-library-recommendations-analysis)
3. [Low-Latency Optimization Techniques](#3-low-latency-optimization-techniques)
4. [AWS Deployment Strategy](#4-aws-deployment-strategy)
5. [Polymarket Infrastructure Discovery](#5-polymarket-infrastructure-discovery)
6. [Arbitrage Strategies & Transaction Flow](#6-arbitrage-strategies--transaction-flow)
7. [Polygon Blockchain Architecture](#7-polygon-blockchain-architecture)
8. [Fast Blockchain Transaction Submission](#8-fast-blockchain-transaction-submission)
9. [Implementation Checklist](#9-implementation-checklist)

---

## 1. Current Architecture Assessment

### 1.1 Project Structure (As of Analysis Date)

```
polymarket-arbitrage-bot/
├── cmd/
│   └── main.go                    # Application entry point
├── internal/
│   ├── boot/
│   │   └── boot.go               # Dependency injection setup
│   ├── config/
│   │   └── config.go             # Configuration management
│   └── models/
│       ├── market.go             # Market data structures
│       └── websocket.go          # WebSocket message structures
├── envs/
│   └── config.yaml               # Configuration file
├── Dockerfile                     # Container build config
├── go.mod                         # Go module definition
└── go.sum                         # Dependency checksums
```

### 1.2 What's Already Implemented

| Component | Status | Library/Approach |
|-----------|--------|------------------|
| Dependency Injection | ✅ Implemented | Samber Do v2 (`github.com/samber/do/v2`) |
| Configuration | ✅ Implemented | YAML-based with `gopkg.in/yaml.v3` |
| Logging | ⏳ Imported, not wired | Uber Zap (`go.uber.org/zap` v1.27.1) |
| Data Models | ✅ Implemented | Custom structs for markets, order books |
| HTTP Client | ❌ Not implemented | - |
| HTTP Server | ❌ Not implemented | - |
| WebSocket | ❌ Not implemented | - |
| Database | ❌ Not implemented | - |
| Arbitrage Logic | ❌ Not implemented | - |

### 1.3 Current Configuration Structure

The configuration system is well-designed with sensible defaults:

```yaml
# envs/config.yaml
gamma:
  base_url: "https://gamma-api.polymarket.com/markets"
  limit: 100
  tag_id: 2  # Sports category

websocket:
  url: "wss://ws-subscriptions-clob.polymarket.com/ws/market"
  ping_interval: 20s
  reconnect_min: 1s
  reconnect_max: 30s

arbitrage:
  threshold: 0.98  # Alert if sum of asks < 0.98 (2% profit buffer)

logging:
  level: "info"
  format: "console"  # or "json"
```

### 1.4 Existing Data Models

The models are thoughtfully designed for arbitrage detection:

```go
// internal/models/websocket.go
type BookUpdate struct {
    Market    string     `json:"market"`
    AssetID   string     `json:"asset_id"`
    Bids      [][]string `json:"bids"`    // [price, size] pairs
    Asks      [][]string `json:"asks"`    // [price, size] pairs
    Timestamp int64      `json:"timestamp"`
    Hash      string     `json:"hash"`
}

// Helper methods already implemented:
// - GetBestAsk() - Returns lowest ask price
// - GetBestBid() - Returns highest bid price
```

```go
// internal/models/market.go
type GammaMarket struct {
    ID          string  `json:"id"`
    Question    string  `json:"question"`
    Slug        string  `json:"slug"`
    // ... other fields
}

type MarketTokenMap map[string][]Token

// Helper methods:
// - GetTokenIDs(marketID) - Get tokens for a market
// - AllTokenIDs() - Get all tokens across markets
// - TokenToMarketMap() - Reverse mapping (token -> market)
```

---

## 2. Library Recommendations Analysis

### 2.1 Context: Why Latency Matters

Initial testing revealed **~1.3ms round-trip latency** from AWS us-west (San Jose) to Polymarket's Cloudflare edge:

```
PING 172.64.153.51 (172.64.153.51) 56(84) bytes of data.
64 bytes from 172.64.153.51: icmp_seq=1 ttl=58 time=1.27 ms
64 bytes from 172.64.153.51: icmp_seq=2 ttl=58 time=1.37 ms
64 bytes from 172.64.153.51: icmp_seq=3 ttl=58 time=1.31 ms
```

**This changes everything.** At 1.3ms network latency:

| Metric | High-Latency Scenario (50-200ms) | Your Scenario (1.3ms) |
|--------|----------------------------------|----------------------|
| HTTP library overhead | ~5% of total | **30-50% of total** |
| JSON parsing impact | Negligible | **Meaningful** |
| GC pause impact | Minor | **Critical** |
| Optimization ROI | Low | **High** |

### 2.2 HTTP Client: FastHTTP (RECOMMENDED)

#### Why FastHTTP Over net/http

At 1.3ms network latency, library overhead becomes significant:

| Component | net/http | FastHTTP | Savings |
|-----------|----------|----------|---------|
| Request allocation | ~500ns | ~50ns | 450ns |
| Header parsing | ~200ns | ~50ns | 150ns |
| Connection handling | ~100ns | ~30ns | 70ns |
| **Total per-request overhead** | **~1ms** | **~0.1ms** | **~0.9ms (45%)** |

#### FastHTTP Implementation Pattern

```go
package http

import (
    "time"
    "github.com/valyala/fasthttp"
)

// PolymarketClient wraps FastHTTP for Polymarket API calls
type PolymarketClient struct {
    client *fasthttp.Client
    baseURL string
}

// NewPolymarketClient creates a configured high-performance HTTP client
func NewPolymarketClient(baseURL string) *PolymarketClient {
    return &PolymarketClient{
        baseURL: baseURL,
        client: &fasthttp.Client{
            // Connection pooling - CRITICAL for performance
            // Keeps connections alive to avoid TCP/TLS handshake per request
            MaxConnsPerHost: 100,

            // How long to keep idle connections in the pool
            MaxIdleConnDuration: 30 * time.Second,

            // Aggressive timeouts - fail fast rather than wait
            // Adjust based on observed p99 latencies
            ReadTimeout:  50 * time.Millisecond,
            WriteTimeout: 50 * time.Millisecond,

            // Total request timeout including connection
            MaxConnWaitTimeout: 100 * time.Millisecond,

            // Disable compression for lower latency
            // (decompression adds CPU overhead)
            DisableHeaderNamesNormalizing: true,
        },
    }
}

// PlaceOrder executes an order with minimal latency
func (c *PolymarketClient) PlaceOrder(orderJSON []byte) ([]byte, error) {
    // Acquire pre-allocated request/response objects from pool
    req := fasthttp.AcquireRequest()
    defer fasthttp.ReleaseRequest(req)

    resp := fasthttp.AcquireResponse()
    defer fasthttp.ReleaseResponse(resp)

    // Configure request
    req.SetRequestURI(c.baseURL + "/orders")
    req.Header.SetMethod(fasthttp.MethodPost)
    req.Header.SetContentType("application/json")
    req.SetBody(orderJSON)

    // Add authentication headers
    // req.Header.Set("Authorization", "Bearer " + token)
    // req.Header.Set("POLY-ADDRESS", address)
    // req.Header.Set("POLY-SIGNATURE", signature)

    // Execute request
    if err := c.client.Do(req, resp); err != nil {
        return nil, err
    }

    // Copy response body (it's only valid until ReleaseResponse)
    body := make([]byte, len(resp.Body()))
    copy(body, resp.Body())

    return body, nil
}
```

#### Connection Pooling Deep Dive

Every new TCP connection requires:

```
TCP Handshake:     ~1.3ms (1 RTT)
TLS Handshake:     ~2.6ms (2 RTTs for TLS 1.2, 1 RTT for TLS 1.3)
────────────────────────────────────
Total cold start:  ~4-5ms per new connection
```

With connection pooling (`MaxConnsPerHost: 100`):

```
First request:  ~5ms (cold - must establish connection)
Second request: ~1.3ms (warm - reuses connection)
Third request:  ~1.3ms (warm)
...
```

**Configuration guidance:**
- `MaxConnsPerHost`: Set to expected concurrent requests + buffer (50-100)
- `MaxIdleConnDuration`: Balance between keeping connections warm vs resource usage (30-60s)
- Monitor with metrics to tune these values

### 2.3 HTTP Server: Gin (OPTIONAL)

#### When You Need It

You likely need an HTTP server for:
- Health check endpoint (`/health`) for load balancers
- Prometheus metrics endpoint (`/metrics`)
- Admin dashboard or manual intervention API
- Status/monitoring endpoints

#### When You Don't Need It

If your bot is purely autonomous with no external monitoring needs, skip the HTTP server entirely. One less attack surface, one less thing to maintain.

#### Minimal Setup Without Framework

If you only need health and metrics, skip Gin:

```go
package main

import (
    "net/http"
    "github.com/prometheus/client_golang/prometheus/promhttp"
)

func startAdminServer() {
    mux := http.NewServeMux()

    // Health check for load balancers/k8s
    mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
        w.Write([]byte("ok"))
    })

    // Prometheus metrics
    mux.Handle("/metrics", promhttp.Handler())

    // Run on separate port from main trading logic
    go http.ListenAndServe(":8080", mux)
}
```

#### Full Gin Setup (If Needed)

```go
package server

import (
    "github.com/gin-gonic/gin"
    "github.com/prometheus/client_golang/prometheus/promhttp"
)

func NewAdminServer() *gin.Engine {
    // Use release mode in production (less logging overhead)
    gin.SetMode(gin.ReleaseMode)

    r := gin.New()

    // Minimal middleware - avoid unnecessary overhead
    r.Use(gin.Recovery())

    // Endpoints
    r.GET("/health", healthHandler)
    r.GET("/metrics", gin.WrapH(promhttp.Handler()))
    r.GET("/status", statusHandler)
    r.POST("/admin/pause", pauseTradingHandler)
    r.POST("/admin/resume", resumeTradingHandler)

    return r
}

func healthHandler(c *gin.Context) {
    c.JSON(200, gin.H{"status": "healthy"})
}

func statusHandler(c *gin.Context) {
    // Return current bot status
    c.JSON(200, gin.H{
        "trading_active": true,
        "markets_monitored": 42,
        "opportunities_found": 156,
        "orders_placed": 23,
    })
}
```

### 2.4 WebSocket: gorilla/websocket (RECOMMENDED)

#### Why gorilla/websocket Over gobwas/ws

| Aspect | gorilla/websocket | gobwas/ws |
|--------|-------------------|-----------|
| Performance | Excellent (700k+ msg/sec) | Best (slightly faster) |
| API Ergonomics | Intuitive, net/http-like | Complex, low-level |
| Documentation | Extensive | Sparse |
| Community | Huge ecosystem | Smaller |
| Use Case Fit | Single persistent connection | 100k+ concurrent connections |

For your use case (one persistent connection to Polymarket), gorilla/websocket's ergonomics outweigh gobwas/ws's marginal performance advantage.

#### Production WebSocket Implementation

```go
package websocket

import (
    "context"
    "encoding/json"
    "sync"
    "time"

    "github.com/gorilla/websocket"
    "go.uber.org/zap"
)

// Config holds WebSocket configuration
type Config struct {
    URL           string
    PingInterval  time.Duration
    ReconnectMin  time.Duration
    ReconnectMax  time.Duration
}

// Client manages the WebSocket connection to Polymarket
type Client struct {
    config     Config
    conn       *websocket.Conn
    dialer     *websocket.Dialer
    logger     *zap.Logger

    // Message handler callback
    onMessage  func([]byte)

    // Connection state
    mu         sync.RWMutex
    connected  bool

    // Reconnection backoff
    reconnectDelay time.Duration
}

// NewClient creates a new WebSocket client
func NewClient(config Config, logger *zap.Logger, onMessage func([]byte)) *Client {
    return &Client{
        config:    config,
        logger:    logger,
        onMessage: onMessage,
        dialer: &websocket.Dialer{
            HandshakeTimeout: 10 * time.Second,
            // Enable compression if Polymarket supports it
            // EnableCompression: true,
        },
        reconnectDelay: config.ReconnectMin,
    }
}

// Connect establishes the WebSocket connection
func (c *Client) Connect(ctx context.Context) error {
    c.mu.Lock()
    defer c.mu.Unlock()

    conn, _, err := c.dialer.DialContext(ctx, c.config.URL, nil)
    if err != nil {
        return err
    }

    c.conn = conn
    c.connected = true
    c.reconnectDelay = c.config.ReconnectMin // Reset backoff on success

    // Configure connection
    c.conn.SetReadLimit(1024 * 1024) // 1MB max message size

    // Set up ping/pong handlers for connection health
    c.conn.SetPongHandler(func(appData string) error {
        // Reset read deadline on pong
        c.conn.SetReadDeadline(time.Now().Add(c.config.PingInterval * 2))
        return nil
    })

    c.logger.Info("WebSocket connected",
        zap.String("url", c.config.URL),
    )

    return nil
}

// Subscribe sends a subscription message for specific markets
func (c *Client) Subscribe(tokenIDs []string) error {
    c.mu.RLock()
    defer c.mu.RUnlock()

    if !c.connected {
        return fmt.Errorf("not connected")
    }

    // Polymarket subscription format
    msg := map[string]interface{}{
        "type":    "subscribe",
        "channel": "book",
        "markets": tokenIDs,
    }

    return c.conn.WriteJSON(msg)
}

// ReadLoop continuously reads messages from the WebSocket
// This should be run in a goroutine
func (c *Client) ReadLoop(ctx context.Context) {
    for {
        select {
        case <-ctx.Done():
            return
        default:
            // Set read deadline
            c.conn.SetReadDeadline(time.Now().Add(c.config.PingInterval * 2))

            _, message, err := c.conn.ReadMessage()
            if err != nil {
                c.logger.Error("WebSocket read error",
                    zap.Error(err),
                )

                // Attempt reconnection
                c.handleDisconnect(ctx)
                continue
            }

            // Process message via callback
            // This is the HOT PATH - keep it fast
            c.onMessage(message)
        }
    }
}

// PingLoop sends periodic pings to keep connection alive
// This should be run in a goroutine
func (c *Client) PingLoop(ctx context.Context) {
    ticker := time.NewTicker(c.config.PingInterval)
    defer ticker.Stop()

    for {
        select {
        case <-ctx.Done():
            return
        case <-ticker.C:
            c.mu.RLock()
            if c.connected {
                err := c.conn.WriteControl(
                    websocket.PingMessage,
                    []byte{},
                    time.Now().Add(5*time.Second),
                )
                if err != nil {
                    c.logger.Warn("Ping failed", zap.Error(err))
                }
            }
            c.mu.RUnlock()
        }
    }
}

// handleDisconnect manages reconnection with exponential backoff
func (c *Client) handleDisconnect(ctx context.Context) {
    c.mu.Lock()
    c.connected = false
    if c.conn != nil {
        c.conn.Close()
    }
    c.mu.Unlock()

    for {
        select {
        case <-ctx.Done():
            return
        default:
            c.logger.Info("Attempting reconnection",
                zap.Duration("delay", c.reconnectDelay),
            )

            time.Sleep(c.reconnectDelay)

            if err := c.Connect(ctx); err != nil {
                c.logger.Error("Reconnection failed", zap.Error(err))

                // Exponential backoff
                c.reconnectDelay *= 2
                if c.reconnectDelay > c.config.ReconnectMax {
                    c.reconnectDelay = c.config.ReconnectMax
                }
                continue
            }

            // Reconnected successfully
            return
        }
    }
}

// Close gracefully closes the WebSocket connection
func (c *Client) Close() error {
    c.mu.Lock()
    defer c.mu.Unlock()

    if c.conn != nil {
        // Send close frame
        c.conn.WriteControl(
            websocket.CloseMessage,
            websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
            time.Now().Add(5*time.Second),
        )
        return c.conn.Close()
    }
    return nil
}
```

### 2.5 JSON Serialization: easyjson (CRITICAL)

#### Why This Is High Impact

JSON parsing happens on **every WebSocket message**. At high message rates (10-100+ messages/second), standard `encoding/json` becomes a bottleneck.

| Library | Parse Time (typical struct) | Allocations | Relative Speed |
|---------|----------------------------|-------------|----------------|
| encoding/json | ~2000ns | ~20 allocs | 1x (baseline) |
| jsoniter | ~800ns | ~8 allocs | 2.5x faster |
| easyjson | ~300ns | ~2 allocs | **6-7x faster** |

#### At Your Latency Profile

With 1.3ms network latency:
- **encoding/json**: ~500μs-2ms parsing = **25-100% of RTT**
- **easyjson**: ~50-200μs parsing = **2.5-10% of RTT**

You could literally be losing arbitrage opportunities while parsing JSON.

#### Implementation Steps

**Step 1: Install easyjson**

```bash
go install github.com/mailru/easyjson/...@latest
```

**Step 2: Add generation directive to your models**

```go
// internal/models/websocket.go

//go:generate easyjson -all websocket.go

package models

// WSMessage represents a generic WebSocket message
//easyjson:json
type WSMessage struct {
    Type    string          `json:"type"`
    Channel string          `json:"channel"`
    Data    json.RawMessage `json:"data"`
}

// BookUpdate represents an order book update
//easyjson:json
type BookUpdate struct {
    Market    string     `json:"market"`
    AssetID   string     `json:"asset_id"`
    Bids      [][]string `json:"bids"`
    Asks      [][]string `json:"asks"`
    Timestamp int64      `json:"timestamp"`
    Hash      string     `json:"hash"`
}

// SubscribeMessage for subscribing to channels
//easyjson:json
type SubscribeMessage struct {
    Type    string   `json:"type"`
    Channel string   `json:"channel"`
    Markets []string `json:"markets"`
}
```

```go
// internal/models/market.go

//go:generate easyjson -all market.go

package models

//easyjson:json
type GammaMarket struct {
    ID                      string   `json:"id"`
    Question                string   `json:"question"`
    ConditionID             string   `json:"conditionId"`
    Slug                    string   `json:"slug"`
    EndDate                 string   `json:"endDate"`
    Liquidity               float64  `json:"liquidity"`
    Volume                  float64  `json:"volume"`
    Active                  bool     `json:"active"`
    Closed                  bool     `json:"closed"`
    MarketType              string   `json:"marketType"`
    OutcomeTokens           []Token  `json:"tokens"`
}

//easyjson:json
type Token struct {
    TokenID  string  `json:"token_id"`
    Outcome  string  `json:"outcome"`
    Price    float64 `json:"price"`
    Winner   bool    `json:"winner"`
}

//easyjson:json
type GammaMarketsResponse struct {
    Markets []GammaMarket `json:"markets"`
}
```

**Step 3: Generate the optimized code**

```bash
cd internal/models
go generate ./...
```

This creates `websocket_easyjson.go` and `market_easyjson.go` with highly optimized marshal/unmarshal methods.

**Step 4: Use in your code**

```go
// The generated methods are automatically used
func processMessage(msg []byte) (*BookUpdate, error) {
    var update BookUpdate

    // This uses the generated UnmarshalJSON method - incredibly fast
    if err := update.UnmarshalJSON(msg); err != nil {
        return nil, err
    }

    return &update, nil
}

// For marshaling (sending orders)
func createOrderJSON(order *Order) ([]byte, error) {
    // Uses generated MarshalJSON method
    return order.MarshalJSON()
}
```

**Step 5: Add to Makefile**

```makefile
# Makefile

.PHONY: generate
generate:
	go generate ./...

.PHONY: build
build: generate
	CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/arbitrage-bot ./cmd/main.go
```

### 2.6 Dependency Injection: Samber Do (KEEP)

Your current setup with Samber Do is excellent. No changes needed.

#### Recommended Boot Structure

Organize providers by domain:

```go
// internal/boot/boot.go
package boot

import (
    "github.com/samber/do/v2"
)

// Boot registers all service providers
func Boot(i *do.Injector) {
    // Configuration (already implemented)
    registerConfig(i)

    // Infrastructure
    registerLogging(i)
    registerHTTPClient(i)
    registerWebSocket(i)

    // Business logic
    registerMarketService(i)
    registerArbitrageService(i)
    registerOrderService(i)

    // Optional: Admin server
    // registerAdminServer(i)
}
```

```go
// internal/boot/logging.go
package boot

import (
    "github.com/samber/do/v2"
    "go.uber.org/zap"
    "go.uber.org/zap/zapcore"

    "your-module/internal/config"
)

func registerLogging(i *do.Injector) {
    do.Provide(i, provideLogger)
}

func provideLogger(i *do.Injector) (*zap.Logger, error) {
    cfg := do.MustInvoke[*config.AppConfig](i)

    var zapCfg zap.Config
    if cfg.Logging.Format == "json" {
        zapCfg = zap.NewProductionConfig()
    } else {
        zapCfg = zap.NewDevelopmentConfig()
    }

    level, err := zapcore.ParseLevel(cfg.Logging.Level)
    if err != nil {
        level = zapcore.InfoLevel
    }
    zapCfg.Level = zap.NewAtomicLevelAt(level)

    return zapCfg.Build()
}
```

```go
// internal/boot/websocket.go
package boot

import (
    "github.com/samber/do/v2"
    "go.uber.org/zap"

    "your-module/internal/config"
    "your-module/internal/websocket"
)

func registerWebSocket(i *do.Injector) {
    do.Provide(i, provideWebSocketClient)
}

func provideWebSocketClient(i *do.Injector) (*websocket.Client, error) {
    cfg := do.MustInvoke[*config.AppConfig](i)
    logger := do.MustInvoke[*zap.Logger](i)

    // The message handler will be set by the arbitrage service
    return websocket.NewClient(websocket.Config{
        URL:          cfg.WebSocket.URL,
        PingInterval: cfg.WebSocket.PingInterval,
        ReconnectMin: cfg.WebSocket.ReconnectMin,
        ReconnectMax: cfg.WebSocket.ReconnectMax,
    }, logger, nil), nil
}
```

### 2.7 Logging: Zap (ALREADY IMPORTED)

Zap is already in your go.mod. Just wire it up properly.

#### Critical Performance Note

In hot paths, use structured logging (not sugar):

```go
// HOT PATH - DO THIS (zero allocations)
logger.Info("arbitrage detected",
    zap.String("market", marketID),
    zap.Float64("spread", spread),
    zap.Int64("timestamp", time.Now().UnixNano()),
)

// HOT PATH - DON'T DO THIS (allocates for formatting)
sugar.Infof("arbitrage detected in %s with spread %.4f", marketID, spread)

// COLD PATH - Sugar is fine for startup/shutdown
sugar.Infow("server started",
    "port", 8080,
    "environment", "production",
)
```

#### Async Logging for Hot Paths

For maximum performance, use a buffered async logger:

```go
// internal/logging/async.go
package logging

import (
    "go.uber.org/zap"
    "go.uber.org/zap/zapcore"
)

// NewAsyncLogger creates a logger with buffered writes
func NewAsyncLogger(baseConfig zap.Config) (*zap.Logger, error) {
    // Create a buffered write syncer
    // This prevents logging from blocking the hot path
    baseConfig.OutputPaths = []string{"stdout"}

    logger, err := baseConfig.Build(
        zap.WrapCore(func(core zapcore.Core) zapcore.Core {
            // Add sampling to reduce log volume in high-throughput scenarios
            return zapcore.NewSamplerWithOptions(
                core,
                time.Second,    // interval
                100,            // log first 100 entries
                10,             // thereafter log every 10th entry
            )
        }),
    )

    return logger, err
}
```

### 2.8 Metrics: Prometheus (RECOMMENDED)

#### Key Metrics for Arbitrage Bot

```go
// internal/metrics/metrics.go
package metrics

import (
    "github.com/prometheus/client_golang/prometheus"
    "github.com/prometheus/client_golang/prometheus/promauto"
)

var (
    // WebSocket metrics
    WSMessagesReceived = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "ws_messages_received_total",
            Help: "Total WebSocket messages received",
        },
        []string{"type"}, // "book_update", "trade", "heartbeat"
    )

    WSMessageLatency = promauto.NewHistogramVec(
        prometheus.HistogramOpts{
            Name: "ws_message_processing_microseconds",
            Help: "WebSocket message processing latency in microseconds",
            // Custom buckets for microsecond precision
            Buckets: []float64{50, 100, 250, 500, 1000, 2500, 5000, 10000},
        },
        []string{"type"},
    )

    WSConnectionStatus = promauto.NewGauge(
        prometheus.GaugeOpts{
            Name: "ws_connection_status",
            Help: "WebSocket connection status (1=connected, 0=disconnected)",
        },
    )

    // Arbitrage metrics
    ArbitrageOpportunities = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "arbitrage_opportunities_total",
            Help: "Total arbitrage opportunities detected",
        },
        []string{"market", "profitable"}, // profitable: "true" or "false"
    )

    ArbitrageSpread = promauto.NewGaugeVec(
        prometheus.GaugeOpts{
            Name: "arbitrage_spread",
            Help: "Current arbitrage spread (sum of best asks)",
        },
        []string{"market"},
    )

    // Order metrics
    OrdersPlaced = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "orders_placed_total",
            Help: "Total orders placed",
        },
        []string{"market", "side", "status"}, // status: "success", "failed", "timeout"
    )

    OrderLatency = promauto.NewHistogramVec(
        prometheus.HistogramOpts{
            Name: "order_latency_microseconds",
            Help: "Order placement latency in microseconds",
            // Microsecond buckets for low-latency tracking
            Buckets: []float64{100, 250, 500, 1000, 2500, 5000, 10000, 25000, 50000},
        },
        []string{"outcome"}, // "success", "error", "timeout"
    )

    // System metrics
    GoroutineCount = promauto.NewGauge(
        prometheus.GaugeOpts{
            Name: "goroutines_count",
            Help: "Current number of goroutines",
        },
    )

    HeapAllocBytes = promauto.NewGauge(
        prometheus.GaugeOpts{
            Name: "heap_alloc_bytes",
            Help: "Current heap allocation in bytes",
        },
    )
)

// RecordMessageLatency is a helper for timing message processing
func RecordMessageLatency(msgType string, startTime time.Time) {
    elapsed := float64(time.Since(startTime).Microseconds())
    WSMessageLatency.WithLabelValues(msgType).Observe(elapsed)
}

// RecordOrderLatency is a helper for timing order placement
func RecordOrderLatency(outcome string, startTime time.Time) {
    elapsed := float64(time.Since(startTime).Microseconds())
    OrderLatency.WithLabelValues(outcome).Observe(elapsed)
}
```

#### Usage in Hot Path

```go
func processBookUpdate(msg []byte) {
    start := time.Now()
    defer metrics.RecordMessageLatency("book_update", start)

    // Process message...

    metrics.WSMessagesReceived.WithLabelValues("book_update").Inc()
}
```

### 2.9 Database: Defer Until Needed

Don't add a database until you have a concrete requirement.

#### Potential Use Cases

| Use Case | Recommended Solution |
|----------|---------------------|
| Order history logging | Append-only file or ClickHouse |
| Market state persistence | Redis (if multi-instance) or in-memory |
| Analytics/backtesting | PostgreSQL with pgx |
| Configuration storage | Keep using YAML |

#### If You Need PostgreSQL Later

```go
// internal/boot/database.go
package boot

import (
    "context"
    "github.com/jackc/pgx/v5/pgxpool"
    "github.com/samber/do/v2"

    "your-module/internal/config"
)

func registerDatabase(i *do.Injector) {
    do.Provide(i, provideDatabasePool)
}

func provideDatabasePool(i *do.Injector) (*pgxpool.Pool, error) {
    cfg := do.MustInvoke[*config.AppConfig](i)

    poolConfig, err := pgxpool.ParseConfig(cfg.Database.URL)
    if err != nil {
        return nil, err
    }

    // Tune for your workload
    poolConfig.MaxConns = 25
    poolConfig.MinConns = 5
    poolConfig.MaxConnLifetime = 2 * time.Hour
    poolConfig.MaxConnIdleTime = 30 * time.Minute
    poolConfig.HealthCheckPeriod = 1 * time.Minute

    return pgxpool.NewWithConfig(context.Background(), poolConfig)
}
```

---

## 3. Low-Latency Optimization Techniques

### 3.1 Zero-Allocation Hot Path with sync.Pool

#### The Problem: Garbage Collection Pauses

Go's garbage collector (GC) periodically pauses your program to clean up unused memory. At high allocation rates:

- More garbage → More frequent GC
- Each GC pause: typically 0.1-1ms, can be longer
- At 1.3ms network latency, a 1ms GC pause means **missed opportunities**

```
WITHOUT sync.Pool (high allocation rate):
─────────────────────────────────────────────────────────────
Message 1: [allocate 4KB buffer] → [use] → [becomes garbage]
Message 2: [allocate 4KB buffer] → [use] → [becomes garbage]
Message 3: [allocate 4KB buffer] → [use] → [becomes garbage]
Message 4: [allocate 4KB buffer] → [use] → [becomes garbage]
                                               ↓
                                    GC PAUSE (0.5-1ms)
                                               ↓
                                    ARBITRAGE OPPORTUNITY MISSED
─────────────────────────────────────────────────────────────
```

#### The Solution: Object Pooling

`sync.Pool` is a concurrent-safe pool of reusable objects. Instead of allocating new memory for each operation, you borrow from the pool and return when done:

```go
// internal/pool/buffers.go
package pool

import (
    "sync"
)

// BufferPool provides reusable byte buffers
var BufferPool = sync.Pool{
    // New is called when the pool is empty
    New: func() interface{} {
        // Allocate a 4KB buffer (adjust based on your message sizes)
        buf := make([]byte, 4096)
        return &buf
    },
}

// GetBuffer retrieves a buffer from the pool
func GetBuffer() *[]byte {
    return BufferPool.Get().(*[]byte)
}

// PutBuffer returns a buffer to the pool
// IMPORTANT: Reset the buffer before returning to avoid data leaks
func PutBuffer(buf *[]byte) {
    // Reset length but keep capacity
    *buf = (*buf)[:0]
    BufferPool.Put(buf)
}

// BookUpdatePool provides reusable BookUpdate structs
var BookUpdatePool = sync.Pool{
    New: func() interface{} {
        return &BookUpdate{
            // Pre-allocate slices to expected capacity
            Bids: make([][]string, 0, 50),
            Asks: make([][]string, 0, 50),
        }
    },
}

func GetBookUpdate() *BookUpdate {
    return BookUpdatePool.Get().(*BookUpdate)
}

func PutBookUpdate(bu *BookUpdate) {
    // Reset slices but keep underlying arrays
    bu.Bids = bu.Bids[:0]
    bu.Asks = bu.Asks[:0]
    bu.Market = ""
    bu.AssetID = ""
    bu.Timestamp = 0
    bu.Hash = ""
    BookUpdatePool.Put(bu)
}
```

#### Usage in Message Processing

```go
func processMessage(rawMsg []byte) {
    // Get a pooled BookUpdate struct
    update := pool.GetBookUpdate()
    defer pool.PutBookUpdate(update) // Return to pool when done

    // Parse into the pooled struct (easyjson can unmarshal into existing struct)
    if err := update.UnmarshalJSON(rawMsg); err != nil {
        // Handle error
        return
    }

    // Process the update
    detectArbitrage(update)

    // update is returned to pool by defer
}
```

#### Memory Flow Visualization

```
WITH sync.Pool (object reuse):
─────────────────────────────────────────────────────────────
                    ┌─────────────────┐
                    │   sync.Pool     │
                    │  [buf1] [buf2]  │
                    └────────┬────────┘
                             │
Message 1: [Get buf1] ───────┘
           [use buf1]
           [Put buf1] ───────┐
                             │
Message 2: [Get buf1] ←──────┘ (same buffer!)
           [use buf1]
           [Put buf1] ───────┐
                             │
Message 3: [Get buf1] ←──────┘ (same buffer again!)
           ...

Result: Near-zero allocations → Minimal GC pressure → Consistent latency
─────────────────────────────────────────────────────────────
```

### 3.2 Disabling Nagle's Algorithm (TCP_NODELAY)

#### The Problem: TCP Batches Small Packets

TCP's Nagle's algorithm was designed to reduce network congestion by batching small packets together. For most applications, this is good. For latency-sensitive trading, it's terrible.

```
WITH NAGLE'S ALGORITHM (default):
─────────────────────────────────────────────────────────────
Your Code                    TCP Stack                   Network
    │                           │                           │
    ├─ Send 50 bytes ──────────→│                           │
    │                           │ [Wait... maybe more       │
    │                           │  data is coming?]         │
    │                           │                           │
    │                           │ [Buffer not full,         │
    │                           │  wait up to 40ms...]      │
    │                           │                           │
    │                           │ [OK, timeout, send now]   │
    │                           ├──────────────────────────→│
    │                           │                           │
    │               40ms+ delay before data actually sent!  │
─────────────────────────────────────────────────────────────
```

#### The Solution: TCP_NODELAY

Setting `TCP_NODELAY` disables Nagle's algorithm. Every write sends immediately:

```
WITH TCP_NODELAY:
─────────────────────────────────────────────────────────────
Your Code                    TCP Stack                   Network
    │                           │                           │
    ├─ Send 50 bytes ──────────→│                           │
    │                           ├──────────────────────────→│
    │                           │   (sent immediately!)     │
    │                           │                           │
─────────────────────────────────────────────────────────────
```

#### Implementation

```go
// For raw TCP connections
func dialWithNoDelay(address string) (net.Conn, error) {
    conn, err := net.Dial("tcp", address)
    if err != nil {
        return nil, err
    }

    // Type assert to TCPConn to access SetNoDelay
    if tcpConn, ok := conn.(*net.TCPConn); ok {
        // Disable Nagle's algorithm
        tcpConn.SetNoDelay(true)

        // Also useful: disable Linger for faster connection cleanup
        tcpConn.SetLinger(0)
    }

    return conn, nil
}

// For WebSocket connections with gorilla/websocket
func dialWebSocketWithNoDelay(url string) (*websocket.Conn, error) {
    // Create custom dialer
    dialer := &websocket.Dialer{
        NetDial: func(network, addr string) (net.Conn, error) {
            conn, err := net.Dial(network, addr)
            if err != nil {
                return nil, err
            }

            if tcpConn, ok := conn.(*net.TCPConn); ok {
                tcpConn.SetNoDelay(true)
            }

            return conn, nil
        },
        HandshakeTimeout: 10 * time.Second,
    }

    conn, _, err := dialer.Dial(url, nil)
    return conn, err
}

// FastHTTP automatically sets TCP_NODELAY, but you can verify:
// The client uses fasthttp.Dial which sets NoDelay by default
```

#### Trade-offs

| Aspect | With Nagle | With TCP_NODELAY |
|--------|------------|------------------|
| Bandwidth efficiency | Higher (batched) | Lower (more small packets) |
| Latency | Higher (up to 40ms delay) | **Lower (immediate send)** |
| CPU overhead | Lower | Slightly higher |
| Use case | Bulk transfers | **Low-latency trading** |

For your arbitrage bot, the latency improvement far outweighs the minor bandwidth inefficiency.

### 3.3 CPU Pinning (Linux Only)

#### The Problem: CPU Migration Overhead

Modern operating systems move threads between CPU cores to balance load. Each migration has costs:

```
WITHOUT CPU PINNING:
─────────────────────────────────────────────────────────────
Time →
Core 0: [your code] [   idle   ] [your code] [   idle   ]
Core 1: [   idle   ] [your code] [   idle   ] [your code]
Core 2: [system]    [system]    [system]    [system]
             ↑              ↑
        CPU migration = cache invalidation (1-10μs penalty)
─────────────────────────────────────────────────────────────

Problems:
1. Context switch overhead: ~1-5μs
2. L1/L2 cache is cold on new core: data must be re-fetched
3. Unpredictable latency spikes
```

#### The Solution: CPU Affinity

Pin your critical code to specific CPU cores:

```go
// internal/runtime/cpu.go
// +build linux

package runtime

import (
    "fmt"
    "runtime"

    "golang.org/x/sys/unix"
)

// PinToCore pins the current goroutine to a specific CPU core
// IMPORTANT: This only works on Linux
func PinToCore(coreID int) error {
    // Lock this goroutine to the current OS thread
    // Without this, Go's scheduler might move the goroutine to another thread
    runtime.LockOSThread()

    // Create a CPU set with only our target core
    var cpuSet unix.CPUSet
    cpuSet.Zero()
    cpuSet.Set(coreID)

    // Apply the affinity mask to the current thread (0 = current thread)
    if err := unix.SchedSetaffinity(0, &cpuSet); err != nil {
        runtime.UnlockOSThread()
        return fmt.Errorf("failed to set CPU affinity: %w", err)
    }

    return nil
}

// UnpinFromCore releases the goroutine from its pinned core
func UnpinFromCore() {
    runtime.UnlockOSThread()
}

// GetCoreCount returns the number of available CPU cores
func GetCoreCount() int {
    return runtime.NumCPU()
}
```

```go
// internal/runtime/cpu_other.go
// +build !linux

package runtime

import "errors"

func PinToCore(coreID int) error {
    return errors.New("CPU pinning is only supported on Linux")
}

func UnpinFromCore() {}

func GetCoreCount() int {
    return runtime.NumCPU()
}
```

#### Usage in Trading Loop

```go
func runTradingLoop(ctx context.Context) error {
    // Pin to core 1 (leave core 0 for system)
    if err := runtime.PinToCore(1); err != nil {
        // Log warning but continue - not critical
        logger.Warn("Failed to pin to CPU core", zap.Error(err))
    } else {
        defer runtime.UnpinFromCore()
    }

    // This entire loop now runs on core 1
    // Cache stays warm, no migration overhead
    for {
        select {
        case <-ctx.Done():
            return nil
        case msg := <-messageChannel:
            processMessage(msg)
        }
    }
}
```

#### Recommended Core Allocation

```
Recommended CPU layout for 4-core system:
─────────────────────────────────────────────────────────────
Core 0: System tasks, interrupts, OS scheduler
Core 1: WebSocket message processing (PINNED) ← HOT PATH
Core 2: Order execution (PINNED) ← HOT PATH
Core 3: Logging, metrics, admin server
─────────────────────────────────────────────────────────────
```

#### When to Use CPU Pinning

| Scenario | Use CPU Pinning? |
|----------|-----------------|
| Dedicated bare-metal server | ✅ Yes |
| Dedicated EC2 instance | ✅ Yes |
| Shared EC2 (burstable t-series) | ❌ No benefit |
| Container on shared host | ⚠️ Maybe (depends on isolation) |
| Development/testing | ❌ Not necessary |

### 3.4 Microsecond-Level Metrics

#### The Problem: Default Buckets Are Too Coarse

Prometheus default histogram buckets are designed for web applications:

```go
// Default Prometheus buckets (in seconds):
// 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10
//  5ms   10ms   25ms   50ms  ...
```

At 1.3ms network latency, all your fast requests fall into the first bucket (0-5ms). You can't distinguish:
- 0.5ms (excellent)
- 2ms (good)
- 4.5ms (needs investigation)

#### The Solution: Custom Microsecond Buckets

```go
// internal/metrics/histograms.go
package metrics

import (
    "time"
    "github.com/prometheus/client_golang/prometheus"
    "github.com/prometheus/client_golang/prometheus/promauto"
)

// MicrosecondBuckets for latency-sensitive operations
// 100μs, 250μs, 500μs, 1ms, 2.5ms, 5ms, 10ms, 25ms
var MicrosecondBuckets = []float64{100, 250, 500, 1000, 2500, 5000, 10000, 25000}

// WebSocket message processing latency
var WSProcessingLatency = promauto.NewHistogramVec(
    prometheus.HistogramOpts{
        Name:    "ws_processing_latency_microseconds",
        Help:    "WebSocket message processing latency in microseconds",
        Buckets: MicrosecondBuckets,
    },
    []string{"message_type"},
)

// Order placement end-to-end latency
var OrderE2ELatency = promauto.NewHistogramVec(
    prometheus.HistogramOpts{
        Name:    "order_e2e_latency_microseconds",
        Help:    "Order placement end-to-end latency in microseconds",
        Buckets: MicrosecondBuckets,
    },
    []string{"market", "outcome"},
)

// JSON parsing latency (to verify easyjson is working)
var JSONParseLatency = promauto.NewHistogramVec(
    prometheus.HistogramOpts{
        Name:    "json_parse_latency_microseconds",
        Help:    "JSON parsing latency in microseconds",
        Buckets: []float64{10, 25, 50, 100, 250, 500, 1000}, // Even finer for parsing
    },
    []string{"struct_type"},
)

// Helper functions for recording latencies
type Timer struct {
    start time.Time
}

func NewTimer() *Timer {
    return &Timer{start: time.Now()}
}

func (t *Timer) ObserveMicroseconds(histogram prometheus.Observer) {
    elapsed := float64(time.Since(t.start).Microseconds())
    histogram.Observe(elapsed)
}
```

#### Usage

```go
func processBookUpdate(msg []byte) {
    // Start timer
    timer := metrics.NewTimer()

    // Parse JSON
    parseTimer := metrics.NewTimer()
    var update BookUpdate
    update.UnmarshalJSON(msg)
    parseTimer.ObserveMicroseconds(
        metrics.JSONParseLatency.WithLabelValues("book_update"),
    )

    // Process update...
    detectArbitrage(&update)

    // Record total processing time
    timer.ObserveMicroseconds(
        metrics.WSProcessingLatency.WithLabelValues("book_update"),
    )
}
```

#### What You'll See in Grafana

```
Query: histogram_quantile(0.99, rate(order_e2e_latency_microseconds_bucket[1m]))

Result:
─────────────────────────────────────────────────────────────
p50:  450μs  ← Half of orders complete in under 0.45ms
p90:  1200μs ← 90% of orders complete in under 1.2ms
p99:  3500μs ← 99% of orders complete in under 3.5ms
p999: 8000μs ← Tail latency is 8ms (investigate these!)
─────────────────────────────────────────────────────────────
```

---

## 4. AWS Deployment Strategy

### 4.1 Deployment Options Comparison

| Option | Latency Overhead | Complexity | Best For |
|--------|------------------|------------|----------|
| Bare EC2 | **Lowest** | Medium | ✅ Your use case |
| Docker on EC2 (host networking) | +10-50μs | Low | Also acceptable |
| Docker on EC2 (bridge networking) | +50-200μs | Low | Not recommended |
| ECS/Fargate | +100-500μs + scheduling | High | Not recommended |
| Lambda | +50-500ms cold start | Low | ❌ Never for trading |

#### Why Bare EC2 Wins

```
BARE EC2:
─────────────────────────────────────────────────────────────
Your Go Binary → Linux Kernel → Network Card → Internet
                     │
              No intermediate layers
─────────────────────────────────────────────────────────────

DOCKER (bridge networking):
─────────────────────────────────────────────────────────────
Your Go Binary → Docker veth → Docker bridge → iptables NAT
                                    │
                            Linux Kernel → Network Card → Internet
                                    │
                       +50-200μs per packet
─────────────────────────────────────────────────────────────

DOCKER (host networking):
─────────────────────────────────────────────────────────────
Your Go Binary → Linux Kernel → Network Card → Internet
                     │
     Container uses host's network stack directly
     Overhead: ~10-50μs (minimal)
─────────────────────────────────────────────────────────────
```

### 4.2 EC2 Instance Selection

#### Key Requirements

1. **High single-thread performance**: Your hot path is mostly single-threaded
2. **Enhanced networking (ENA)**: Lower network latency
3. **Consistent performance**: No noisy neighbors on compute-optimized instances

#### Recommended Instances

| Instance | vCPUs | RAM | Network | Cost (us-east-2) | Notes |
|----------|-------|-----|---------|------------------|-------|
| **c6i.large** | 2 | 4GB | Up to 12.5 Gbps | ~$0.085/hr | Best value |
| **c6i.xlarge** | 4 | 8GB | Up to 12.5 Gbps | ~$0.17/hr | Recommended |
| **c7i.large** | 2 | 4GB | Up to 12.5 Gbps | ~$0.089/hr | Newer generation |
| **c7i.xlarge** | 4 | 8GB | Up to 12.5 Gbps | ~$0.178/hr | Best performance |

#### Why C-series (Compute Optimized)?

- **Highest clock speed**: Up to 3.5GHz turbo
- **Best single-thread performance**: Critical for your use case
- **Intel Ice Lake/Sapphire Rapids**: Latest microarchitecture
- **Enhanced networking included**: No extra cost

#### Instances to AVOID

| Instance Type | Why to Avoid |
|---------------|--------------|
| t3, t4g (burstable) | CPU throttling when credits depleted |
| m-series (general purpose) | Paying for balanced resources you don't need |
| r-series (memory optimized) | Paying for RAM you don't need |
| Graviton (ARM) | Go compiles for ARM, but x86 has better single-thread |

### 4.3 EC2 Configuration

#### Launch Configuration

```bash
# Recommended launch parameters

# Instance type
INSTANCE_TYPE="c6i.xlarge"

# AMI: Amazon Linux 2023 (latest)
AMI_ID="ami-0c7217cdde317cfec"  # us-east-2, verify current

# Placement: Cluster placement group for consistent network latency
PLACEMENT_GROUP="arbitrage-cluster"

# Network: Enhanced networking is automatic on c6i

# Storage: gp3 for consistent IOPS (if you need logging)
ROOT_VOLUME_SIZE=20
ROOT_VOLUME_TYPE="gp3"
ROOT_VOLUME_IOPS=3000
```

#### User Data Script (Instance Setup)

```bash
#!/bin/bash
# EC2 user data script for arbitrage bot

# Update system
dnf update -y

# Install monitoring tools
dnf install -y htop iotop perf

# Kernel tuning for low latency
cat >> /etc/sysctl.conf << 'EOF'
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
EOF

# Apply sysctl settings
sysctl -p

# Set CPU governor to performance mode (if supported)
echo performance | tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor 2>/dev/null || true

# Create application directory
mkdir -p /opt/arbitrage-bot
chown ec2-user:ec2-user /opt/arbitrage-bot
```

### 4.4 Deployment Script

```bash
#!/bin/bash
# deploy.sh - Deploy arbitrage bot to EC2

set -e

EC2_HOST="ec2-user@your-ec2-ip"
REMOTE_DIR="/opt/arbitrage-bot"
BINARY_NAME="arbitrage-bot"

echo "Building binary..."
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w" \
    -o "bin/${BINARY_NAME}" \
    ./cmd/main.go

echo "Uploading binary..."
scp "bin/${BINARY_NAME}" "${EC2_HOST}:${REMOTE_DIR}/"
scp envs/config.yaml "${EC2_HOST}:${REMOTE_DIR}/"

echo "Restarting service..."
ssh "${EC2_HOST}" << 'EOF'
    sudo systemctl restart arbitrage-bot
EOF

echo "Deployment complete!"
```

### 4.5 Systemd Service

```ini
# /etc/systemd/system/arbitrage-bot.service

[Unit]
Description=Polymarket Arbitrage Bot
After=network.target

[Service]
Type=simple
User=ec2-user
WorkingDirectory=/opt/arbitrage-bot

# Run with elevated priority
Nice=-20

# Environment
Environment="CONFIG_PATH=/opt/arbitrage-bot/config.yaml"

# The binary
ExecStart=/opt/arbitrage-bot/arbitrage-bot

# Restart on failure
Restart=always
RestartSec=5

# Resource limits
LimitNOFILE=65535
LimitMEMLOCK=infinity

# Logging
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
```

```bash
# Enable and start
sudo systemctl daemon-reload
sudo systemctl enable arbitrage-bot
sudo systemctl start arbitrage-bot

# View logs
journalctl -u arbitrage-bot -f
```

### 4.6 Docker Deployment (Alternative)

If you prefer containerization:

```dockerfile
# Dockerfile
FROM golang:1.22-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w" \
    -o /arbitrage-bot \
    ./cmd/main.go

FROM alpine:latest

# Install CA certificates for HTTPS
RUN apk --no-cache add ca-certificates

WORKDIR /app
COPY --from=builder /arbitrage-bot .
COPY envs/config.yaml ./config.yaml

ENV CONFIG_PATH=/app/config.yaml

# Run as non-root
RUN adduser -D -u 1000 appuser
USER appuser

ENTRYPOINT ["./arbitrage-bot"]
```

```yaml
# docker-compose.yml
version: '3.8'

services:
  arbitrage-bot:
    build: .
    # CRITICAL: Use host networking to eliminate container network overhead
    network_mode: "host"
    environment:
      - CONFIG_PATH=/app/config.yaml
    volumes:
      - ./envs/config.yaml:/app/config.yaml:ro
    restart: unless-stopped
    # Run with elevated priority
    cap_add:
      - SYS_NICE
```

---

## 5. Polymarket Infrastructure Discovery

### 5.1 Why Origin Location Matters

Your 1.3ms ping was to **Cloudflare's edge**, not Polymarket's origin servers:

```
YOUR INITIAL TEST:
┌──────────────┐    1.3ms    ┌─────────────────┐
│ AWS us-west  │────────────→│ Cloudflare Edge │ (San Jose)
│ (San Jose)   │             └─────────────────┘
└──────────────┘                     ↓
                                   ??? ms
                                     ↓
                             ┌─────────────────┐
                             │   Polymarket    │
                             │   Origin Server │ (Location unknown)
                             └─────────────────┘
```

For **cached content**, Cloudflare serves from edge (1.3ms). For **API calls** (orders, live data), requests go to origin.

### 5.2 Evidence: Polymarket is Likely in us-east-2

| Evidence Type | Finding |
|---------------|---------|
| S3 Bucket | `polymarket-upload.s3.us-east-2.amazonaws.com` |
| Asset Storage | All images, icons, PDFs hosted in Ohio region |
| Industry Pattern | Companies typically colocate S3 with compute |

### 5.3 How to Verify Origin Location

#### Test from Multiple AWS Regions

Create small test instances in different regions and measure actual API latency:

```go
// tools/latency_test.go
package main

import (
    "crypto/tls"
    "fmt"
    "io"
    "net/http"
    "sort"
    "time"
)

func main() {
    // Use an endpoint that MUST hit the origin (add cache-busting param)
    baseEndpoint := "https://clob.polymarket.com/markets"

    client := &http.Client{
        Transport: &http.Transport{
            TLSClientConfig:     &tls.Config{},
            MaxIdleConns:        10,
            MaxIdleConnsPerHost: 10,
        },
        Timeout: 10 * time.Second,
    }

    // Warm up connection (TLS handshake)
    warmupURL := baseEndpoint + "?_t=warmup"
    resp, _ := client.Get(warmupURL)
    if resp != nil {
        io.Copy(io.Discard, resp.Body)
        resp.Body.Close()
    }

    // Allow connection to stabilize
    time.Sleep(500 * time.Millisecond)

    var latencies []time.Duration

    fmt.Println("Testing origin latency (10 requests)...")
    fmt.Println("(Cache-busting enabled to ensure origin hit)")
    fmt.Println()

    for i := 0; i < 10; i++ {
        // Cache-busting query parameter
        url := fmt.Sprintf("%s?_t=%d", baseEndpoint, time.Now().UnixNano())

        start := time.Now()
        resp, err := client.Get(url)
        elapsed := time.Since(start)

        if err != nil {
            fmt.Printf("  Request %2d: ERROR - %v\n", i+1, err)
            continue
        }
        io.Copy(io.Discard, resp.Body)
        resp.Body.Close()

        latencies = append(latencies, elapsed)
        fmt.Printf("  Request %2d: %v\n", i+1, elapsed)

        time.Sleep(200 * time.Millisecond)
    }

    if len(latencies) > 0 {
        sort.Slice(latencies, func(i, j int) bool {
            return latencies[i] < latencies[j]
        })

        fmt.Println()
        fmt.Println("─── Results ───")
        fmt.Printf("Min:    %v\n", latencies[0])
        fmt.Printf("Median: %v\n", latencies[len(latencies)/2])
        fmt.Printf("Max:    %v\n", latencies[len(latencies)-1])
    }
}
```

#### Quick Test Script

```bash
#!/bin/bash
# test_latency.sh - Run from each AWS region

echo "Testing Polymarket API latency..."
echo "Region: $(curl -s http://169.254.169.254/latest/meta-data/placement/region)"
echo

for i in {1..5}; do
    time_total=$(curl -w "%{time_total}" -o /dev/null -s \
        "https://clob.polymarket.com/markets?_t=$(date +%s%N)")
    echo "Request $i: ${time_total}s"
    sleep 0.5
done
```

### 5.4 Expected Results

If Polymarket's origin is in us-east-2 (Ohio):

| Test From | Expected Latency | Explanation |
|-----------|------------------|-------------|
| us-east-2 (Ohio) | **10-30ms** | Same region as origin |
| us-east-1 (Virginia) | 20-40ms | ~10ms network to Ohio |
| us-west-2 (Oregon) | 60-100ms | ~50ms network to Ohio |
| us-west-1 (N. California) | 70-110ms | ~60ms network to Ohio |

### 5.5 Recommended Action

1. **Spin up t3.micro instances** in us-east-2, us-east-1, and us-west-2 (~$0.01/hr each)
2. **Run the latency test** from each
3. **Compare results** to find lowest latency region
4. **Deploy production bot** in the winning region

**Expected outcome**: us-east-2 will likely have 3-5x better latency than us-west.

---

## 6. Arbitrage Strategies & Transaction Flow

### 6.1 Understanding Polymarket's Hybrid Architecture

Polymarket uses a **hybrid-decentralized CLOB** (Central Limit Order Book):

```
POLYMARKET ARCHITECTURE:
─────────────────────────────────────────────────────────────────────
                    OFF-CHAIN                    ON-CHAIN

┌─────────────┐    ┌─────────────────┐    ┌─────────────────┐
│   Your Bot  │───→│   Polymarket    │───→│    Polygon      │
│             │    │   Operator      │    │   Blockchain    │
└─────────────┘    └─────────────────┘    └─────────────────┘
     │                    │                       │
     │ 1. Sign EIP-712    │ 2. Match orders      │ 3. Settle trades
     │    orders          │    off-chain         │    on-chain
     │                    │                       │
     └────────────────────┴───────────────────────┘

KEY INSIGHT: For standard CLOB orders, YOU don't submit blockchain
transactions - the OPERATOR does. Your latency battle is with
Polymarket's API, not the blockchain.
─────────────────────────────────────────────────────────────────────
```

### 6.2 Two Types of Arbitrage Opportunities

#### Type 1: CLOB Price Arbitrage (Operator Submits Txs)

When prices are mispriced on the CLOB itself:

```
Scenario: YES is underpriced
─────────────────────────────────────────────────────────────────────
CLOB State: YES @ $0.45, NO @ $0.50
True value: YES should be $0.55

Strategy:
1. Submit buy order for YES @ $0.45 via CLOB API
2. Operator matches your order
3. Operator submits settlement tx to Polygon
4. Hold YES token, sell later when price corrects

Your action: API call only (no blockchain tx from you)
─────────────────────────────────────────────────────────────────────
```

#### Type 2: Mint Arbitrage (YOU Submit Txs)

When YES + NO prices exceed $1.00:

```
MINT ARBITRAGE FLOW:
─────────────────────────────────────────────────────────────────────
CLOB State: YES @ $0.55 + NO @ $0.52 = $1.07 (7% profit potential)

1. [YOU → Polygon]  splitPosition($100 USDC)  ─→  100 YES + 100 NO tokens
2. [YOU → CLOB]     Sell 100 YES @ $0.55      ─→  $55
3. [YOU → CLOB]     Sell 100 NO  @ $0.52      ─→  $52
                                                   ─────
   Gross: $107 - $100 = $7 profit
   Net:   $7 - gas fees (~$0.01) - slippage
─────────────────────────────────────────────────────────────────────

CRITICAL: Step 1 requires YOU to submit a blockchain transaction!
This is where fast tx submission matters.
```

#### Type 3: Merge Arbitrage (YOU Submit Txs)

When YES + NO prices are below $1.00:

```
MERGE ARBITRAGE FLOW:
─────────────────────────────────────────────────────────────────────
CLOB State: YES @ $0.45 + NO @ $0.48 = $0.93 (7% profit potential)

1. [YOU → CLOB]     Buy 100 YES @ $0.45       ─→  -$45
2. [YOU → CLOB]     Buy 100 NO  @ $0.48       ─→  -$48
3. [YOU → Polygon]  mergePositions(100)       ─→  $100 USDC returned
                                                   ─────
   Gross: $100 - $93 = $7 profit
   Net:   $7 - gas fees (~$0.01) - slippage
─────────────────────────────────────────────────────────────────────
```

### 6.3 Conditional Token Framework (CTF) Contracts

#### Key Contract Addresses (Polygon Mainnet)

```go
const (
    // Conditional Token Framework - the "token factory"
    CTFAddress = "0x4D97DCd97eC945f40cF65F87097ACe5EA0476045"

    // USDC.e on Polygon (collateral token)
    USDCAddress = "0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174"

    // Polymarket Exchange Contract
    ExchangeAddress = "0x4bFb41d5B3570DeFd03C39a9A4D8dE6Bd8B8982E"

    // Neg Risk CTF Adapter (for multi-outcome markets)
    NegRiskAdapterAddress = "0xd91E80cF2E7be2e162c6513ceD06f1dD0dA35296"
)
```

#### splitPosition Function (Mint Tokens)

```go
// CTF Contract ABI for splitPosition
// Converts USDC collateral into YES + NO outcome tokens

func (ctf *ConditionalTokens) SplitPosition(
    opts *bind.TransactOpts,
    collateralToken common.Address,  // USDC address
    parentCollectionId [32]byte,     // Always bytes32(0) for Polymarket
    conditionId [32]byte,            // Market's condition ID
    partition []*big.Int,            // [1, 2] for binary markets
    amount *big.Int,                 // Amount in USDC (6 decimals)
) (*types.Transaction, error)
```

#### mergePositions Function (Redeem Tokens)

```go
// CTF Contract ABI for mergePositions
// Burns YES + NO tokens to recover USDC collateral

func (ctf *ConditionalTokens) MergePositions(
    opts *bind.TransactOpts,
    collateralToken common.Address,  // USDC address
    parentCollectionId [32]byte,     // Always bytes32(0)
    conditionId [32]byte,            // Market's condition ID
    partition []*big.Int,            // [1, 2] for binary markets
    amount *big.Int,                 // Amount to merge
) (*types.Transaction, error)
```

### 6.4 Gas Costs for CTF Operations

| Operation | Gas Used | Cost @ 50 gwei | Cost @ 100 gwei |
|-----------|----------|----------------|-----------------|
| USDC Approve | ~46,000 | ~$0.002 | ~$0.004 |
| splitPosition | ~100,000-120,000 | ~$0.005 | ~$0.01 |
| mergePositions | ~80,000-100,000 | ~$0.004 | ~$0.008 |
| **Total Mint Arb** | ~150,000 | **~$0.007** | **~$0.014** |
| **Total Merge Arb** | ~130,000 | **~$0.006** | **~$0.012** |

At current Polygon gas prices (30-100 gwei), CTF operations cost **$0.005-0.02**.

### 6.5 The Race Condition Problem

For mint/merge arbitrage, you're competing with other bots:

```
TIME ───────────────────────────────────────────────────────────────→

You see opportunity:        Other bots see it too:
YES=$0.55 + NO=$0.52        YES=$0.55 + NO=$0.52
        │                           │
        ▼                           ▼
Submit splitPosition        Submit splitPosition
        │                           │
        ▼                           ▼
   [POLYGON MEMPOOL - WHO GETS INCLUDED FIRST?]
        │
        ▼
Winner mints tokens → sells on CLOB → prices normalize
        │
        ▼
Losers: opportunity gone, wasted gas if tx still executes
```

**The competition is on:**
1. **Detection speed**: Who sees the mispricing first
2. **Transaction preparation**: Who builds and signs the tx fastest
3. **Network propagation**: Whose tx reaches validators first
4. **Gas price**: Higher gas = higher priority in block

---

## 7. Polygon Blockchain Architecture

### 7.1 Current Architecture (December 2025)

Unlike Ethereum, **Polygon does NOT have Proposer-Builder Separation (PBS)**. It uses a two-layer architecture:

```
POLYGON PoS ARCHITECTURE:
─────────────────────────────────────────────────────────────────────
                    ┌─────────────────────────────────┐
                    │          HEIMDALL               │
                    │    (Consensus Layer)            │
                    │                                 │
                    │  • Built on CometBFT (Cosmos)   │
                    │  • Validator coordination       │
                    │  • Milestone voting             │
                    │  • 1-2 second block time        │
                    │  • Checkpoints to Ethereum      │
                    └────────────────┬────────────────┘
                                     │
                    ┌────────────────▼────────────────┐
                    │            BOR                  │
                    │    (Execution Layer)            │
                    │                                 │
                    │  • Block production             │
                    │  • Transaction execution        │
                    │  • EVM compatibility            │
                    │  • ~2 second block time         │
                    └─────────────────────────────────┘
─────────────────────────────────────────────────────────────────────
```

### 7.2 Key Metrics (Post-Heimdall v2 - July 2025)

| Metric | Before Heimdall v2 | After Heimdall v2 |
|--------|-------------------|-------------------|
| Finality | ~90 seconds | **~5 seconds** |
| Block time (Heimdall) | Variable | 1-2 seconds |
| Block time (Bor) | ~2 seconds | ~2 seconds |
| Max reorg depth | Unbounded | **2 blocks** |
| Target TPS | ~100 | 1,000+ (5,000+ by end 2025) |

### 7.3 Finality Model

```
POLYGON FINALITY TIMELINE:
─────────────────────────────────────────────────────────────────────
t=0s     Transaction submitted to mempool
t=2s     Included in Bor block (probabilistic finality)
t=2-5s   Milestone voted by Heimdall validators (deterministic finality)
         ↑
         └─ Your transaction is now FINAL and irreversible

t=256+   Checkpoint submitted to Ethereum (L1 security)
         blocks
─────────────────────────────────────────────────────────────────────

For arbitrage purposes:
• After ~5 seconds: Safe to consider transaction final
• Block reorgs limited to 2 blocks max
• No need to wait for Ethereum checkpoint
```

### 7.4 December 2025: Madhugiri Hardfork

Recent improvements:
- **33% throughput increase**
- Simplified block time adjustments
- Targeting **1-second blocks** by end of 2025
- Path to **100,000 TPS** (Gigagas) in 2026

### 7.5 MEV on Polygon

#### No Native PBS

Unlike Ethereum (which uses MEV-Boost), Polygon doesn't have protocol-level PBS. Block producers (validators) have full control over transaction ordering within their blocks.

#### Marlin MEV-Bor (Optional)

Marlin provides a Flashbots-style MEV solution for Polygon:

```
MARLIN MEV-BOR ARCHITECTURE:
─────────────────────────────────────────────────────────────────────
┌─────────────┐     ┌─────────────────┐     ┌─────────────────┐
│  Searcher   │────→│  Marlin Relay   │────→│  MEV-Bor        │
│  (Your Bot) │     │  (Private)      │     │  Validator      │
└─────────────┘     └─────────────────┘     └─────────────────┘
      │                    │                        │
      │ Submit bundle      │ Validate & forward     │ Include in block
      │ via RPC            │ to next validator      │ if profitable
─────────────────────────────────────────────────────────────────────
```

**Marlin MEV-Bor Details:**
- Relay endpoint: `https://bor.txrelay.marlin.org/`
- Max 5 transactions per bundle
- 2.5M gas limit per bundle
- Only `eth_sendBundle` supported (no simulation)
- Unknown validator adoption in 2025

**Limitation for Mint Arbitrage:**
CLOB orders are off-chain, so you **cannot** bundle the mint tx with sell orders atomically. The flow must be:
1. Submit mint tx to blockchain
2. Wait for confirmation (~2-5 seconds)
3. Submit sell orders to CLOB (separate action)

---

## 8. Fast Blockchain Transaction Submission

### 8.1 Strategy Overview

For mint/merge arbitrage, optimize the blockchain transaction path:

```
TRANSACTION LIFECYCLE:
─────────────────────────────────────────────────────────────────────
1. BUILD     → Construct transaction with optimal gas
2. SIGN      → Sign with private key (pre-compute when possible)
3. BROADCAST → Submit to multiple RPC endpoints simultaneously
4. PROPAGATE → Transaction spreads through P2P network
5. INCLUDE   → Validator includes in next block
6. FINALIZE  → Heimdall finalizes the block
─────────────────────────────────────────────────────────────────────

Optimization targets:
• Steps 1-2: Minimize with pre-computation
• Step 3: Multi-RPC broadcast
• Step 4: Use fast propagation networks (bloXroute)
• Step 5: Higher gas price = higher priority
```

### 8.2 Multi-RPC Broadcast Implementation

Submit to multiple RPC endpoints simultaneously for fastest propagation:

```go
package blockchain

import (
    "context"
    "sync"

    "github.com/ethereum/go-ethereum/core/types"
    "github.com/ethereum/go-ethereum/ethclient"
)

// RPCEndpoints for Polygon Mainnet (ordered by typical latency)
var PolygonRPCEndpoints = []string{
    // Tier 1: Fastest / Premium
    "https://polygon-mainnet.g.alchemy.com/v2/YOUR_KEY",
    "https://polygon.rpc.blxrbdn.com",  // bloXroute BDN

    // Tier 2: Fast / Reliable
    "https://polygon-bor-rpc.publicnode.com",
    "https://polygon.llamarpc.com",
    "https://rpc.ankr.com/polygon",

    // Tier 3: Fallback
    "https://polygon-rpc.com",
}

type MultiRPCClient struct {
    clients []*ethclient.Client
    mu      sync.RWMutex
}

func NewMultiRPCClient(endpoints []string) (*MultiRPCClient, error) {
    clients := make([]*ethclient.Client, 0, len(endpoints))

    for _, endpoint := range endpoints {
        client, err := ethclient.Dial(endpoint)
        if err != nil {
            // Log warning but continue with other endpoints
            continue
        }
        clients = append(clients, client)
    }

    if len(clients) == 0 {
        return nil, fmt.Errorf("no RPC endpoints available")
    }

    return &MultiRPCClient{clients: clients}, nil
}

// BroadcastTransaction submits to ALL endpoints simultaneously
// Returns on first success (fastest endpoint wins)
func (m *MultiRPCClient) BroadcastTransaction(
    ctx context.Context,
    tx *types.Transaction,
) error {
    var wg sync.WaitGroup
    successChan := make(chan struct{}, 1)
    errorsChan := make(chan error, len(m.clients))

    m.mu.RLock()
    clients := m.clients
    m.mu.RUnlock()

    for _, client := range clients {
        wg.Add(1)
        go func(c *ethclient.Client) {
            defer wg.Done()

            err := c.SendTransaction(ctx, tx)
            if err == nil {
                // Signal success (non-blocking)
                select {
                case successChan <- struct{}{}:
                default:
                }
            } else {
                errorsChan <- err
            }
        }(client)
    }

    // Wait for completion in background
    go func() {
        wg.Wait()
        close(successChan)
        close(errorsChan)
    }()

    // Return on first success or context cancellation
    select {
    case <-successChan:
        return nil
    case <-ctx.Done():
        return ctx.Err()
    }
}
```

### 8.3 bloXroute BDN for Faster Propagation

bloXroute's Blockchain Distribution Network propagates transactions faster than standard P2P:

```go
package blockchain

import (
    "encoding/json"
    "fmt"

    "github.com/valyala/fasthttp"
)

type BloXrouteClient struct {
    client   *fasthttp.Client
    endpoint string
    authKey  string
}

func NewBloXrouteClient(authKey string) *BloXrouteClient {
    return &BloXrouteClient{
        client: &fasthttp.Client{
            MaxConnsPerHost:     10,
            MaxIdleConnDuration: 30 * time.Second,
        },
        endpoint: "https://polygon.rpc.blxrbdn.com",
        authKey:  authKey,
    }
}

func (b *BloXrouteClient) SendRawTransaction(rawTx []byte) (string, error) {
    req := fasthttp.AcquireRequest()
    defer fasthttp.ReleaseRequest(req)

    resp := fasthttp.AcquireResponse()
    defer fasthttp.ReleaseResponse(resp)

    req.SetRequestURI(b.endpoint)
    req.Header.SetMethod("POST")
    req.Header.SetContentType("application/json")

    if b.authKey != "" {
        req.Header.Set("Authorization", b.authKey)
    }

    // JSON-RPC request
    rpcReq := map[string]interface{}{
        "jsonrpc": "2.0",
        "method":  "eth_sendRawTransaction",
        "params":  []string{fmt.Sprintf("0x%x", rawTx)},
        "id":      1,
    }

    body, _ := json.Marshal(rpcReq)
    req.SetBody(body)

    if err := b.client.Do(req, resp); err != nil {
        return "", err
    }

    // Parse response for tx hash
    var result struct {
        Result string `json:"result"`
        Error  *struct {
            Message string `json:"message"`
        } `json:"error"`
    }

    if err := json.Unmarshal(resp.Body(), &result); err != nil {
        return "", err
    }

    if result.Error != nil {
        return "", fmt.Errorf("RPC error: %s", result.Error.Message)
    }

    return result.Result, nil
}
```

### 8.4 Complete Mint Arbitrage Implementation

```go
package arbitrage

import (
    "context"
    "math/big"
    "sync"
    "time"

    "github.com/ethereum/go-ethereum/accounts/abi/bind"
    "github.com/ethereum/go-ethereum/common"
    "github.com/ethereum/go-ethereum/core/types"
    "go.uber.org/zap"
)

type MintArbitrage struct {
    // Blockchain clients
    multiRPC    *MultiRPCClient
    mainClient  *ethclient.Client

    // Contracts
    ctf         *ConditionalTokens
    usdc        *ERC20

    // Configuration
    privateKey  *ecdsa.PrivateKey
    address     common.Address
    chainID     *big.Int

    // Pre-approved state
    approved    bool

    // CLOB client
    clob        *PolymarketCLOBClient

    // Logging
    logger      *zap.Logger
}

// PreApproveUSDC sets max approval (run once at startup)
func (m *MintArbitrage) PreApproveUSDC(ctx context.Context) error {
    maxUint256 := new(big.Int).Sub(
        new(big.Int).Lsh(big.NewInt(1), 256),
        big.NewInt(1),
    )

    auth, err := m.createTransactOpts(ctx)
    if err != nil {
        return err
    }

    tx, err := m.usdc.Approve(auth, common.HexToAddress(CTFAddress), maxUint256)
    if err != nil {
        return err
    }

    // Wait for confirmation
    receipt, err := bind.WaitMined(ctx, m.mainClient, tx)
    if err != nil {
        return err
    }

    if receipt.Status != 1 {
        return fmt.Errorf("approval transaction failed")
    }

    m.approved = true
    m.logger.Info("USDC approval confirmed",
        zap.String("tx_hash", tx.Hash().Hex()),
    )

    return nil
}

// ExecuteMintArbitrage performs the complete mint arbitrage flow
func (m *MintArbitrage) ExecuteMintArbitrage(
    ctx context.Context,
    market *Market,
    amount *big.Int,  // Amount in USDC (6 decimals)
) error {
    startTime := time.Now()

    // 1. Verify opportunity still exists
    yesAsk, noAsk := market.GetBestAsks()
    totalAsk := yesAsk + noAsk

    if totalAsk <= 1.0 {
        return fmt.Errorf("opportunity gone: YES+NO = %.4f", totalAsk)
    }

    profitBps := (totalAsk - 1.0) * 10000
    m.logger.Info("Mint arbitrage opportunity",
        zap.String("market", market.ID),
        zap.Float64("yes_ask", yesAsk),
        zap.Float64("no_ask", noAsk),
        zap.Float64("profit_bps", profitBps),
    )

    // 2. Build mint transaction with optimal gas
    auth, err := m.createTransactOptsWithPriority(ctx)
    if err != nil {
        return err
    }

    // 3. Create the splitPosition transaction
    tx, err := m.ctf.SplitPosition(
        auth,
        common.HexToAddress(USDCAddress),
        [32]byte{},  // parentCollectionId = 0
        market.ConditionID,
        []*big.Int{big.NewInt(1), big.NewInt(2)},  // Binary partition
        amount,
    )
    if err != nil {
        return fmt.Errorf("failed to create split tx: %w", err)
    }

    m.logger.Info("Mint transaction created",
        zap.String("tx_hash", tx.Hash().Hex()),
        zap.Uint64("gas_limit", tx.Gas()),
        zap.String("gas_price", tx.GasPrice().String()),
    )

    // 4. Broadcast to all RPC endpoints simultaneously
    broadcastCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
    defer cancel()

    if err := m.multiRPC.BroadcastTransaction(broadcastCtx, tx); err != nil {
        return fmt.Errorf("broadcast failed: %w", err)
    }

    // 5. Optimistically prepare CLOB sell orders while waiting
    // Sign orders NOW so they're ready to submit instantly
    yesSellOrder := m.clob.PrepareSignedOrder(market, "YES", yesAsk*0.999, amount)
    noSellOrder := m.clob.PrepareSignedOrder(market, "NO", noAsk*0.999, amount)

    // 6. Wait for mint confirmation (with timeout)
    confirmCtx, confirmCancel := context.WithTimeout(ctx, 30*time.Second)
    defer confirmCancel()

    receipt, err := bind.WaitMined(confirmCtx, m.mainClient, tx)
    if err != nil {
        return fmt.Errorf("mint confirmation failed: %w", err)
    }

    if receipt.Status != 1 {
        return fmt.Errorf("mint transaction reverted")
    }

    mintDuration := time.Since(startTime)
    m.logger.Info("Mint confirmed",
        zap.String("tx_hash", tx.Hash().Hex()),
        zap.Uint64("block", receipt.BlockNumber.Uint64()),
        zap.Duration("duration", mintDuration),
    )

    // 7. IMMEDIATELY submit sell orders to CLOB (parallel)
    var wg sync.WaitGroup
    var sellErrors []error
    var sellMu sync.Mutex

    wg.Add(2)

    go func() {
        defer wg.Done()
        if err := m.clob.SubmitOrder(yesSellOrder); err != nil {
            sellMu.Lock()
            sellErrors = append(sellErrors, fmt.Errorf("YES sell failed: %w", err))
            sellMu.Unlock()
        }
    }()

    go func() {
        defer wg.Done()
        if err := m.clob.SubmitOrder(noSellOrder); err != nil {
            sellMu.Lock()
            sellErrors = append(sellErrors, fmt.Errorf("NO sell failed: %w", err))
            sellMu.Unlock()
        }
    }()

    wg.Wait()

    totalDuration := time.Since(startTime)
    m.logger.Info("Mint arbitrage complete",
        zap.Duration("total_duration", totalDuration),
        zap.Int("sell_errors", len(sellErrors)),
    )

    if len(sellErrors) > 0 {
        return fmt.Errorf("sell orders failed: %v", sellErrors)
    }

    return nil
}

// createTransactOptsWithPriority creates transaction options with gas premium
func (m *MintArbitrage) createTransactOptsWithPriority(ctx context.Context) (*bind.TransactOpts, error) {
    // Get current gas price
    gasPrice, err := m.mainClient.SuggestGasPrice(ctx)
    if err != nil {
        return nil, err
    }

    // Add 50% premium for priority (adjust based on competition)
    priorityGas := new(big.Int).Mul(gasPrice, big.NewInt(150))
    priorityGas.Div(priorityGas, big.NewInt(100))

    auth, err := bind.NewKeyedTransactorWithChainID(m.privateKey, m.chainID)
    if err != nil {
        return nil, err
    }

    auth.Context = ctx
    auth.GasPrice = priorityGas
    auth.GasLimit = 150000  // splitPosition typically uses ~100-120k

    return auth, nil
}
```

### 8.5 RPC Provider Comparison

| Provider | Avg Latency (US) | Features | Cost |
|----------|------------------|----------|------|
| **QuickNode** | ~45ms | Fastest, good tooling | ~$10/1M calls |
| **Alchemy** | ~115ms | Best debugging | ~$10/1M calls |
| **bloXroute** | ~50ms | Fast propagation BDN | $300/month |
| **Chainstack** | ~78ms (EU) | Good EU coverage | ~$8/1M calls |
| **Ankr** | ~160ms | Free tier available | Free-$10/1M |
| **PublicNode** | Variable | Free, rate limited | Free |

**Recommendation**: Use QuickNode or Alchemy as primary, bloXroute for fast propagation, and public nodes as fallbacks.

### 8.6 Gas Price Strategy

```go
// GasPriceStrategy determines optimal gas price based on urgency
type GasPriceStrategy int

const (
    GasNormal GasPriceStrategy = iota    // 1.0x suggested
    GasFast                               // 1.2x suggested
    GasUrgent                             // 1.5x suggested
    GasAggressive                         // 2.0x suggested
)

func (m *MintArbitrage) getGasPrice(
    ctx context.Context,
    strategy GasPriceStrategy,
) (*big.Int, error) {
    suggested, err := m.mainClient.SuggestGasPrice(ctx)
    if err != nil {
        return nil, err
    }

    multipliers := map[GasPriceStrategy]int64{
        GasNormal:     100,
        GasFast:       120,
        GasUrgent:     150,
        GasAggressive: 200,
    }

    multiplier := multipliers[strategy]
    result := new(big.Int).Mul(suggested, big.NewInt(multiplier))
    result.Div(result, big.NewInt(100))

    return result, nil
}
```

### 8.7 Transaction Timing Analysis

```
MINT ARBITRAGE TIMELINE:
─────────────────────────────────────────────────────────────────────
t=0ms      Detect opportunity (YES+NO > 1.00)
t=1ms      Build splitPosition transaction
t=2ms      Sign transaction
t=3ms      Broadcast to all RPCs
t=10-50ms  Transaction reaches validators (network propagation)
t=2000ms   Transaction included in Bor block (~2s block time)
t=2000-5000ms  Heimdall finalizes block
t=5001ms   Submit CLOB sell orders
t=5010ms   Sell orders matched
─────────────────────────────────────────────────────────────────────

RISK WINDOW: Between t=0 and t=5000ms:
• Prices can change on CLOB
• Other bots may execute same arbitrage
• Your mint succeeds but sells may fail

MITIGATION:
• Pre-sign sell orders while waiting for mint
• Use aggressive limit prices (slightly below best ask)
• Monitor for price changes, abort if spread closes
```

### 8.8 Marlin MEV-Bor Bundles (Optional)

If you want to try Marlin's bundle system (unknown validator adoption):

```go
package mev

import (
    "encoding/json"
    "fmt"

    "github.com/ethereum/go-ethereum/common/hexutil"
    "github.com/valyala/fasthttp"
)

const MarlinRelayURL = "https://bor.txrelay.marlin.org/"

type MarlinClient struct {
    client *fasthttp.Client
}

type Bundle struct {
    Txs         []string `json:"txs"`         // Signed raw transactions (hex)
    BlockNumber string   `json:"blockNumber"` // Target block (hex)
}

func (m *MarlinClient) SendBundle(
    signedTxs [][]byte,
    targetBlock uint64,
) error {
    // Convert to hex strings
    txHexes := make([]string, len(signedTxs))
    for i, tx := range signedTxs {
        txHexes[i] = hexutil.Encode(tx)
    }

    bundle := Bundle{
        Txs:         txHexes,
        BlockNumber: hexutil.EncodeUint64(targetBlock),
    }

    rpcReq := map[string]interface{}{
        "jsonrpc": "2.0",
        "method":  "eth_sendBundle",  // Note: mev namespace on mev-bor
        "params":  []interface{}{bundle},
        "id":      1,
    }

    body, _ := json.Marshal(rpcReq)

    req := fasthttp.AcquireRequest()
    defer fasthttp.ReleaseRequest(req)

    resp := fasthttp.AcquireResponse()
    defer fasthttp.ReleaseResponse(resp)

    req.SetRequestURI(MarlinRelayURL)
    req.Header.SetMethod("POST")
    req.Header.SetContentType("application/json")
    req.SetBody(body)

    return m.client.Do(req, resp)
}
```

**Important Limitations:**
- Max 5 transactions per bundle
- 2.5M gas limit per bundle
- No `eth_callBundle` (can't simulate)
- Bundle delivery is "best effort"
- Unknown number of validators running mev-bor

### 8.9 Recommendations Summary

| Priority | Action | Impact |
|----------|--------|--------|
| 1 | **Multi-RPC broadcast** | Fastest propagation to network |
| 2 | **Pre-approve USDC** (max uint256) | Saves 46k gas per mint |
| 3 | **Pre-sign CLOB orders** while waiting | Ready to sell instantly |
| 4 | **Gas price premium** (1.5-2x suggested) | Higher block inclusion priority |
| 5 | **Co-locate in us-east-2** | Lower latency to validators |
| 6 | **bloXroute BDN** | Faster mempool propagation |
| 7 | **Marlin bundles** | Optional, uncertain benefit |

---

## 9. Implementation Checklist

### Phase 1: Foundation (Do First)

- [ ] **Wire up Zap logging** in boot.go
- [ ] **Add easyjson to models**
  - Install: `go install github.com/mailru/easyjson/...@latest`
  - Add `//go:generate easyjson -all` to model files
  - Run: `go generate ./...`
- [ ] **Implement WebSocket client** with gorilla/websocket
- [ ] **Add Prometheus metrics** with microsecond buckets
- [ ] **Build core arbitrage detection logic**

### Phase 2: CLOB Integration

- [ ] **Implement Polymarket CLOB client** (FastHTTP-based)
- [ ] **Implement EIP-712 order signing**
- [ ] **Build order book state management**
- [ ] **Implement price arbitrage detection** (underpriced tokens)
- [ ] **Implement mint/merge arbitrage detection** (YES+NO > 1 or < 1)

### Phase 3: Blockchain Integration (For Mint/Merge Arbitrage)

- [ ] **Generate Go bindings for CTF contract**
  - `abigen --abi=CTF.abi --pkg=contracts --out=ctf.go`
- [ ] **Generate Go bindings for ERC20 (USDC)**
- [ ] **Implement MultiRPCClient** for parallel broadcast
- [ ] **Set up RPC endpoints** (Alchemy, QuickNode, bloXroute)
- [ ] **Implement USDC pre-approval** (max uint256, one-time)
- [ ] **Implement splitPosition wrapper** (mint tokens)
- [ ] **Implement mergePositions wrapper** (redeem tokens)
- [ ] **Implement gas price strategy** (dynamic multiplier)

### Phase 4: Optimization (After Working Prototype)

- [ ] **Profile with pprof** to identify actual bottlenecks
- [ ] **Implement sync.Pool** for hot-path allocations
- [ ] **Implement FastHTTP client** for order placement
- [ ] **Verify TCP_NODELAY** is set on connections
- [ ] **Tune based on metrics** (adjust timeouts, pool sizes)
- [ ] **Pre-sign CLOB orders** while waiting for mint confirmation

### Phase 5: Infrastructure (Deployment)

- [ ] **Test latency from multiple AWS regions** to find optimal location
  - Test from us-east-2 (likely best for Polymarket)
  - Test from us-east-1 (fallback)
  - Test from us-west-2 (comparison)
- [ ] **Launch c6i.xlarge** in best region
- [ ] **Apply kernel tuning** (sysctl settings)
- [ ] **Deploy binary** with systemd service
- [ ] **Set up Prometheus/Grafana** for monitoring
- [ ] **Implement alerting** for anomalies

### Phase 6: Advanced (If Needed)

- [ ] **CPU pinning** for hot-path goroutines
- [ ] **Custom memory allocator** for extreme cases
- [ ] **Connection pre-warming** to maintain hot connections
- [ ] **Geographic redundancy** for failover
- [ ] **Evaluate Marlin MEV-Bor bundles** (test validator adoption)
- [ ] **bloXroute premium subscription** for faster propagation

---

## Appendix A: Key Dependencies

```go
// go.mod additions

require (
    // Already present
    github.com/samber/do/v2 v2.0.0
    go.uber.org/zap v1.27.1
    gopkg.in/yaml.v3 v3.0.1

    // HTTP & WebSocket
    github.com/gorilla/websocket v1.5.1
    github.com/valyala/fasthttp v1.52.0

    // JSON optimization
    github.com/mailru/easyjson v0.7.7

    // Metrics
    github.com/prometheus/client_golang v1.19.0

    // Blockchain / Ethereum
    github.com/ethereum/go-ethereum v1.13.14

    // System utilities
    golang.org/x/sys v0.18.0  // For CPU pinning
)
```

## Appendix B: Contract ABIs

### CTF Contract (Conditional Token Framework)

```json
[
  {
    "name": "splitPosition",
    "type": "function",
    "inputs": [
      {"name": "collateralToken", "type": "address"},
      {"name": "parentCollectionId", "type": "bytes32"},
      {"name": "conditionId", "type": "bytes32"},
      {"name": "partition", "type": "uint256[]"},
      {"name": "amount", "type": "uint256"}
    ],
    "outputs": []
  },
  {
    "name": "mergePositions",
    "type": "function",
    "inputs": [
      {"name": "collateralToken", "type": "address"},
      {"name": "parentCollectionId", "type": "bytes32"},
      {"name": "conditionId", "type": "bytes32"},
      {"name": "partition", "type": "uint256[]"},
      {"name": "amount", "type": "uint256"}
    ],
    "outputs": []
  }
]
```

### Generate Go Bindings

```bash
# Install abigen (part of go-ethereum)
go install github.com/ethereum/go-ethereum/cmd/abigen@latest

# Generate CTF bindings
abigen --abi=abi/CTF.json --pkg=contracts --type=ConditionalTokens --out=internal/contracts/ctf.go

# Generate ERC20 bindings (for USDC)
abigen --abi=abi/ERC20.json --pkg=contracts --type=ERC20 --out=internal/contracts/erc20.go
```

## Appendix C: Quick Reference

### Latency Targets

| Operation | Target | Acceptable | Investigate |
|-----------|--------|------------|-------------|
| WebSocket message parse | <100μs | <500μs | >1ms |
| Arbitrage detection | <50μs | <200μs | >500μs |
| Order placement (e2e) | <5ms | <10ms | >20ms |
| GC pause | <100μs | <500μs | >1ms |

### Key Configuration Values

```yaml
# Aggressive timeouts for low latency
http_client:
  read_timeout: 50ms
  write_timeout: 50ms
  max_conns_per_host: 100

websocket:
  ping_interval: 20s
  read_deadline: 100ms

connection_pool:
  max_idle_conns: 100
  max_idle_time: 30s
```

## Appendix D: Blockchain Quick Reference

### Contract Addresses (Polygon Mainnet)

| Contract | Address | Purpose |
|----------|---------|---------|
| CTF | `0x4D97DCd97eC945f40cF65F87097ACe5EA0476045` | Conditional Token Framework |
| USDC.e | `0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174` | Collateral token |
| Exchange | `0x4bFb41d5B3570DeFd03C39a9A4D8dE6Bd8B8982E` | Polymarket Exchange |
| NegRiskAdapter | `0xd91E80cF2E7be2e162c6513ceD06f1dD0dA35296` | Multi-outcome markets |

### Polygon Network Parameters

| Parameter | Value |
|-----------|-------|
| Chain ID | 137 |
| Block time (Bor) | ~2 seconds |
| Finality (Heimdall v2) | ~5 seconds |
| Max reorg depth | 2 blocks |
| Gas token | MATIC/POL |

### Gas Estimates

| Operation | Gas | Cost @ 50 gwei |
|-----------|-----|----------------|
| USDC Approve | ~46,000 | ~$0.002 |
| splitPosition | ~100,000-120,000 | ~$0.005-0.006 |
| mergePositions | ~80,000-100,000 | ~$0.004-0.005 |

### RPC Endpoints

```go
var PolygonRPCEndpoints = []string{
    // Premium (fastest)
    "https://polygon-mainnet.g.alchemy.com/v2/YOUR_KEY",
    "https://polygon.rpc.blxrbdn.com",  // bloXroute

    // Standard
    "https://polygon-bor-rpc.publicnode.com",
    "https://polygon.llamarpc.com",
    "https://rpc.ankr.com/polygon",

    // Fallback
    "https://polygon-rpc.com",
}
```

### Marlin MEV-Bor

| Parameter | Value |
|-----------|-------|
| Relay URL | `https://bor.txrelay.marlin.org/` |
| Max txs per bundle | 5 |
| Max gas per bundle | 2,500,000 |
| Supported methods | `eth_sendBundle` only |

## Appendix E: Polymarket API Reference

### CLOB Endpoints

| Endpoint | Purpose |
|----------|---------|
| `https://clob.polymarket.com` | Main CLOB API |
| `https://gamma-api.polymarket.com` | Market metadata |
| `wss://ws-subscriptions-clob.polymarket.com/ws/market` | WebSocket feed |

### WebSocket Subscription Format

```json
{
  "type": "subscribe",
  "channel": "book",
  "markets": ["token_id_1", "token_id_2"]
}
```

### Book Update Message Format

```json
{
  "market": "token_id",
  "asset_id": "asset_id",
  "bids": [["price", "size"], ...],
  "asks": [["price", "size"], ...],
  "timestamp": 1234567890,
  "hash": "..."
}
```

---

**Document Version**: 2.0
**Last Updated**: January 2026
**Topics Covered**:
- Library recommendations and analysis
- Low-latency optimization techniques
- AWS deployment strategy
- Polymarket infrastructure discovery
- Arbitrage strategies (CLOB, Mint, Merge)
- Polygon blockchain architecture (Heimdall v2)
- Fast blockchain transaction submission
- Multi-RPC broadcast implementation
- Complete implementation checklist
