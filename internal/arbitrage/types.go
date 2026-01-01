package arbitrage

import "time"

// OpportunityType represents the type of arbitrage opportunity
type OpportunityType string

const (
	// OpportunityTypeMint is when YES + NO ask prices > 1.00
	// Profit: Buy YES+NO tokens, sell on CLOB
	OpportunityTypeMint OpportunityType = "mint"

	// OpportunityTypeMerge is when YES + NO bid prices < 1.00
	// Profit: Buy YES+NO on CLOB, merge for USDC
	OpportunityTypeMerge OpportunityType = "merge"

	// OpportunityTypePrice is when a token is mispriced
	// Profit: Buy underpriced, sell when price corrects
	OpportunityTypePrice OpportunityType = "price"
)

// Opportunity represents an arbitrage opportunity
type Opportunity struct {
	// Type of opportunity
	Type OpportunityType

	// Market information
	MarketID    string
	MarketName  string
	ConditionID string

	// Token information
	YesTokenID string
	NoTokenID  string

	// Pricing data
	YesAskPrice float64
	YesAskSize  float64
	NoAskPrice  float64
	NoAskSize   float64
	YesBidPrice float64
	YesBidSize  float64
	NoBidPrice  float64
	NoBidSize   float64

	// Profitability
	ProfitBps      float64   // Profit in basis points (100 bps = 1%)
	EstimatedProfit float64   // Estimated profit in USDC
	MaxSize        float64   // Maximum size that can be traded
	Timestamp      time.Time

	// Flags
	Profitable bool // Whether this meets the profitability threshold
}

// GetSpread returns the spread for this opportunity type
// For mint: YES_ASK + NO_ASK (should be > 1.00)
// For merge: YES_BID + NO_BID (should be < 1.00)
func (o *Opportunity) GetSpread() float64 {
	switch o.Type {
	case OpportunityTypeMint:
		return o.YesAskPrice + o.NoAskPrice
	case OpportunityTypeMerge:
		return o.YesBidPrice + o.NoBidPrice
	default:
		return 0
	}
}

// CalculateProfitBps calculates profit in basis points
func (o *Opportunity) CalculateProfitBps() {
	switch o.Type {
	case OpportunityTypeMint:
		// Profit = (YES_ASK + NO_ASK) - 1.00
		// Example: If YES=0.55 + NO=0.52 = 1.07, profit = 7%
		spread := o.YesAskPrice + o.NoAskPrice
		o.ProfitBps = (spread - 1.0) * 10000 // Convert to basis points

	case OpportunityTypeMerge:
		// Profit = 1.00 - (YES_BID + NO_BID)
		// Example: If YES=0.45 + NO=0.48 = 0.93, profit = 7%
		spread := o.YesBidPrice + o.NoBidPrice
		o.ProfitBps = (1.0 - spread) * 10000 // Convert to basis points

	case OpportunityTypePrice:
		// For price arbitrage, profit depends on expected vs current price
		// This would need more context, so we leave it as 0 for now
		o.ProfitBps = 0
	}
}

// CalculateMaxSize determines the maximum tradeable size
func (o *Opportunity) CalculateMaxSize() {
	switch o.Type {
	case OpportunityTypeMint:
		// Limited by the smaller of YES ask size or NO ask size
		if o.YesAskSize < o.NoAskSize {
			o.MaxSize = o.YesAskSize
		} else {
			o.MaxSize = o.NoAskSize
		}

	case OpportunityTypeMerge:
		// Limited by the smaller of YES bid size or NO bid size
		if o.YesBidSize < o.NoBidSize {
			o.MaxSize = o.YesBidSize
		} else {
			o.MaxSize = o.NoBidSize
		}

	case OpportunityTypePrice:
		// For price arbitrage, size depends on the specific opportunity
		o.MaxSize = 0
	}
}
