package orderbook

import (
	"sync"
)

// Manager manages multiple order books and market metadata
type Manager struct {
	books           map[string]*Book // tokenID -> Book
	tokenToMarket   map[string]string // tokenID -> marketID
	marketToTokens  map[string][]string // marketID -> []tokenID
	mu              sync.RWMutex
}

// NewManager creates a new order book manager
func NewManager() *Manager {
	return &Manager{
		books:          make(map[string]*Book),
		tokenToMarket:  make(map[string]string),
		marketToTokens: make(map[string][]string),
	}
}

// RegisterMarket registers a market and its outcome tokens
func (m *Manager) RegisterMarket(marketID string, tokenIDs []string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.marketToTokens[marketID] = tokenIDs

	for _, tokenID := range tokenIDs {
		m.tokenToMarket[tokenID] = marketID
		if _, exists := m.books[tokenID]; !exists {
			m.books[tokenID] = NewBook(tokenID, marketID)
		}
	}
}

// UpdateBook updates an order book with new data
func (m *Manager) UpdateBook(tokenID string, bids, asks [][]string) bool {
	m.mu.RLock()
	book, exists := m.books[tokenID]
	m.mu.RUnlock()

	if !exists {
		return false
	}

	book.Update(bids, asks)
	return true
}

// GetBook returns an order book for a token
func (m *Manager) GetBook(tokenID string) (*Book, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	book, exists := m.books[tokenID]
	return book, exists
}

// GetMarketBooks returns all order books for a market
func (m *Manager) GetMarketBooks(marketID string) []*Book {
	m.mu.RLock()
	defer m.mu.RUnlock()

	tokenIDs, exists := m.marketToTokens[marketID]
	if !exists {
		return nil
	}

	books := make([]*Book, 0, len(tokenIDs))
	for _, tokenID := range tokenIDs {
		if book, ok := m.books[tokenID]; ok {
			books = append(books, book)
		}
	}

	return books
}

// GetMarketID returns the market ID for a token
func (m *Manager) GetMarketID(tokenID string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	marketID, exists := m.tokenToMarket[tokenID]
	return marketID, exists
}

// GetAllMarkets returns all registered market IDs
func (m *Manager) GetAllMarkets() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	markets := make([]string, 0, len(m.marketToTokens))
	for marketID := range m.marketToTokens {
		markets = append(markets, marketID)
	}
	return markets
}

// GetAllTokens returns all registered token IDs
func (m *Manager) GetAllTokens() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	tokens := make([]string, 0, len(m.books))
	for tokenID := range m.books {
		tokens = append(tokens, tokenID)
	}
	return tokens
}
