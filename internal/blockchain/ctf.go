package blockchain

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"go.uber.org/zap"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/contracts"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/metrics"
)

// CTFManager manages interactions with the Conditional Token Framework
type CTFManager struct {
	ctf       *contracts.ConditionalTokens
	usdc      *contracts.ERC20
	txBuilder *TxBuilder
	logger    *zap.Logger
	approved  bool
}

// NewCTFManager creates a new CTF manager
func NewCTFManager(
	multiRPC *MultiRPCClient,
	txBuilder *TxBuilder,
	logger *zap.Logger,
) (*CTFManager, error) {
	client := multiRPC.GetPrimaryClient()
	if client == nil {
		return nil, fmt.Errorf("no RPC client available")
	}

	// Initialize CTF contract
	ctf, err := contracts.NewConditionalTokens(common.HexToAddress(CTFAddress), client)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize CTF contract: %w", err)
	}

	// Initialize USDC contract
	usdc, err := contracts.NewERC20(common.HexToAddress(USDCAddress), client)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize USDC contract: %w", err)
	}

	logger.Info("CTF manager initialized",
		zap.String("ctf_address", CTFAddress),
		zap.String("usdc_address", USDCAddress),
	)

	return &CTFManager{
		ctf:       ctf,
		usdc:      usdc,
		txBuilder: txBuilder,
		logger:    logger,
		approved:  false,
	}, nil
}

// PreApproveUSDC sets maximum USDC approval for the CTF contract
// This should be called once at startup to avoid approval overhead per transaction
func (m *CTFManager) PreApproveUSDC(ctx context.Context) error {
	m.logger.Info("Approving USDC for CTF contract...")

	// Maximum uint256 value
	maxUint256 := new(big.Int).Sub(
		new(big.Int).Lsh(big.NewInt(1), 256),
		big.NewInt(1),
	)

	// Get transaction options
	auth, err := m.txBuilder.GetTransactOpts(ctx, GasNormal)
	if err != nil {
		return fmt.Errorf("failed to get transaction options: %w", err)
	}

	// Override gas limit for approval
	auth.GasLimit = 50000 // Approvals typically use ~46k gas

	// Execute approval
	tx, err := m.usdc.Approve(auth, common.HexToAddress(CTFAddress), maxUint256)
	if err != nil {
		return fmt.Errorf("failed to approve USDC: %w", err)
	}

	m.logger.Info("Approval transaction submitted",
		zap.String("tx_hash", tx.Hash().Hex()),
	)

	// Wait for confirmation
	receipt, err := m.txBuilder.WaitForConfirmation(ctx, tx)
	if err != nil {
		return fmt.Errorf("approval transaction failed: %w", err)
	}

	m.approved = true

	m.logger.Info("USDC approval confirmed",
		zap.String("tx_hash", tx.Hash().Hex()),
		zap.Uint64("block", receipt.BlockNumber.Uint64()),
		zap.Uint64("gas_used", receipt.GasUsed),
	)

	// Record metrics
	metrics.BlockchainTransactions.WithLabelValues("approve", "success").Inc()
	metrics.BlockchainGasUsed.WithLabelValues("approve").Observe(float64(receipt.GasUsed))

	return nil
}

// SplitPosition mints YES and NO outcome tokens by depositing collateral
// Used for mint arbitrage: when YES_ASK + NO_ASK > 1.00
func (m *CTFManager) SplitPosition(
	ctx context.Context,
	conditionID [32]byte,
	amount *big.Int,
	strategy GasPriceStrategy,
) error {
	startTime := time.Now()

	m.logger.Info("Executing splitPosition",
		zap.String("condition_id", common.Bytes2Hex(conditionID[:])),
		zap.String("amount", amount.String()),
	)

	// Get transaction options with specified gas strategy
	auth, err := m.txBuilder.GetTransactOpts(ctx, strategy)
	if err != nil {
		return fmt.Errorf("failed to get transaction options: %w", err)
	}

	// Override gas limit (splitPosition typically uses ~100-120k gas)
	auth.GasLimit = 150000

	// Binary partition: [1, 2] for YES and NO outcomes
	partition := []*big.Int{big.NewInt(1), big.NewInt(2)}

	// Execute splitPosition
	tx, err := m.ctf.SplitPosition(
		auth,
		common.HexToAddress(USDCAddress),     // Collateral token
		[32]byte{},                            // Parent collection ID (0 for root)
		conditionID,                           // Condition ID for this market
		partition,                             // Binary partition
		amount,                                // Amount in USDC (6 decimals)
	)
	if err != nil {
		metrics.BlockchainTransactions.WithLabelValues("mint", "failed").Inc()
		return fmt.Errorf("failed to split position: %w", err)
	}

	m.logger.Info("SplitPosition transaction submitted",
		zap.String("tx_hash", tx.Hash().Hex()),
		zap.Uint64("nonce", tx.Nonce()),
	)

	// Broadcast to all RPCs
	if err := m.txBuilder.BroadcastTransaction(ctx, tx); err != nil {
		metrics.BlockchainTransactions.WithLabelValues("mint", "failed").Inc()
		return fmt.Errorf("failed to broadcast transaction: %w", err)
	}

	// Wait for confirmation
	receipt, err := m.txBuilder.WaitForConfirmation(ctx, tx)
	if err != nil {
		metrics.BlockchainTransactions.WithLabelValues("mint", "failed").Inc()
		return fmt.Errorf("transaction failed: %w", err)
	}

	duration := time.Since(startTime)

	m.logger.Info("SplitPosition confirmed",
		zap.String("tx_hash", tx.Hash().Hex()),
		zap.Uint64("block", receipt.BlockNumber.Uint64()),
		zap.Uint64("gas_used", receipt.GasUsed),
		zap.Duration("duration", duration),
	)

	// Record metrics
	metrics.BlockchainTransactions.WithLabelValues("mint", "success").Inc()
	metrics.BlockchainTxLatency.WithLabelValues("mint").Observe(float64(duration.Milliseconds()))
	metrics.BlockchainGasUsed.WithLabelValues("mint").Observe(float64(receipt.GasUsed))

	return nil
}

// MergePositions redeems YES and NO outcome tokens back to collateral
// Used for merge arbitrage: when YES_BID + NO_BID < 1.00
func (m *CTFManager) MergePositions(
	ctx context.Context,
	conditionID [32]byte,
	amount *big.Int,
	strategy GasPriceStrategy,
) error {
	startTime := time.Now()

	m.logger.Info("Executing mergePositions",
		zap.String("condition_id", common.Bytes2Hex(conditionID[:])),
		zap.String("amount", amount.String()),
	)

	// Get transaction options
	auth, err := m.txBuilder.GetTransactOpts(ctx, strategy)
	if err != nil {
		return fmt.Errorf("failed to get transaction options: %w", err)
	}

	// Override gas limit (mergePositions typically uses ~80-100k gas)
	auth.GasLimit = 120000

	// Binary partition: [1, 2] for YES and NO outcomes
	partition := []*big.Int{big.NewInt(1), big.NewInt(2)}

	// Execute mergePositions
	tx, err := m.ctf.MergePositions(
		auth,
		common.HexToAddress(USDCAddress),
		[32]byte{},  // Parent collection ID (0)
		conditionID,
		partition,
		amount,
	)
	if err != nil {
		metrics.BlockchainTransactions.WithLabelValues("merge", "failed").Inc()
		return fmt.Errorf("failed to merge positions: %w", err)
	}

	m.logger.Info("MergePositions transaction submitted",
		zap.String("tx_hash", tx.Hash().Hex()),
		zap.Uint64("nonce", tx.Nonce()),
	)

	// Broadcast to all RPCs
	if err := m.txBuilder.BroadcastTransaction(ctx, tx); err != nil {
		metrics.BlockchainTransactions.WithLabelValues("merge", "failed").Inc()
		return fmt.Errorf("failed to broadcast transaction: %w", err)
	}

	// Wait for confirmation
	receipt, err := m.txBuilder.WaitForConfirmation(ctx, tx)
	if err != nil {
		metrics.BlockchainTransactions.WithLabelValues("merge", "failed").Inc()
		return fmt.Errorf("transaction failed: %w", err)
	}

	duration := time.Since(startTime)

	m.logger.Info("MergePositions confirmed",
		zap.String("tx_hash", tx.Hash().Hex()),
		zap.Uint64("block", receipt.BlockNumber.Uint64()),
		zap.Uint64("gas_used", receipt.GasUsed),
		zap.Duration("duration", duration),
	)

	// Record metrics
	metrics.BlockchainTransactions.WithLabelValues("merge", "success").Inc()
	metrics.BlockchainTxLatency.WithLabelValues("merge").Observe(float64(duration.Milliseconds()))
	metrics.BlockchainGasUsed.WithLabelValues("merge").Observe(float64(receipt.GasUsed))

	return nil
}

// GetUSDCBalance returns the USDC balance for an address
func (m *CTFManager) GetUSDCBalance(ctx context.Context, address common.Address) (*big.Int, error) {
	balance, err := m.usdc.BalanceOf(&bind.CallOpts{Context: ctx}, address)
	if err != nil {
		return nil, fmt.Errorf("failed to get USDC balance: %w", err)
	}

	return balance, nil
}

// GetTokenBalance returns the balance of a specific outcome token
func (m *CTFManager) GetTokenBalance(ctx context.Context, address common.Address, tokenID *big.Int) (*big.Int, error) {
	balance, err := m.ctf.BalanceOf(&bind.CallOpts{Context: ctx}, address, tokenID)
	if err != nil {
		return nil, fmt.Errorf("failed to get token balance: %w", err)
	}

	return balance, nil
}
