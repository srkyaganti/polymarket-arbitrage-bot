package arbitrage

import (
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/config"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/metrics"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/orderbook"
)

// Detector detects arbitrage opportunities from order book updates
type Detector struct {
	bookManager *orderbook.Manager
	logger      *zap.Logger
	config      config.ArbitrageConfig

	// Opportunity channel
	opportunities chan *Opportunity
	mu            sync.RWMutex
}

// NewDetector creates a new arbitrage detector
func NewDetector(
	bookManager *orderbook.Manager,
	cfg config.ArbitrageConfig,
	logger *zap.Logger,
) *Detector {
	return &Detector{
		bookManager:   bookManager,
		logger:        logger,
		config:        cfg,
		opportunities: make(chan *Opportunity, 100), // Buffered channel
	}
}

// DetectForMarket analyzes a market for arbitrage opportunities
// This should be called whenever any token in the market updates
func (d *Detector) DetectForMarket(marketID string) []*Opportunity {
	books := d.bookManager.GetMarketBooks(marketID)
	if len(books) < 2 {
		// Need at least YES and NO tokens for arbitrage
		return nil
	}

	// For binary markets, we expect exactly 2 tokens
	if len(books) != 2 {
		// Multi-outcome markets not yet supported
		return nil
	}

	opportunities := make([]*Opportunity, 0)

	// Get the two books (YES and NO)
	book1 := books[0]
	book2 := books[1]

	// Get best prices
	yesAsk, yesAskSize, yesAskOk := book1.GetBestAsk()
	yesBid, yesBidSize, yesBidOk := book1.GetBestBid()
	noAsk, noAskSize, noAskOk := book2.GetBestAsk()
	noBid, noBidSize, noBidOk := book2.GetBestBid()

	// Check for mint arbitrage (YES_ASK + NO_ASK > 1.00)
	if yesAskOk && noAskOk {
		mintOpp := d.checkMintArbitrage(
			marketID,
			book1.TokenID,
			book2.TokenID,
			yesAsk,
			yesAskSize,
			noAsk,
			noAskSize,
		)
		if mintOpp != nil {
			opportunities = append(opportunities, mintOpp)
		}
	}

	// Check for merge arbitrage (YES_BID + NO_BID < 1.00)
	if yesBidOk && noBidOk {
		mergeOpp := d.checkMergeArbitrage(
			marketID,
			book1.TokenID,
			book2.TokenID,
			yesBid,
			yesBidSize,
			noBid,
			noBidSize,
		)
		if mergeOpp != nil {
			opportunities = append(opportunities, mergeOpp)
		}
	}

	// Emit opportunities
	for _, opp := range opportunities {
		select {
		case d.opportunities <- opp:
			// Opportunity sent
		default:
			// Channel full, log warning
			d.logger.Warn("Opportunity channel full, dropping opportunity",
				zap.String("market", marketID),
				zap.String("type", string(opp.Type)),
			)
		}
	}

	return opportunities
}

// checkMintArbitrage checks for mint arbitrage opportunity
func (d *Detector) checkMintArbitrage(
	marketID, yesTokenID, noTokenID string,
	yesAsk, yesAskSize, noAsk, noAskSize float64,
) *Opportunity {
	spread := yesAsk + noAsk

	// Check if spread exceeds 1.0 (opportunity exists)
	if spread <= 1.0 {
		return nil
	}

	opp := &Opportunity{
		Type:        OpportunityTypeMint,
		MarketID:    marketID,
		YesTokenID:  yesTokenID,
		NoTokenID:   noTokenID,
		YesAskPrice: yesAsk,
		YesAskSize:  yesAskSize,
		NoAskPrice:  noAsk,
		NoAskSize:   noAskSize,
		Timestamp:   time.Now(),
	}

	opp.CalculateProfitBps()
	opp.CalculateMaxSize()

	// Check if profitable enough (spread > threshold)
	opp.Profitable = spread > (1.0 / d.config.Threshold)

	// Record metrics
	metrics.ArbitrageOpportunities.WithLabelValues(
		string(OpportunityTypeMint),
		boolToString(opp.Profitable),
	).Inc()

	if opp.Profitable {
		metrics.ArbitrageSpread.WithLabelValues(marketID, "mint").Set(spread)
		metrics.ArbitrageProfitBps.WithLabelValues("mint").Observe(opp.ProfitBps)

		d.logger.Info("Mint arbitrage opportunity detected",
			zap.String("market", marketID),
			zap.Float64("yes_ask", yesAsk),
			zap.Float64("no_ask", noAsk),
			zap.Float64("spread", spread),
			zap.Float64("profit_bps", opp.ProfitBps),
			zap.Float64("max_size", opp.MaxSize),
		)
	}

	return opp
}

// checkMergeArbitrage checks for merge arbitrage opportunity
func (d *Detector) checkMergeArbitrage(
	marketID, yesTokenID, noTokenID string,
	yesBid, yesBidSize, noBid, noBidSize float64,
) *Opportunity {
	spread := yesBid + noBid

	// Check if spread is below 1.0 (opportunity exists)
	if spread >= 1.0 {
		return nil
	}

	opp := &Opportunity{
		Type:        OpportunityTypeMerge,
		MarketID:    marketID,
		YesTokenID:  yesTokenID,
		NoTokenID:   noTokenID,
		YesBidPrice: yesBid,
		YesBidSize:  yesBidSize,
		NoBidPrice:  noBid,
		NoBidSize:   noBidSize,
		Timestamp:   time.Now(),
	}

	opp.CalculateProfitBps()
	opp.CalculateMaxSize()

	// Check if profitable enough (spread < threshold)
	opp.Profitable = spread < d.config.Threshold

	// Record metrics
	metrics.ArbitrageOpportunities.WithLabelValues(
		string(OpportunityTypeMerge),
		boolToString(opp.Profitable),
	).Inc()

	if opp.Profitable {
		metrics.ArbitrageSpread.WithLabelValues(marketID, "merge").Set(spread)
		metrics.ArbitrageProfitBps.WithLabelValues("merge").Observe(opp.ProfitBps)

		d.logger.Info("Merge arbitrage opportunity detected",
			zap.String("market", marketID),
			zap.Float64("yes_bid", yesBid),
			zap.Float64("no_bid", noBid),
			zap.Float64("spread", spread),
			zap.Float64("profit_bps", opp.ProfitBps),
			zap.Float64("max_size", opp.MaxSize),
		)
	}

	return opp
}

// GetOpportunities returns the opportunity channel
// Consumers can read from this channel to receive opportunities as they're detected
func (d *Detector) GetOpportunities() <-chan *Opportunity {
	return d.opportunities
}

// Close closes the opportunity channel
func (d *Detector) Close() {
	close(d.opportunities)
}

// boolToString converts a bool to "true" or "false" string for labels
func boolToString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
