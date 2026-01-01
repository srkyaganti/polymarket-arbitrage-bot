package blockchain

import (
	"context"
	"fmt"
	"math/big"
	"sync"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"go.uber.org/zap"
)

// GasPriceStrategy determines how aggressive to be with gas prices
type GasPriceStrategy int

const (
	GasNormal     GasPriceStrategy = iota // 1.0x suggested
	GasFast                                // 1.2x suggested
	GasUrgent                              // 1.5x suggested
	GasAggressive                          // 2.0x suggested
)

// TxBuilder helps build and submit blockchain transactions
type TxBuilder struct {
	wallet         *Wallet
	multiRPC       *MultiRPCClient
	chainID        *big.Int
	gasMultiplier  float64
	logger         *zap.Logger
	nonceMu        sync.Mutex
	currentNonce   uint64
	nonceInitialized bool
}

// NewTxBuilder creates a new transaction builder
func NewTxBuilder(
	wallet *Wallet,
	multiRPC *MultiRPCClient,
	chainID *big.Int,
	gasMultiplier float64,
	logger *zap.Logger,
) *TxBuilder {
	return &TxBuilder{
		wallet:        wallet,
		multiRPC:      multiRPC,
		chainID:       chainID,
		gasMultiplier: gasMultiplier,
		logger:        logger,
	}
}

// GetTransactOpts creates transaction options with the specified gas strategy
func (tb *TxBuilder) GetTransactOpts(ctx context.Context, strategy GasPriceStrategy) (*bind.TransactOpts, error) {
	// Get suggested gas price from primary client
	client := tb.multiRPC.GetPrimaryClient()
	if client == nil {
		return nil, fmt.Errorf("no RPC client available")
	}

	suggestedGas, err := client.SuggestGasPrice(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get gas price: %w", err)
	}

	// Apply strategy multiplier
	var strategyMultiplier float64
	switch strategy {
	case GasNormal:
		strategyMultiplier = 1.0
	case GasFast:
		strategyMultiplier = 1.2
	case GasUrgent:
		strategyMultiplier = 1.5
	case GasAggressive:
		strategyMultiplier = 2.0
	default:
		strategyMultiplier = 1.0
	}

	// Apply both config and strategy multipliers
	finalMultiplier := tb.gasMultiplier * strategyMultiplier
	gasPrice := new(big.Int).Mul(
		suggestedGas,
		big.NewInt(int64(finalMultiplier * 100)),
	)
	gasPrice.Div(gasPrice, big.NewInt(100))

	// Create transaction options
	auth, err := bind.NewKeyedTransactorWithChainID(tb.wallet.GetPrivateKey(), tb.chainID)
	if err != nil {
		return nil, fmt.Errorf("failed to create transactor: %w", err)
	}

	auth.Context = ctx
	auth.GasPrice = gasPrice
	auth.Nonce = big.NewInt(int64(tb.getNextNonce(ctx)))

	tb.logger.Debug("Transaction options created",
		zap.String("gas_price", gasPrice.String()),
		zap.Uint64("nonce", auth.Nonce.Uint64()),
		zap.Float64("multiplier", finalMultiplier),
	)

	return auth, nil
}

// getNextNonce returns the next nonce for this wallet
func (tb *TxBuilder) getNextNonce(ctx context.Context) uint64 {
	tb.nonceMu.Lock()
	defer tb.nonceMu.Unlock()

	// Initialize nonce on first call
	if !tb.nonceInitialized {
		client := tb.multiRPC.GetPrimaryClient()
		if client != nil {
			nonce, err := client.PendingNonceAt(ctx, tb.wallet.GetAddress())
			if err == nil {
				tb.currentNonce = nonce
				tb.nonceInitialized = true
				tb.logger.Info("Nonce initialized",
					zap.Uint64("nonce", nonce),
				)
			} else {
				tb.logger.Warn("Failed to get nonce from network, using 0", zap.Error(err))
			}
		}
	}

	nonce := tb.currentNonce
	tb.currentNonce++

	return nonce
}

// ResetNonce resets the nonce (useful after a transaction failure)
func (tb *TxBuilder) ResetNonce(ctx context.Context) error {
	tb.nonceMu.Lock()
	defer tb.nonceMu.Unlock()

	client := tb.multiRPC.GetPrimaryClient()
	if client == nil {
		return fmt.Errorf("no RPC client available")
	}

	nonce, err := client.PendingNonceAt(ctx, tb.wallet.GetAddress())
	if err != nil {
		return fmt.Errorf("failed to get nonce: %w", err)
	}

	tb.currentNonce = nonce
	tb.nonceInitialized = true

	tb.logger.Info("Nonce reset",
		zap.Uint64("new_nonce", nonce),
	)

	return nil
}

// BroadcastTransaction submits a signed transaction to multiple RPCs
func (tb *TxBuilder) BroadcastTransaction(ctx context.Context, tx *types.Transaction) error {
	tb.logger.Info("Broadcasting transaction",
		zap.String("tx_hash", tx.Hash().Hex()),
		zap.Uint64("nonce", tx.Nonce()),
		zap.String("gas_price", tx.GasPrice().String()),
		zap.Uint64("gas_limit", tx.Gas()),
	)

	return tb.multiRPC.BroadcastTransaction(ctx, tx)
}

// WaitForConfirmation waits for a transaction to be mined
func (tb *TxBuilder) WaitForConfirmation(ctx context.Context, tx *types.Transaction) (*types.Receipt, error) {
	client := tb.multiRPC.GetPrimaryClient()
	if client == nil {
		return nil, fmt.Errorf("no RPC client available")
	}

	receipt, err := bind.WaitMined(ctx, client, tx)
	if err != nil {
		return nil, fmt.Errorf("failed to wait for transaction: %w", err)
	}

	if receipt.Status != types.ReceiptStatusSuccessful {
		return receipt, fmt.Errorf("transaction reverted")
	}

	tb.logger.Info("Transaction confirmed",
		zap.String("tx_hash", tx.Hash().Hex()),
		zap.Uint64("block", receipt.BlockNumber.Uint64()),
		zap.Uint64("gas_used", receipt.GasUsed),
	)

	return receipt, nil
}

// EstimateGas estimates gas for a transaction
func (tb *TxBuilder) EstimateGas(ctx context.Context, to common.Address, data []byte, value *big.Int) (uint64, error) {
	client := tb.multiRPC.GetPrimaryClient()
	if client == nil {
		return 0, fmt.Errorf("no RPC client available")
	}

	msg := ethereum.CallMsg{
		From:  tb.wallet.GetAddress(),
		To:    &to,
		Value: value,
		Data:  data,
	}

	gas, err := client.EstimateGas(ctx, msg)
	if err != nil {
		return 0, fmt.Errorf("failed to estimate gas: %w", err)
	}

	return gas, nil
}
