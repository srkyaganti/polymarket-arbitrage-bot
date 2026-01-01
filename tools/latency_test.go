package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"io"
	"net/http"
	"sort"
	"time"
)

func main() {
	endpoint := flag.String("endpoint", "https://clob.polymarket.com/markets", "API endpoint to test")
	iterations := flag.Int("iterations", 20, "Number of test iterations")
	warmup := flag.Int("warmup", 3, "Number of warmup requests")
	flag.Parse()

	fmt.Printf("Polymarket API Latency Test\n")
	fmt.Printf("============================\n")
	fmt.Printf("Endpoint: %s\n", *endpoint)
	fmt.Printf("Warmup iterations: %d\n", *warmup)
	fmt.Printf("Test iterations: %d\n\n", *iterations)

	// Create HTTP client with connection pooling
	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig:     &tls.Config{},
			MaxIdleConns:        10,
			MaxIdleConnsPerHost: 10,
			IdleConnTimeout:     90 * time.Second,
		},
		Timeout: 10 * time.Second,
	}

	// Warmup phase
	fmt.Println("Warming up connections...")
	for i := 0; i < *warmup; i++ {
		req, _ := http.NewRequestWithContext(context.Background(), "GET", *endpoint, nil)
		req.Header.Set("Cache-Control", "no-cache")
		req.Header.Set("Pragma", "no-cache")

		resp, err := client.Do(req)
		if err != nil {
			fmt.Printf("Warmup request %d failed: %v\n", i+1, err)
			continue
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}

	// Allow connections to stabilize
	time.Sleep(500 * time.Millisecond)

	// Test phase
	fmt.Println("\nRunning latency tests...")
	fmt.Println()

	var latencies []time.Duration
	var errors int

	for i := 0; i < *iterations; i++ {
		// Add cache-busting query parameter
		url := fmt.Sprintf("%s?_t=%d", *endpoint, time.Now().UnixNano())

		req, _ := http.NewRequestWithContext(context.Background(), "GET", url, nil)
		req.Header.Set("Cache-Control", "no-cache")
		req.Header.Set("Pragma", "no-cache")

		start := time.Now()
		resp, err := client.Do(req)
		elapsed := time.Since(start)

		if err != nil {
			fmt.Printf("  Request %2d: ERROR - %v\n", i+1, err)
			errors++
			continue
		}

		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()

		latencies = append(latencies, elapsed)
		fmt.Printf("  Request %2d: %v (status: %d)\n", i+1, elapsed, resp.StatusCode)

		// Small delay between requests to avoid rate limiting
		time.Sleep(100 * time.Millisecond)
	}

	// Calculate statistics
	if len(latencies) == 0 {
		fmt.Println("\nNo successful requests!")
		return
	}

	sort.Slice(latencies, func(i, j int) bool {
		return latencies[i] < latencies[j]
	})

	var sum time.Duration
	for _, lat := range latencies {
		sum += lat
	}
	avg := sum / time.Duration(len(latencies))

	min := latencies[0]
	max := latencies[len(latencies)-1]
	median := latencies[len(latencies)/2]
	p90 := latencies[int(float64(len(latencies))*0.90)]
	p95 := latencies[int(float64(len(latencies))*0.95)]
	p99 := latencies[len(latencies)-1]
	if len(latencies) > 10 {
		p99 = latencies[int(float64(len(latencies))*0.99)]
	}

	// Print results
	fmt.Println("\n" + string([]rune{9472, 9472, 9472}) + " Results " + string([]rune{9472, 9472, 9472}))
	fmt.Printf("Successful: %d/%d (%.1f%%)\n", len(latencies), *iterations, float64(len(latencies))/float64(*iterations)*100)
	fmt.Printf("Failed:     %d\n\n", errors)

	fmt.Println("Latency Statistics:")
	fmt.Printf("  Min:     %v\n", min)
	fmt.Printf("  Avg:     %v\n", avg)
	fmt.Printf("  Median:  %v\n", median)
	fmt.Printf("  P90:     %v\n", p90)
	fmt.Printf("  P95:     %v\n", p95)
	fmt.Printf("  P99:     %v\n", p99)
	fmt.Printf("  Max:     %v\n", max)

	// Provide recommendation
	fmt.Println("\nRecommendation:")
	if avg < 50*time.Millisecond {
		fmt.Println("  ✓ Excellent latency! This region is optimal for trading.")
	} else if avg < 100*time.Millisecond {
		fmt.Println("  ✓ Good latency. Suitable for arbitrage trading.")
	} else if avg < 200*time.Millisecond {
		fmt.Println("  ⚠ Moderate latency. Consider testing other regions.")
	} else {
		fmt.Println("  ✗ High latency. Not recommended for low-latency arbitrage.")
	}

	fmt.Println("\nNote: Test from multiple AWS regions to find the optimal deployment location.")
	fmt.Println("Expected optimal region: us-east-2 (Ohio) based on Polymarket's infrastructure.")
}
