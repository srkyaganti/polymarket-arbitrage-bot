package services

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/valyala/fasthttp"
	"go.uber.org/zap"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/config"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/models"
	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/orderbook"
)

// MarketService manages market data fetching and updates
type MarketService struct {
	config       config.GammaConfig
	bookManager  *orderbook.Manager
	logger       *zap.Logger
	httpClient   *fasthttp.Client
	marketTokens models.MarketTokenMap
}

// NewMarketService creates a new market service
func NewMarketService(
	cfg config.GammaConfig,
	bookManager *orderbook.Manager,
	logger *zap.Logger,
) *MarketService {
	return &MarketService{
		config:      cfg,
		bookManager: bookManager,
		logger:      logger,
		httpClient: &fasthttp.Client{
			MaxConnsPerHost:               10,
			MaxIdleConnDuration:           90 * time.Second,
			ReadTimeout:                   10 * time.Second,
			WriteTimeout:                  5 * time.Second,
			MaxConnWaitTimeout:            5 * time.Second,
			DisableHeaderNamesNormalizing: true,
		},
		marketTokens: make(models.MarketTokenMap),
	}
}

// FetchMarkets fetches active markets from the Gamma API
func (s *MarketService) FetchMarkets() ([]models.GammaMarket, error) {
	url := fmt.Sprintf("%s?limit=%d&active=true&closed=false&tag_id=%d",
		s.config.BaseURL,
		s.config.Limit,
		s.config.TagID,
	)

	s.logger.Debug("Fetching markets from Gamma API",
		zap.String("url", url),
	)

	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)

	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseResponse(resp)

	req.SetRequestURI(url)
	req.Header.SetMethod(fasthttp.MethodGet)

	err := s.httpClient.Do(req, resp)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch markets: %w", err)
	}

	if resp.StatusCode() != fasthttp.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode())
	}

	// Copy body before releasing response (body pointer becomes invalid after release)
	body := make([]byte, len(resp.Body()))
	copy(body, resp.Body())

	var markets []models.GammaMarket
	if err := json.Unmarshal(body, &markets); err != nil {
		return nil, fmt.Errorf("failed to decode markets: %w", err)
	}

	s.logger.Info("Markets fetched successfully",
		zap.Int("count", len(markets)),
	)

	return markets, nil
}

// RegisterMarkets registers markets in the order book manager
func (s *MarketService) RegisterMarkets(markets []models.GammaMarket) {
	for _, market := range markets {
		// Skip if not active or closed
		if !market.Active || market.Closed {
			continue
		}

		// Extract token IDs
		tokenIDs := make([]string, 0, len(market.Tokens))
		tokens := make([]models.Token, 0, len(market.Tokens))

		for _, token := range market.Tokens {
			tokenIDs = append(tokenIDs, token.TokenID)
			tokens = append(tokens, token)
		}

		// Register in book manager
		s.bookManager.RegisterMarket(market.ID, tokenIDs)

		// Store tokens
		s.marketTokens[market.ID] = tokens

		s.logger.Debug("Market registered",
			zap.String("market_id", market.ID),
			zap.String("question", market.Question),
			zap.Int("tokens", len(tokenIDs)),
		)
	}
}

// GetAllTokenIDs returns all token IDs across all registered markets
func (s *MarketService) GetAllTokenIDs() []string {
	return s.marketTokens.AllTokenIDs()
}

// GetMarketTokens returns tokens for a specific market
func (s *MarketService) GetMarketTokens(marketID string) []models.Token {
	return s.marketTokens[marketID]
}

// GetTokensForMarket returns token IDs for a specific market
func (s *MarketService) GetTokensForMarket(marketID string) []string {
	return s.marketTokens.GetTokenIDs(marketID)
}

// GetTokenToMarketMap returns a mapping from token ID to market ID
func (s *MarketService) GetTokenToMarketMap() map[string]string {
	return s.marketTokens.TokenToMarketMap()
}

// RefreshMarkets periodically refreshes market data
func (s *MarketService) RefreshMarkets(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Fetch immediately on start
	markets, err := s.FetchMarkets()
	if err != nil {
		s.logger.Error("Failed to fetch markets on startup", zap.Error(err))
	} else {
		s.RegisterMarkets(markets)
	}

	// Then refresh periodically
	for {
		select {
		case <-ctx.Done():
			s.logger.Info("Market refresh stopped")
			return
		case <-ticker.C:
			markets, err := s.FetchMarkets()
			if err != nil {
				s.logger.Error("Failed to refresh markets", zap.Error(err))
				continue
			}

			s.RegisterMarkets(markets)
			s.logger.Info("Markets refreshed",
				zap.Int("count", len(markets)),
			)
		}
	}
}

// GetMarketCount returns the number of registered markets
func (s *MarketService) GetMarketCount() int {
	return len(s.marketTokens)
}
