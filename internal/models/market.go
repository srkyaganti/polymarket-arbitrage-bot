package models

//go:generate easyjson -all market.go

// GammaMarket represents a market from the Gamma API response
//
//easyjson:json
type GammaMarket struct{
	ID               string  `json:"id"`
	Question         string  `json:"question"`
	ConditionID      string  `json:"condition_id"`
	Slug             string  `json:"slug"`
	Active           bool    `json:"active"`
	Closed           bool    `json:"closed"`
	NegRisk          bool    `json:"neg_risk"`
	NegRiskMarketID  string  `json:"neg_risk_market_id"`
	NegRiskRequestID string  `json:"neg_risk_request_id"`
	Tokens           []Token `json:"tokens"`
}

// Token represents an outcome token within a market
//
//easyjson:json
type Token struct {
	TokenID string `json:"token_id"`
	Outcome string `json:"outcome"`
	Winner  bool   `json:"winner"`
}

// MarketTokenMap maps a market ID to its associated tokens
type MarketTokenMap map[string][]Token

// GetTokenIDs returns all token IDs for a given market
func (m MarketTokenMap) GetTokenIDs(marketID string) []string {
	tokens, ok := m[marketID]
	if !ok {
		return nil
	}

	ids := make([]string, len(tokens))
	for i, t := range tokens {
		ids[i] = t.TokenID
	}
	return ids
}

// AllTokenIDs returns all token IDs across all markets
func (m MarketTokenMap) AllTokenIDs() []string {
	var ids []string
	for _, tokens := range m {
		for _, t := range tokens {
			ids = append(ids, t.TokenID)
		}
	}
	return ids
}

// TokenToMarketMap creates a reverse mapping from token ID to market ID
func (m MarketTokenMap) TokenToMarketMap() map[string]string {
	result := make(map[string]string)
	for marketID, tokens := range m {
		for _, t := range tokens {
			result[t.TokenID] = marketID
		}
	}
	return result
}
