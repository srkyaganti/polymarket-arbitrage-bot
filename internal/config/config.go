package config

import (
	"errors"
	"os"
	"time"

	"github.com/samber/do/v2"
	"gopkg.in/yaml.v3"
)

type AppConfig struct {
	Gamma      GammaConfig      `yaml:"gamma"`
	WebSocket  WebSocketConfig  `yaml:"websocket"`
	Arbitrage  ArbitrageConfig  `yaml:"arbitrage"`
	Blockchain BlockchainConfig `yaml:"blockchain"`
	Logging    LoggingConfig    `yaml:"logging"`
}

type GammaConfig struct {
	BaseURL string `yaml:"base_url"`
	Limit   int    `yaml:"limit"`
	TagID   int    `yaml:"tag_id"` // 2 for Sports
}

type WebSocketConfig struct {
	URL          string        `yaml:"url"`
	PingInterval time.Duration `yaml:"ping_interval"`
	ReconnectMin time.Duration `yaml:"reconnect_min"`
	ReconnectMax time.Duration `yaml:"reconnect_max"`
}

type ArbitrageConfig struct {
	Threshold float64 `yaml:"threshold"` // Default 0.98 (2% profit buffer)
}

type BlockchainConfig struct {
	ChainID        int64    `yaml:"chain_id"`         // 137 for Polygon mainnet
	RPCEndpoints   []string `yaml:"rpc_endpoints"`    // List of RPC endpoints
	GasMultiplier  float64  `yaml:"gas_multiplier"`   // Gas price multiplier (e.g., 1.5 for 50% premium)
	BloXrouteKey   string   `yaml:"bloxroute_key"`    // Optional bloXroute auth key
}

type LoggingConfig struct {
	Level  string `yaml:"level"` // debug, info, warn, error
	Format string `yaml:"format"` // json, console
}

func NewAppConfig(i do.Injector) (*AppConfig, error) {
	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		return nil, errors.New("CONFIG_PATH env must be set")
	}

	file, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}

	var appConfig AppConfig
	err = yaml.Unmarshal([]byte(os.ExpandEnv(string(file))), &appConfig)

	if err != nil {
		return nil, err
	}

	// Set defaults
	if appConfig.Gamma.BaseURL == "" {
		appConfig.Gamma.BaseURL = "https://gamma-api.polymarket.com/markets"
	}
	if appConfig.Gamma.Limit == 0 {
		appConfig.Gamma.Limit = 100
	}
	if appConfig.Gamma.TagID == 0 {
		appConfig.Gamma.TagID = 2 // Sports
	}
	if appConfig.WebSocket.URL == "" {
		appConfig.WebSocket.URL = "wss://ws-subscriptions-clob.polymarket.com/ws/market"
	}
	if appConfig.WebSocket.PingInterval == 0 {
		appConfig.WebSocket.PingInterval = 20 * time.Second
	}
	if appConfig.WebSocket.ReconnectMin == 0 {
		appConfig.WebSocket.ReconnectMin = 1 * time.Second
	}
	if appConfig.WebSocket.ReconnectMax == 0 {
		appConfig.WebSocket.ReconnectMax = 30 * time.Second
	}
	if appConfig.Arbitrage.Threshold == 0 {
		appConfig.Arbitrage.Threshold = 0.98
	}
	if appConfig.Logging.Level == "" {
		appConfig.Logging.Level = "info"
	}
	if appConfig.Logging.Format == "" {
		appConfig.Logging.Format = "console"
	}
	if appConfig.Blockchain.ChainID == 0 {
		appConfig.Blockchain.ChainID = 137 // Polygon mainnet
	}
	if appConfig.Blockchain.GasMultiplier == 0 {
		appConfig.Blockchain.GasMultiplier = 1.5 // 50% premium for priority
	}
	if len(appConfig.Blockchain.RPCEndpoints) == 0 {
		// Set default endpoints with env var placeholders
		appConfig.Blockchain.RPCEndpoints = []string{
			"${ALCHEMY_RPC_URL}",
			"${QUICKNODE_RPC_URL}",
			"https://polygon.rpc.blxrbdn.com",
			"https://polygon-bor-rpc.publicnode.com",
		}
	}

	return &appConfig, nil
}
