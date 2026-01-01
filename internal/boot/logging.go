package boot

import (
	"time"

	"github.com/samber/do/v2"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/config"
)

// registerLogging registers the Zap logger provider
func registerLogging(i do.Injector) {
	do.Provide(i, provideLogger)
}

// provideLogger creates a configured Zap logger based on the application config
func provideLogger(i do.Injector) (*zap.Logger, error) {
	cfg := do.MustInvoke[*config.AppConfig](i)

	var zapCfg zap.Config
	if cfg.Logging.Format == "json" {
		zapCfg = zap.NewProductionConfig()
	} else {
		zapCfg = zap.NewDevelopmentConfig()
	}

	// Parse and set log level
	level, err := zapcore.ParseLevel(cfg.Logging.Level)
	if err != nil {
		level = zapcore.InfoLevel
	}
	zapCfg.Level = zap.NewAtomicLevelAt(level)

	// For high-throughput scenarios, add sampling to reduce log volume
	// This logs the first 100 entries per second, then every 10th entry
	logger, err := zapCfg.Build(
		zap.WrapCore(func(core zapcore.Core) zapcore.Core {
			return zapcore.NewSamplerWithOptions(
				core,
				time.Second, // interval
				100,         // log first 100 entries
				10,          // thereafter log every 10th entry
			)
		}),
	)
	if err != nil {
		return nil, err
	}

	return logger, nil
}
