package metrics

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/valyala/fasthttp"
	"go.uber.org/zap"
)

var (
	// Histogram for raw latency measurements (high resolution)
	latencyHistogram = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "polymarket_api_request_duration_seconds",
			Help: "API request latency in seconds",
			Buckets: []float64{
				0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0, 10.0,
			},
		},
		[]string{"endpoint"},
	)

	// Gauge metrics for percentiles (updated after each test batch)
	gammaP50 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_gamma_api_p50_latency_seconds",
		Help: "Gamma API p50 latency",
	})
	gammaP95 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_gamma_api_p95_latency_seconds",
		Help: "Gamma API p95 latency",
	})
	gammaP99 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_gamma_api_p99_latency_seconds",
		Help: "Gamma API p99 latency",
	})

	clobP50 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_clob_api_p50_latency_seconds",
		Help: "CLOB API p50 latency",
	})
	clobP95 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_clob_api_p95_latency_seconds",
		Help: "CLOB API p95 latency",
	})
	clobP99 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_clob_api_p99_latency_seconds",
		Help: "CLOB API p99 latency",
	})

	wsP50 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_websocket_p50_latency_seconds",
		Help: "WebSocket connection p50 latency",
	})
	wsP95 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_websocket_p95_latency_seconds",
		Help: "WebSocket connection p95 latency",
	})
	wsP99 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_websocket_p99_latency_seconds",
		Help: "WebSocket connection p99 latency",
	})

	testCount = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "polymarket_latency_test_samples",
			Help: "Number of samples collected in last test",
		},
		[]string{"endpoint"},
	)

	lastTestTime = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_latency_test_timestamp_seconds",
		Help: "Unix timestamp of last latency test",
	})
)

func init() {
	prometheus.MustRegister(latencyHistogram)
	prometheus.MustRegister(gammaP50, gammaP95, gammaP99)
	prometheus.MustRegister(clobP50, clobP95, clobP99)
	prometheus.MustRegister(wsP50, wsP95, wsP99)
	prometheus.MustRegister(testCount)
	prometheus.MustRegister(lastTestTime)
}

// LatencyStats holds calculated percentiles
type LatencyStats struct {
	P50   float64
	P95   float64
	P99   float64
	Min   float64
	Max   float64
	Avg   float64
	Count int
}

// LatencyCollector performs latency testing and updates metrics
type LatencyCollector struct {
	client     *fasthttp.Client
	logger     *zap.Logger
	mutex      sync.RWMutex
	lastStats  map[string]*LatencyStats
	testTicker *time.Ticker
	samples    int // Number of samples per endpoint
}

// NewLatencyCollector creates a new latency collector with default 50 samples
func NewLatencyCollector(logger *zap.Logger) *LatencyCollector {
	return NewLatencyCollectorWithSamples(logger, 50)
}

// NewLatencyCollectorWithSamples creates a new latency collector with custom sample count
func NewLatencyCollectorWithSamples(logger *zap.Logger, samples int) *LatencyCollector {
	if samples < 1 {
		samples = 50 // Default minimum
	}
	return &LatencyCollector{
		client: &fasthttp.Client{
			MaxConnsPerHost: 10,
			ReadTimeout:     30 * time.Second,
			WriteTimeout:    10 * time.Second,
		},
		logger:    logger,
		lastStats: make(map[string]*LatencyStats),
		samples:   samples,
	}
}

// Start begins periodic latency testing
func (lc *LatencyCollector) Start(ctx context.Context, interval time.Duration) {
	lc.testTicker = time.NewTicker(interval)

	go func() {
		// Run first test immediately
		lc.runTests(ctx)

		for {
			select {
			case <-ctx.Done():
				lc.testTicker.Stop()
				return
			case <-lc.testTicker.C:
				lc.runTests(ctx)
			}
		}
	}()
}

// TestOnce runs latency tests a single time and blocks until complete
func (lc *LatencyCollector) TestOnce(ctx context.Context) {
	lc.runTests(ctx)
}

// runTests executes latency tests for all endpoints
func (lc *LatencyCollector) runTests(ctx context.Context) {
	endpoints := map[string]string{
		"gamma": "https://gamma-api.polymarket.com/markets?limit=100",
		"clob":  "https://clob.polymarket.com/markets",
		"ws":    "https://ws-subscriptions-clob.polymarket.com/",
	}

	wg := sync.WaitGroup{}
	for name, url := range endpoints {
		wg.Add(1)
		go func(endpointName, endpointURL string) {
			defer wg.Done()
			lc.testEndpoint(ctx, endpointName, endpointURL)
		}(name, url)
	}

	wg.Wait()
	lastTestTime.Set(float64(time.Now().Unix()))
}

// testEndpoint tests a single endpoint and updates metrics
func (lc *LatencyCollector) testEndpoint(ctx context.Context, name, url string) {
	latencies := make([]float64, 0, lc.samples)
	errors := 0

	lc.logger.Info("Starting latency test",
		zap.String("endpoint", name),
		zap.Int("samples", lc.samples),
	)

	for i := 0; i < lc.samples; i++ {
		select {
		case <-ctx.Done():
			return
		default:
		}

		var latency float64
		if name == "ws" {
			// For WebSocket, measure TCP+TLS connection time (not HTTP response)
			latency = lc.measureWebSocketLatency(url)
		} else {
			// For REST APIs, measure full HTTP request/response
			latency = lc.measureLatency(url)
		}

		if latency >= 0 {
			latencies = append(latencies, latency)
			latencyHistogram.WithLabelValues(name).Observe(latency)
		} else {
			errors++
		}

		// Small delay between requests
		time.Sleep(50 * time.Millisecond)

		if (i + 1) % 10 == 0 {
			lc.logger.Debug("Test progress",
				zap.String("endpoint", name),
				zap.Int("completed", i + 1),
				zap.Int("total", lc.samples),
			)
		}
	}

	// Calculate percentiles
	stats := lc.calculateStats(latencies)
	lc.mutex.Lock()
	lc.lastStats[name] = stats
	lc.mutex.Unlock()

	testCount.WithLabelValues(name).Set(float64(len(latencies)))

	// Update gauge metrics
	lc.updateGauges(name, stats)

	lc.logger.Info("Latency test completed",
		zap.String("endpoint", name),
		zap.Int("samples", len(latencies)),
		zap.Int("errors", errors),
		zap.Float64("p50_seconds", stats.P50),
		zap.Float64("p95_seconds", stats.P95),
		zap.Float64("p99_seconds", stats.P99),
		zap.Float64("avg_seconds", stats.Avg),
	)
}

// measureLatency measures the latency of a single HTTP request
func (lc *LatencyCollector) measureLatency(url string) float64 {
	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)
	req.SetRequestURI(url)
	req.Header.Add("Cache-Control", "no-cache")

	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseResponse(resp)

	start := time.Now()
	err := lc.client.DoTimeout(req, resp, 15*time.Second)
	duration := time.Since(start).Seconds()

	if err != nil {
		lc.logger.Debug("Request error", zap.Error(err), zap.String("url", url))
		return -1
	}

	if resp.StatusCode() != http.StatusOK {
		lc.logger.Debug("Non-200 response",
			zap.Int("status", resp.StatusCode()),
			zap.String("url", url),
		)
		return -1
	}

	return duration
}

// measureWebSocketLatency measures TCP+TLS connection time to a WebSocket endpoint
// (Similar to curl's %{time_connect} metric)
func (lc *LatencyCollector) measureWebSocketLatency(url string) float64 {
	// Extract host from HTTPS URL (ws-subscriptions-clob.polymarket.com)
	host := "ws-subscriptions-clob.polymarket.com:443"

	dialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 0, // Don't reuse connection
	}

	start := time.Now()

	// Measure TCP + TLS connection time
	conn, err := tls.DialWithDialer(
		dialer,
		"tcp",
		host,
		&tls.Config{
			ServerName:         "ws-subscriptions-clob.polymarket.com",
			InsecureSkipVerify: false, // Verify certificate
		},
	)
	duration := time.Since(start).Seconds()

	if err != nil {
		lc.logger.Debug("WebSocket connection error",
			zap.Error(err),
			zap.String("host", host),
		)
		return -1
	}

	conn.Close()
	return duration
}

// calculateStats calculates p50, p95, p99 from latency samples
func (lc *LatencyCollector) calculateStats(latencies []float64) *LatencyStats {
	if len(latencies) == 0 {
		return &LatencyStats{}
	}

	// Sort latencies
	sorted := make([]float64, len(latencies))
	copy(sorted, latencies)
	quickSort(sorted)

	count := len(sorted)
	stats := &LatencyStats{
		Min:   sorted[0],
		Max:   sorted[count-1],
		Count: count,
	}

	// Calculate percentiles
	stats.P50 = percentile(sorted, 0.50)
	stats.P95 = percentile(sorted, 0.95)
	stats.P99 = percentile(sorted, 0.99)

	// Calculate average
	sum := 0.0
	for _, v := range sorted {
		sum += v
	}
	stats.Avg = sum / float64(count)

	return stats
}

// percentile calculates a specific percentile from sorted data
func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	index := int(float64(len(sorted)-1) * p)
	return sorted[index]
}

// quickSort sorts latencies in-place
func quickSort(arr []float64) {
	if len(arr) < 2 {
		return
	}
	pivot := len(arr) / 2
	left, right := 0, len(arr)-1

	arr[pivot], arr[right] = arr[right], arr[pivot]
	for i := range arr {
		if arr[i] < arr[right] {
			arr[i], arr[left] = arr[left], arr[i]
			left++
		}
	}
	arr[left], arr[right] = arr[right], arr[left]
	quickSort(arr[:left])
	quickSort(arr[left+1:])
}

// updateGauges updates Prometheus gauge metrics
func (lc *LatencyCollector) updateGauges(endpoint string, stats *LatencyStats) {
	switch endpoint {
	case "gamma":
		gammaP50.Set(stats.P50)
		gammaP95.Set(stats.P95)
		gammaP99.Set(stats.P99)
	case "clob":
		clobP50.Set(stats.P50)
		clobP95.Set(stats.P95)
		clobP99.Set(stats.P99)
	case "ws":
		wsP50.Set(stats.P50)
		wsP95.Set(stats.P95)
		wsP99.Set(stats.P99)
	}
}

// GetStats returns the last calculated stats for an endpoint
func (lc *LatencyCollector) GetStats(endpoint string) *LatencyStats {
	lc.mutex.RLock()
	defer lc.mutex.RUnlock()
	if stats, ok := lc.lastStats[endpoint]; ok {
		return stats
	}
	return nil
}

// Stop stops the latency collector
func (lc *LatencyCollector) Stop() {
	if lc.testTicker != nil {
		lc.testTicker.Stop()
	}
}
