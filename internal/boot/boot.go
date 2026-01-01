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
	do.Provide(i, config.NewAppConfig)

	// redis

	// middleware

	// controller

	// service

	// router
}
