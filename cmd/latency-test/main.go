package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/metrics"
)

func main() {
	// Parse flags
	interval := flag.Duration("interval", 1*time.Hour, "How often to run latency tests")
	verbose := flag.Bool("verbose", false, "Enable verbose logging")
	singleRun := flag.Bool("once", false, "Run tests once and exit (don't repeat)")
	samples := flag.Int("samples", 50, "Number of samples per endpoint (default: 50)")
	flag.Parse()

	// Setup logger
	var logger *zap.Logger
	var err error
	if *verbose {
		logger, err = zap.NewDevelopment()
	} else {
		logger, err = zap.NewProduction()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync()

	logger.Info("Polymarket Latency Test Tool",
		zap.String("mode", "standalone"),
		zap.Duration("test_interval", *interval),
		zap.Int("samples_per_endpoint", *samples),
	)

	// Create context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Setup signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Create and start latency collector with custom sample count
	collector := metrics.NewLatencyCollectorWithSamples(logger, *samples)

	if *singleRun {
		// Run tests once
		logger.Info("Running single latency test batch...")
		collector.TestOnce(ctx)

		// Print results
		for _, name := range []string{"gamma", "clob", "ws"} {
			stats := collector.GetStats(name)
			if stats != nil {
				fmt.Printf("\n%s API:\n", name)
				fmt.Printf("  Samples:  %d\n", stats.Count)
				fmt.Printf("  Min:      %.2fms\n", stats.Min*1000)
				fmt.Printf("  p50:      %.2fms\n", stats.P50*1000)
				fmt.Printf("  p95:      %.2fms\n", stats.P95*1000)
				fmt.Printf("  p99:      %.2fms\n", stats.P99*1000)
				fmt.Printf("  Max:      %.2fms\n", stats.Max*1000)
				fmt.Printf("  Avg:      %.2fms\n", stats.Avg*1000)
			}
		}
		fmt.Println()
		logger.Info("Latency test completed")
		return
	}

	// Run continuous testing
	logger.Info("Starting continuous latency testing",
		zap.Duration("interval", *interval),
	)

	// Start background tests
	collector.Start(ctx, *interval)

	// Wait for signal
	sig := <-sigChan
	logger.Info("Received signal, shutting down", zap.String("signal", sig.String()))

	collector.Stop()
	logger.Info("Latency collector stopped")
}
