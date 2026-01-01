package arbitrage

import (
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"time"

	"go.uber.org/zap"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/auth"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/blockchain"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/clob"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/metrics"
)

// Executor executes arbitrage opportunities
type Executor struct {
	ctfManager  *blockchain.CTFManager
	clobClient  *clob.Client
	orderSigner *auth.Signer
	logger      *zap.Logger
}

// NewExecutor creates a new arbitrage executor
func NewExecutor(
	ctfManager *blockchain.CTFManager,
	clobClient *clob.Client,
	orderSigner *auth.Signer,
	logger *zap.Logger,
) *Executor {
	return &Executor{
		ctfManager:  ctfManager,
		clobClient:  clobClient,
		orderSigner: orderSigner,
		logger:      logger,
	}
}

// ExecuteMintArbitrage executes a mint arbitrage opportunity
// Flow: splitPosition (mint tokens) -> sell YES and NO on CLOB
func (e *Executor) ExecuteMintArbitrage(ctx context.Context, opp *Opportunity) error {
	startTime := time.Now()

	e.logger.Info("Executing mint arbitrage",
		zap.String("market", opp.MarketID),
		zap.Float64("profit_bps", opp.ProfitBps),
		zap.Float64("max_size", opp.MaxSize),
	)

	// Parse condition ID from market (this would come from market metadata)
	// For now, we'll need to pass this in the opportunity
	if opp.ConditionID == "" {
		return fmt.Errorf("condition ID required for mint arbitrage")
	}

	conditionIDBytes, err := hex.DecodeString(opp.ConditionID)
	if err != nil {
		return fmt.Errorf("invalid condition ID: %w", err)
	}

	var conditionID [32]byte
	copy(conditionID[:], conditionIDBytes)

	// Determine amount to trade (in USDC, 6 decimals)
	// For safety, trade a fraction of max size
	tradeSize := opp.MaxSize * 0.5 // Trade 50% of available liquidity
	amountUSDC := new(big.Int).SetUint64(uint64(tradeSize * 1e6)) // Convert to USDC units

	// PRE-SIGN SELL ORDERS while we wait for blockchain confirmation
	// This saves precious milliseconds in the hot path
	yesOrderData, yesSig, err := e.orderSigner.CreateSellOrder(
		opp.YesTokenID,
		fmt.Sprintf("%.6f", opp.YesAskPrice*0.999), // Slightly below best ask
		fmt.Sprintf("%.6f", tradeSize),
		time.Now().Add(5*time.Minute), // 5 minute expiration
	)
	if err != nil {
		return fmt.Errorf("failed to pre-sign YES sell order: %w", err)
	}

	noOrderData, noSig, err := e.orderSigner.CreateSellOrder(
		opp.NoTokenID,
		fmt.Sprintf("%.6f", opp.NoAskPrice*0.999), // Slightly below best ask
		fmt.Sprintf("%.6f", tradeSize),
		time.Now().Add(5*time.Minute),
	)
	if err != nil {
		return fmt.Errorf("failed to pre-sign NO sell order: %w", err)
	}

	e.logger.Debug("Orders pre-signed during mint execution",
		zap.String("yes_sig", yesSig),
		zap.String("no_sig", noSig),
	)

	// Execute splitPosition on blockchain
	err = e.ctfManager.SplitPosition(
		ctx,
		conditionID,
		amountUSDC,
		blockchain.GasUrgent, // Use urgent gas for competitive advantage
	)
	if err != nil {
		metrics.ArbitrageOpportunities.WithLabelValues("mint", "failed").Inc()
		return fmt.Errorf("splitPosition failed: %w", err)
	}

	// Orders are already signed - submit immediately!
	// Convert to CLOB order format
	yesOrder := &clob.OrderRequest{
		TokenID:    opp.YesTokenID,
		Side:       clob.OrderSideSell,
		Type:       clob.OrderTypeLimit,
		Price:      fmt.Sprintf("%.6f", opp.YesAskPrice*0.999),
		Size:       fmt.Sprintf("%.6f", tradeSize),
		Expiration: time.Now().Add(5 * time.Minute).Unix(),
		Nonce:      yesOrderData.Nonce.Int64(),
		Signature:  yesSig,
	}

	noOrder := &clob.OrderRequest{
		TokenID:    opp.NoTokenID,
		Side:       clob.OrderSideSell,
		Type:       clob.OrderTypeLimit,
		Price:      fmt.Sprintf("%.6f", opp.NoAskPrice*0.999),
		Size:       fmt.Sprintf("%.6f", tradeSize),
		Expiration: time.Now().Add(5 * time.Minute).Unix(),
		Nonce:      noOrderData.Nonce.Int64(),
		Signature:  noSig,
	}

	// Submit orders in parallel
	orderStart := time.Now()
	yesResp, yesErr := e.clobClient.PlaceOrder(yesOrder)
	noResp, noErr := e.clobClient.PlaceOrder(noOrder)

	if yesErr != nil {
		e.logger.Error("YES sell order failed", zap.Error(yesErr))
		metrics.OrdersPlaced.WithLabelValues(opp.MarketID, "sell", "failed").Inc()
	} else {
		e.logger.Info("YES sell order placed",
			zap.String("order_id", yesResp.OrderID),
			zap.Duration("latency", time.Since(orderStart)),
		)
		metrics.OrdersPlaced.WithLabelValues(opp.MarketID, "sell", "success").Inc()
		metrics.RecordOrderLatency("success", orderStart)
	}

	if noErr != nil {
		e.logger.Error("NO sell order failed", zap.Error(noErr))
		metrics.OrdersPlaced.WithLabelValues(opp.MarketID, "sell", "failed").Inc()
	} else {
		e.logger.Info("NO sell order placed",
			zap.String("order_id", noResp.OrderID),
			zap.Duration("latency", time.Since(orderStart)),
		)
		metrics.OrdersPlaced.WithLabelValues(opp.MarketID, "sell", "success").Inc()
		metrics.RecordOrderLatency("success", orderStart)
	}

	totalDuration := time.Since(startTime)
	e.logger.Info("Mint arbitrage execution complete",
		zap.String("market", opp.MarketID),
		zap.Duration("total_duration", totalDuration),
		zap.Bool("yes_success", yesErr == nil),
		zap.Bool("no_success", noErr == nil),
	)

	if yesErr != nil && noErr != nil {
		return fmt.Errorf("both sell orders failed")
	}

	return nil
}

// ExecuteMergeArbitrage executes a merge arbitrage opportunity
// Flow: buy YES and NO on CLOB -> mergePositions (redeem for USDC)
func (e *Executor) ExecuteMergeArbitrage(ctx context.Context, opp *Opportunity) error {
	startTime := time.Now()

	e.logger.Info("Executing merge arbitrage",
		zap.String("market", opp.MarketID),
		zap.Float64("profit_bps", opp.ProfitBps),
		zap.Float64("max_size", opp.MaxSize),
	)

	// Parse condition ID
	if opp.ConditionID == "" {
		return fmt.Errorf("condition ID required for merge arbitrage")
	}

	conditionIDBytes, err := hex.DecodeString(opp.ConditionID)
	if err != nil {
		return fmt.Errorf("invalid condition ID: %w", err)
	}

	var conditionID [32]byte
	copy(conditionID[:], conditionIDBytes)

	// Determine amount to trade
	tradeSize := opp.MaxSize * 0.5
	amount := new(big.Int).SetUint64(uint64(tradeSize * 1e6))

	// Create and sign buy orders
	yesOrder := &clob.OrderRequest{
		TokenID: opp.YesTokenID,
		Side:    clob.OrderSideBuy,
		Type:    clob.OrderTypeLimit,
		Price:   fmt.Sprintf("%.6f", opp.YesBidPrice*1.001), // Slightly above best bid
		Size:    fmt.Sprintf("%.6f", tradeSize),
	}

	noOrder := &clob.OrderRequest{
		TokenID: opp.NoTokenID,
		Side:    clob.OrderSideBuy,
		Type:    clob.OrderTypeLimit,
		Price:   fmt.Sprintf("%.6f", opp.NoBidPrice*1.001),
		Size:    fmt.Sprintf("%.6f", tradeSize),
	}

	// Place buy orders
	orderStart := time.Now()
	yesResp, yesErr := e.clobClient.PlaceOrder(yesOrder)
	noResp, noErr := e.clobClient.PlaceOrder(noOrder)

	if yesErr != nil || noErr != nil {
		e.logger.Error("Buy orders failed",
			zap.Error(yesErr),
			zap.Error(noErr),
		)
		return fmt.Errorf("buy orders failed")
	}

	e.logger.Info("Buy orders placed",
		zap.String("yes_order_id", yesResp.OrderID),
		zap.String("no_order_id", noResp.OrderID),
		zap.Duration("order_latency", time.Since(orderStart)),
	)

	metrics.OrdersPlaced.WithLabelValues(opp.MarketID, "buy", "success").Inc()
	metrics.OrdersPlaced.WithLabelValues(opp.MarketID, "buy", "success").Inc()

	// Wait a moment for orders to fill
	time.Sleep(2 * time.Second)

	// Execute mergePositions
	err = e.ctfManager.MergePositions(
		ctx,
		conditionID,
		amount,
		blockchain.GasNormal, // Normal gas is fine after we already have tokens
	)
	if err != nil {
		e.logger.Error("MergePositions failed", zap.Error(err))
		return fmt.Errorf("mergePositions failed: %w", err)
	}

	totalDuration := time.Since(startTime)
	e.logger.Info("Merge arbitrage execution complete",
		zap.String("market", opp.MarketID),
		zap.Duration("total_duration", totalDuration),
	)

	return nil
}

// ShouldExecute checks if an opportunity is still valid
func (e *Executor) ShouldExecute(opp *Opportunity) bool {
	// Check if opportunity is too old
	if time.Since(opp.Timestamp) > 5*time.Second {
		e.logger.Debug("Opportunity too old, skipping",
			zap.String("market", opp.MarketID),
			zap.Duration("age", time.Since(opp.Timestamp)),
		)
		return false
	}

	// Check if profitable enough
	if !opp.Profitable {
		return false
	}

	// Check minimum profit threshold (e.g., 100 bps = 1%)
	if opp.ProfitBps < 100 {
		e.logger.Debug("Profit too small, skipping",
			zap.String("market", opp.MarketID),
			zap.Float64("profit_bps", opp.ProfitBps),
		)
		return false
	}

	return true
}
