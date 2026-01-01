package boot

import (
	"context"

	"github.com/samber/do/v2"
	config "github.com/srkyaganti/polymarket-arbitrage-bot/internal/config"
)

func Boot(ctx context.Context, i do.Injector) {
	registerProviders(i)
}

func registerProviders(i do.Injector) {
	// Configuration (must be first)
	do.Provide(i, config.NewAppConfig)

	// Infrastructure
	registerLogging(i)
	registerMetrics(i)
	registerHTTP(i)
	registerWebSocket(i)
	registerBlockchain(i)

	// Business logic
	registerServices(i)
}
