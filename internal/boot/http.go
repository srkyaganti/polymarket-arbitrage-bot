package boot

import (
	"github.com/samber/do/v2"
	"go.uber.org/zap"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/clob"
)

// registerHTTP registers the HTTP client provider
func registerHTTP(i do.Injector) {
	do.Provide(i, provideCLOBClient)
}

// provideCLOBClient creates a configured CLOB HTTP client
func provideCLOBClient(i do.Injector) (*clob.Client, error) {
	logger := do.MustInvoke[*zap.Logger](i)

	// Use default CLOB base URL
	client := clob.NewClient(clob.DefaultCLOBBaseURL, logger)

	logger.Info("CLOB HTTP client initialized",
		zap.String("base_url", clob.DefaultCLOBBaseURL),
	)

	return client, nil
}
