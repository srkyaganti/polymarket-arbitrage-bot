package metrics

import (
	"runtime"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// MicrosecondBuckets for latency-sensitive operations
// 100μs, 250μs, 500μs, 1ms, 2.5ms, 5ms, 10ms, 25ms, 50ms
var MicrosecondBuckets = []float64{100, 250, 500, 1000, 2500, 5000, 10000, 25000, 50000}

// Finer buckets for JSON parsing
var ParseBuckets = []float64{10, 25, 50, 100, 250, 500, 1000, 2500, 5000}

// WebSocket metrics
var (
	WSMessagesReceived = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "ws_messages_received_total",
			Help: "Total WebSocket messages received",
		},
		[]string{"type"}, // "book_update", "trade", "heartbeat", "error"
	)

	WSMessageLatency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "ws_message_processing_microseconds",
			Help:    "WebSocket message processing latency in microseconds",
			Buckets: MicrosecondBuckets,
		},
		[]string{"type"},
	)

	WSConnectionStatus = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "ws_connection_status",
			Help: "WebSocket connection status (1=connected, 0=disconnected)",
		},
	)

	WSReconnections = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "ws_reconnections_total",
			Help: "Total WebSocket reconnection attempts",
		},
	)
)

// Arbitrage metrics
var (
	ArbitrageOpportunities = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "arbitrage_opportunities_total",
			Help: "Total arbitrage opportunities detected",
		},
		[]string{"type", "profitable"}, // type: "price", "mint", "merge"; profitable: "true", "false"
	)

	ArbitrageSpread = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "arbitrage_spread",
			Help: "Current arbitrage spread (for mint: sum of asks, for merge: 1 - sum of bids)",
		},
		[]string{"market", "type"},
	)

	ArbitrageProfitBps = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "arbitrage_profit_bps",
			Help:    "Arbitrage profit in basis points (100 bps = 1%)",
			Buckets: []float64{10, 25, 50, 100, 200, 500, 1000, 2000},
		},
		[]string{"type"},
	)
)

// Order metrics
var (
	OrdersPlaced = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "orders_placed_total",
			Help: "Total orders placed",
		},
		[]string{"market", "side", "status"}, // side: "buy", "sell"; status: "success", "failed", "timeout"
	)

	OrderLatency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "order_latency_microseconds",
			Help:    "Order placement latency in microseconds",
			Buckets: MicrosecondBuckets,
		},
		[]string{"outcome"}, // "success", "error", "timeout"
	)

	OrderBookDepth = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "orderbook_depth",
			Help: "Current order book depth (number of price levels)",
		},
		[]string{"market", "side"}, // side: "bid", "ask"
	)
)

// Blockchain metrics
var (
	BlockchainTransactions = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "blockchain_transactions_total",
			Help: "Total blockchain transactions submitted",
		},
		[]string{"type", "status"}, // type: "mint", "merge", "approve"; status: "success", "failed", "pending"
	)

	BlockchainTxLatency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "blockchain_tx_latency_milliseconds",
			Help:    "Blockchain transaction confirmation latency in milliseconds",
			Buckets: []float64{100, 500, 1000, 2000, 5000, 10000, 20000, 30000},
		},
		[]string{"type"},
	)

	BlockchainGasUsed = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "blockchain_gas_used",
			Help:    "Gas used by blockchain transactions",
			Buckets: []float64{50000, 75000, 100000, 125000, 150000, 200000, 300000},
		},
		[]string{"type"},
	)
)

// JSON parsing metrics
var (
	JSONParseLatency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "json_parse_latency_microseconds",
			Help:    "JSON parsing latency in microseconds",
			Buckets: ParseBuckets,
		},
		[]string{"struct_type"}, // "book_update", "market", etc.
	)
)

// System metrics
var (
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

	GCPauseMicroseconds = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "gc_pause_microseconds",
			Help:    "GC pause duration in microseconds",
			Buckets: []float64{10, 50, 100, 500, 1000, 5000, 10000},
		},
	)
)

// Helper functions for recording latencies

// Timer helps measure operation latency
type Timer struct {
	start time.Time
}

// NewTimer creates a new timer
func NewTimer() *Timer {
	return &Timer{start: time.Now()}
}

// ObserveMicroseconds records the elapsed time in microseconds
func (t *Timer) ObserveMicroseconds(histogram prometheus.Observer) {
	elapsed := float64(time.Since(t.start).Microseconds())
	histogram.Observe(elapsed)
}

// ObserveMilliseconds records the elapsed time in milliseconds
func (t *Timer) ObserveMilliseconds(histogram prometheus.Observer) {
	elapsed := float64(time.Since(t.start).Milliseconds())
	histogram.Observe(elapsed)
}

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

// UpdateSystemMetrics updates Go runtime metrics
// This should be called periodically (e.g., every 15 seconds)
func UpdateSystemMetrics() {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	GoroutineCount.Set(float64(runtime.NumGoroutine()))
	HeapAllocBytes.Set(float64(m.Alloc))

	// Record GC pause times
	if len(m.PauseNs) > 0 {
		// Get the most recent GC pause
		lastPause := m.PauseNs[(m.NumGC+255)%256]
		GCPauseMicroseconds.Observe(float64(lastPause) / 1000.0)
	}
}
