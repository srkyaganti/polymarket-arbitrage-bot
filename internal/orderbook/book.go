package orderbook

import (
	"sync"
	"time"
)

// PriceLevel represents a single price level in the order book
type PriceLevel struct {
	Price float64
	Size  float64
}

// Book represents an order book for a single token
type Book struct {
	TokenID   string
	MarketID  string
	Bids      []PriceLevel
	Asks      []PriceLevel
	Timestamp time.Time
	mu        sync.RWMutex
}

// NewBook creates a new order book
func NewBook(tokenID, marketID string) *Book {
	return &Book{
		TokenID:  tokenID,
		MarketID: marketID,
		Bids:     make([]PriceLevel, 0),
		Asks:     make([]PriceLevel, 0),
	}
}

// Update updates the order book with new data
func (b *Book) Update(bids, asks [][]string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	// Parse bids
	b.Bids = make([]PriceLevel, 0, len(bids))
	for _, bid := range bids {
		if len(bid) >= 2 {
			price, size := parsePrice(bid[0]), parsePrice(bid[1])
			if price > 0 && size > 0 {
				b.Bids = append(b.Bids, PriceLevel{Price: price, Size: size})
			}
		}
	}

	// Parse asks
	b.Asks = make([]PriceLevel, 0, len(asks))
	for _, ask := range asks {
		if len(ask) >= 2 {
			price, size := parsePrice(ask[0]), parsePrice(ask[1])
			if price > 0 && size > 0 {
				b.Asks = append(b.Asks, PriceLevel{Price: price, Size: size})
			}
		}
	}

	b.Timestamp = time.Now()
}

// GetBestBid returns the best (highest) bid price and size
func (b *Book) GetBestBid() (float64, float64, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if len(b.Bids) == 0 {
		return 0, 0, false
	}

	// Bids should be sorted descending, so first is best
	return b.Bids[0].Price, b.Bids[0].Size, true
}

// GetBestAsk returns the best (lowest) ask price and size
func (b *Book) GetBestAsk() (float64, float64, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if len(b.Asks) == 0 {
		return 0, 0, false
	}

	// Asks should be sorted ascending, so first is best
	return b.Asks[0].Price, b.Asks[0].Size, true
}

// GetDepth returns the number of price levels on each side
func (b *Book) GetDepth() (bidLevels, askLevels int) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.Bids), len(b.Asks)
}

// GetSnapshot returns a copy of the current book state
func (b *Book) GetSnapshot() (bids, asks []PriceLevel, timestamp time.Time) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	// Make copies to avoid race conditions
	bidsCopy := make([]PriceLevel, len(b.Bids))
	copy(bidsCopy, b.Bids)

	asksCopy := make([]PriceLevel, len(b.Asks))
	copy(asksCopy, b.Asks)

	return bidsCopy, asksCopy, b.Timestamp
}

// parsePrice is a simple float64 parser
// For production, consider using a more robust parser
func parsePrice(s string) float64 {
	var f float64
	var decimal bool
	var multiplier float64 = 0.1

	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '.' {
			decimal = true
			continue
		}
		if c >= '0' && c <= '9' {
			if decimal {
				f += float64(c-'0') * multiplier
				multiplier *= 0.1
			} else {
				f = f*10 + float64(c-'0')
			}
		}
	}
	return f
}
