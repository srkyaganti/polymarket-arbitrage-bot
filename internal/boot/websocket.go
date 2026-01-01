package boot

import (
	"github.com/samber/do/v2"
	"go.uber.org/zap"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/config"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/websocket"
)

// registerWebSocket registers the WebSocket client provider
func registerWebSocket(i do.Injector) {
	do.Provide(i, provideWebSocketClient)
}

// provideWebSocketClient creates a configured WebSocket client
func provideWebSocketClient(i do.Injector) (*websocket.Client, error) {
	cfg := do.MustInvoke[*config.AppConfig](i)
	logger := do.MustInvoke[*zap.Logger](i)

	// The message handler will be set by the service that uses this client
	// For now, we'll create the client without a handler
	client := websocket.NewClient(cfg.WebSocket, logger, nil)

	return client, nil
}
