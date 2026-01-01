package boot

import (
	"context"
	"time"

	"github.com/samber/do/v2"
	"go.uber.org/zap"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/metrics"
)

// registerMetrics registers the metrics server provider
func registerMetrics(i do.Injector) {
	do.Provide(i, provideMetricsServer)
}

// provideMetricsServer creates and starts the metrics HTTP server
func provideMetricsServer(i do.Injector) (*metrics.Server, error) {
	logger := do.MustInvoke[*zap.Logger](i)

	// Create metrics server on port 8080
	server := metrics.NewServer(8080, logger)

	// Start the server
	server.Start()

	// Start system metrics collector (updates every 15 seconds)
	go metrics.StartSystemMetricsCollector(context.Background(), 15*time.Second)

	logger.Info("Metrics server initialized",
		zap.String("endpoint", "http://localhost:8080/metrics"),
		zap.String("health", "http://localhost:8080/health"),
	)

	return server, nil
}
