package main

import (
	"bufio"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	// Prometheus metrics
	gammaLatencyP50 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_gamma_api_latency_p50_seconds",
		Help: "Gamma API latency at p50 percentile",
	})
	gammaLatencyP95 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_gamma_api_latency_p95_seconds",
		Help: "Gamma API latency at p95 percentile",
	})
	gammaLatencyP99 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_gamma_api_latency_p99_seconds",
		Help: "Gamma API latency at p99 percentile",
	})

	clobLatencyP50 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_clob_api_latency_p50_seconds",
		Help: "CLOB API latency at p50 percentile",
	})
	clobLatencyP95 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_clob_api_latency_p95_seconds",
		Help: "CLOB API latency at p95 percentile",
	})
	clobLatencyP99 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_clob_api_latency_p99_seconds",
		Help: "CLOB API latency at p99 percentile",
	})

	wsLatencyP50 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_websocket_latency_p50_seconds",
		Help: "WebSocket connection latency at p50 percentile",
	})
	wsLatencyP95 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_websocket_latency_p95_seconds",
		Help: "WebSocket connection latency at p95 percentile",
	})
	wsLatencyP99 = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_websocket_latency_p99_seconds",
		Help: "WebSocket connection latency at p99 percentile",
	})

	testTimestamp = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "polymarket_latency_test_timestamp",
		Help: "Timestamp of last latency test run (Unix seconds)",
	})
)

func init() {
	prometheus.MustRegister(gammaLatencyP50, gammaLatencyP95, gammaLatencyP99)
	prometheus.MustRegister(clobLatencyP50, clobLatencyP95, clobLatencyP99)
	prometheus.MustRegister(wsLatencyP50, wsLatencyP95, wsLatencyP99)
	prometheus.MustRegister(testTimestamp)
}

// LatencyStats holds calculated percentiles
type LatencyStats struct {
	P50  float64
	P95  float64
	P99  float64
	Min  float64
	Max  float64
	Avg  float64
	Count int
}

// calculatePercentiles reads latency data and calculates stats
func calculatePercentiles(filePath string) (*LatencyStats, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var latencies []float64
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		val, err := strconv.ParseFloat(strings.TrimSpace(scanner.Text()), 64)
		if err != nil {
			continue
		}
		latencies = append(latencies, val)
	}

	if len(latencies) == 0 {
		return nil, fmt.Errorf("no valid latency data in %s", filePath)
	}

	sort.Float64s(latencies)

	count := len(latencies)
	stats := &LatencyStats{
		Count: count,
		Min:   latencies[0],
		Max:   latencies[count-1],
	}

	// Calculate percentiles
	stats.P50 = latencies[int(float64(count-1)*0.50)]
	stats.P95 = latencies[int(float64(count-1)*0.95)]
	stats.P99 = latencies[int(float64(count-1)*0.99)]

	// Calculate average
	sum := 0.0
	for _, v := range latencies {
		sum += v
	}
	stats.Avg = sum / float64(count)

	return stats, nil
}

// runLatencyTest executes the bash script and returns data file paths
func runLatencyTest() (gammaFile, clobFile, wsFile string, err error) {
	log.Println("Running latency test...")

	cmd := exec.Command("bash", "./scripts/test_latency.sh")
	cmd.Dir, _ = os.Getwd()

	output, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("Latency test error: %v\nOutput: %s", err, string(output))
		return "", "", "", err
	}

	log.Println("Latency test completed")
	log.Println(string(output))

	// Find the latest data files
	runsDir := "./scripts/runs"
	entries, err := os.ReadDir(runsDir)
	if err != nil {
		return "", "", "", err
	}

	// Sort by modification time (newest first)
	type fileInfo struct {
		name string
		time time.Time
	}

	var files []fileInfo
	for _, e := range entries {
		info, _ := e.Info()
		files = append(files, fileInfo{name: e.Name(), time: info.ModTime()})
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].time.After(files[j].time)
	})

	// Find gamma, clob, websocket files
	for _, f := range files {
		if strings.Contains(f.name, "gamma") && gammaFile == "" {
			gammaFile = filepath.Join(runsDir, f.name)
		}
		if strings.Contains(f.name, "clob") && clobFile == "" {
			clobFile = filepath.Join(runsDir, f.name)
		}
		if strings.Contains(f.name, "websocket") && wsFile == "" {
			wsFile = filepath.Join(runsDir, f.name)
		}
	}

	return
}

// updateMetrics runs the test and updates Prometheus metrics
func updateMetrics() error {
	gammaFile, clobFile, wsFile, err := runLatencyTest()
	if err != nil {
		return err
	}

	// Parse Gamma API results
	if gammaFile != "" {
		stats, err := calculatePercentiles(gammaFile)
		if err == nil {
			gammaLatencyP50.Set(stats.P50)
			gammaLatencyP95.Set(stats.P95)
			gammaLatencyP99.Set(stats.P99)
			log.Printf("Gamma API - p50: %.4fs, p95: %.4fs, p99: %.4fs", stats.P50, stats.P95, stats.P99)
		}
	}

	// Parse CLOB API results
	if clobFile != "" {
		stats, err := calculatePercentiles(clobFile)
		if err == nil {
			clobLatencyP50.Set(stats.P50)
			clobLatencyP95.Set(stats.P95)
			clobLatencyP99.Set(stats.P99)
			log.Printf("CLOB API - p50: %.4fs, p95: %.4fs, p99: %.4fs", stats.P50, stats.P95, stats.P99)
		}
	}

	// Parse WebSocket results
	if wsFile != "" {
		stats, err := calculatePercentiles(wsFile)
		if err == nil {
			wsLatencyP50.Set(stats.P50)
			wsLatencyP95.Set(stats.P95)
			wsLatencyP99.Set(stats.P99)
			log.Printf("WebSocket - p50: %.4fs, p95: %.4fs, p99: %.4fs", stats.P50, stats.P95, stats.P99)
		}
	}

	testTimestamp.Set(float64(time.Now().Unix()))
	return nil
}

func main() {
	// Run initial test
	log.Println("Starting Latency Exporter...")
	if err := updateMetrics(); err != nil {
		log.Printf("Warning: Initial latency test failed: %v", err)
	}

	// Periodic test every 1 hour
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()

		for range ticker.C {
			log.Println("Running periodic latency test...")
			if err := updateMetrics(); err != nil {
				log.Printf("Error updating metrics: %v", err)
			}
		}
	}()

	// Expose metrics on :8081
	http.Handle("/metrics", promhttp.Handler())
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	port := ":8081"
	log.Printf("Latency exporter listening on %s/metrics", port)
	if err := http.ListenAndServe(port, nil); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
