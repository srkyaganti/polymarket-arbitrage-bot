package boot

import (
	"math/big"

	"github.com/samber/do/v2"
	"go.uber.org/zap"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/blockchain"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/config"
)

// registerBlockchain registers blockchain-related providers
func registerBlockchain(i do.Injector) {
	do.Provide(i, provideWallet)
	do.Provide(i, provideMultiRPCClient)
	do.Provide(i, provideTxBuilder)
	do.Provide(i, provideCTFManager)
}

// provideWallet creates the wallet from PRIVATE_KEY env var
func provideWallet(i do.Injector) (*blockchain.Wallet, error) {
	logger := do.MustInvoke[*zap.Logger](i)

	wallet, err := blockchain.NewWallet(logger)
	if err != nil {
		return nil, err
	}

	return wallet, nil
}

// provideMultiRPCClient creates the multi-RPC client
func provideMultiRPCClient(i do.Injector) (*blockchain.MultiRPCClient, error) {
	cfg := do.MustInvoke[*config.AppConfig](i)
	logger := do.MustInvoke[*zap.Logger](i)

	client, err := blockchain.NewMultiRPCClient(cfg.Blockchain.RPCEndpoints, logger)
	if err != nil {
		return nil, err
	}

	return client, nil
}

// provideTxBuilder creates the transaction builder
func provideTxBuilder(i do.Injector) (*blockchain.TxBuilder, error) {
	cfg := do.MustInvoke[*config.AppConfig](i)
	wallet := do.MustInvoke[*blockchain.Wallet](i)
	multiRPC := do.MustInvoke[*blockchain.MultiRPCClient](i)
	logger := do.MustInvoke[*zap.Logger](i)

	chainID := big.NewInt(cfg.Blockchain.ChainID)
	txBuilder := blockchain.NewTxBuilder(
		wallet,
		multiRPC,
		chainID,
		cfg.Blockchain.GasMultiplier,
		logger,
	)

	logger.Info("Transaction builder initialized",
		zap.Int64("chain_id", cfg.Blockchain.ChainID),
		zap.Float64("gas_multiplier", cfg.Blockchain.GasMultiplier),
	)

	return txBuilder, nil
}

// provideCTFManager creates the CTF manager
func provideCTFManager(i do.Injector) (*blockchain.CTFManager, error) {
	multiRPC := do.MustInvoke[*blockchain.MultiRPCClient](i)
	txBuilder := do.MustInvoke[*blockchain.TxBuilder](i)
	logger := do.MustInvoke[*zap.Logger](i)

	manager, err := blockchain.NewCTFManager(multiRPC, txBuilder, logger)
	if err != nil {
		return nil, err
	}

	return manager, nil
}
