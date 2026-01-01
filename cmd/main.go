package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/samber/do/v2"
	"go.uber.org/zap"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/arbitrage"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/boot"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/pool"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/services"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/websocket"
)

func main() {
	// Create dependency injection container
	i := do.New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Initialize all services
	boot.Boot(ctx, i)

	// Get dependencies
	logger := do.MustInvoke[*zap.Logger](i)
	wsClient := do.MustInvoke[*websocket.Client](i)
	marketService := do.MustInvoke[*services.MarketService](i)
	detector := do.MustInvoke[*arbitrage.Detector](i)

	logger.Info("Polymarket Arbitrage Bot starting...")

	// Set up graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start market refresh in background
	go marketService.RefreshMarkets(ctx, 5*time.Minute)

	// Give markets time to load
	time.Sleep(2 * time.Second)

	// Connect to WebSocket
	if err := wsClient.Connect(); err != nil {
		logger.Fatal("Failed to connect to WebSocket", zap.Error(err))
	}

	// Subscribe to all market tokens
	tokenIDs := marketService.GetAllTokenIDs()
	if len(tokenIDs) == 0 {
		logger.Warn("No tokens to subscribe to. Waiting for markets to load...")
		time.Sleep(5 * time.Second)
		tokenIDs = marketService.GetAllTokenIDs()
	}

	if len(tokenIDs) > 0 {
		if err := wsClient.Subscribe(tokenIDs); err != nil {
			logger.Fatal("Failed to subscribe to markets", zap.Error(err))
		}
		logger.Info("Subscribed to markets", zap.Int("token_count", len(tokenIDs)))
	}

	// Start WebSocket message loops
	go wsClient.ReadLoop()
	go wsClient.PingLoop()

	// Process opportunities from detector
	go func() {
		for opp := range detector.GetOpportunities() {
			logger.Info("Arbitrage opportunity detected",
				zap.String("type", string(opp.Type)),
				zap.String("market", opp.MarketID),
				zap.Float64("profit_bps", opp.ProfitBps),
				zap.Float64("spread", opp.GetSpread()),
			)

			// TODO: Execute opportunity with Executor
			// For now, just log it
		}
	}()

	logger.Info("Arbitrage bot running",
		zap.String("metrics", "http://localhost:8080/metrics"),
		zap.String("health", "http://localhost:8080/health"),
	)

	// Wait for shutdown signal
	<-sigChan
	logger.Info("Shutdown signal received, gracefully stopping...")

	// Cleanup
	cancel()
	wsClient.Close()
	detector.Close()

	logger.Info("Arbitrage bot stopped")
}

// processMessage handles incoming WebSocket messages
// This is called for each message received
func processMessage(msg []byte, detector *arbitrage.Detector, logger *zap.Logger) {
	startTime := time.Now()

	// Get pooled BookUpdate struct (zero allocation)
	update := pool.GetBookUpdate()
	defer pool.PutBookUpdate(update)

	// Parse with easyjson (6-7x faster than encoding/json)
	if err := update.UnmarshalJSON(msg); err != nil {
		logger.Error("Failed to parse message", zap.Error(err))
		return
	}

	// Update order book and detect arbitrage
	// This happens in the hot path - must be fast!
	marketID, ok := getMarketIDForToken(update.ID)
	if ok {
		detector.DetectForMarket(marketID)
	}

	// Record latency
	elapsed := time.Since(startTime).Microseconds()
	logger.Debug("Message processed",
		zap.String("token", update.ID),
		zap.Int64("latency_us", elapsed),
	)
}

// Helper function (would be provided by orderbook manager)
func getMarketIDForToken(tokenID string) (string, bool) {
	// This would look up the market ID from the orderbook manager
	// For now, return empty
	return "", false
}
