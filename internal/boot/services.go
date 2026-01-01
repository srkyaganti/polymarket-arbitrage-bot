package boot

import (
	"github.com/samber/do/v2"
	"go.uber.org/zap"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/arbitrage"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/config"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/orderbook"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/services"
)

// registerServices registers all business logic service providers
func registerServices(i do.Injector) {
	do.Provide(i, provideOrderBookManager)
	do.Provide(i, provideMarketService)
	do.Provide(i, provideArbitrageDetector)
}

// provideOrderBookManager creates the order book manager
func provideOrderBookManager(i do.Injector) (*orderbook.Manager, error) {
	return orderbook.NewManager(), nil
}

// provideMarketService creates the market service
func provideMarketService(i do.Injector) (*services.MarketService, error) {
	cfg := do.MustInvoke[*config.AppConfig](i)
	bookManager := do.MustInvoke[*orderbook.Manager](i)
	logger := do.MustInvoke[*zap.Logger](i)

	service := services.NewMarketService(cfg.Gamma, bookManager, logger)

	logger.Info("Market service initialized")

	return service, nil
}

// provideArbitrageDetector creates the arbitrage detector
func provideArbitrageDetector(i do.Injector) (*arbitrage.Detector, error) {
	cfg := do.MustInvoke[*config.AppConfig](i)
	bookManager := do.MustInvoke[*orderbook.Manager](i)
	logger := do.MustInvoke[*zap.Logger](i)

	detector := arbitrage.NewDetector(bookManager, cfg.Arbitrage, logger)

	logger.Info("Arbitrage detector initialized",
		zap.Float64("threshold", cfg.Arbitrage.Threshold),
	)

	return detector, nil
}
