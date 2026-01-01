package pool

import (
	"sync"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/models"
)

// BookUpdatePool provides reusable BookUpdate structs
// This reduces GC pressure in the WebSocket message processing hot path
var BookUpdatePool = sync.Pool{
	New: func() interface{} {
		return &models.BookUpdate{
			// Pre-allocate slices to expected capacity
			// Typical order books have 20-50 price levels
			Bids: make([][]string, 0, 50),
			Asks: make([][]string, 0, 50),
		}
	},
}

// GetBookUpdate retrieves a BookUpdate from the pool
func GetBookUpdate() *models.BookUpdate {
	return BookUpdatePool.Get().(*models.BookUpdate)
}

// PutBookUpdate returns a BookUpdate to the pool
// IMPORTANT: Reset all fields to avoid data leaks
func PutBookUpdate(bu *models.BookUpdate) {
	// Reset slices but keep underlying arrays
	bu.Bids = bu.Bids[:0]
	bu.Asks = bu.Asks[:0]

	// Clear other fields
	bu.Type = ""
	bu.ID = ""
	bu.Timestamp = 0
	bu.Hash = ""

	BookUpdatePool.Put(bu)
}

// WSMessagePool provides reusable WSMessage structs
var WSMessagePool = sync.Pool{
	New: func() interface{} {
		return &models.WSMessage{}
	},
}

// GetWSMessage retrieves a WSMessage from the pool
func GetWSMessage() *models.WSMessage {
	return WSMessagePool.Get().(*models.WSMessage)
}

// PutWSMessage returns a WSMessage to the pool
func PutWSMessage(msg *models.WSMessage) {
	// Clear all fields
	msg.Type = ""
	msg.Channel = ""
	msg.ID = ""

	WSMessagePool.Put(msg)
}
