package clob

import "time"

// OrderSide represents the side of an order
type OrderSide string

const (
	OrderSideBuy  OrderSide = "BUY"
	OrderSideSell OrderSide = "SELL"
)

// OrderType represents the type of order
type OrderType string

const (
	OrderTypeLimit OrderType = "LIMIT"
	OrderTypeMarket OrderType = "MARKET"
)

// Order represents a CLOB order
type Order struct {
	ID           string    `json:"id,omitempty"`
	MarketID     string    `json:"market_id"`
	TokenID      string    `json:"token_id"`
	Side         OrderSide `json:"side"`
	Type         OrderType `json:"type"`
	Price        string    `json:"price"`
	Size         string    `json:"size"`
	Expiration   int64     `json:"expiration"`
	Nonce        int64     `json:"nonce"`
	Signature    string    `json:"signature,omitempty"`
	Owner        string    `json:"owner,omitempty"`
	Status       string    `json:"status,omitempty"`
	FilledSize   string    `json:"filled_size,omitempty"`
	CreatedAt    time.Time `json:"created_at,omitempty"`
}

// OrderRequest represents a request to place an order
type OrderRequest struct {
	TokenID    string    `json:"token_id"`
	Side       OrderSide `json:"side"`
	Type       OrderType `json:"type"`
	Price      string    `json:"price"`
	Size       string    `json:"size"`
	Expiration int64     `json:"expiration"`
	Nonce      int64     `json:"nonce"`
	Signature  string    `json:"signature"`
}

// OrderResponse represents the response from placing an order
type OrderResponse struct {
	OrderID string `json:"order_id"`
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// OrderBook represents the order book for a token
type OrderBook struct {
	TokenID string          `json:"token_id"`
	Bids    [][]interface{} `json:"bids"` // [price, size] pairs
	Asks    [][]interface{} `json:"asks"` // [price, size] pairs
	Hash    string          `json:"hash"`
}

// MarketPrice represents the current market price
type MarketPrice struct {
	TokenID   string  `json:"token_id"`
	Price     float64 `json:"price"`
	BestBid   float64 `json:"best_bid"`
	BestAsk   float64 `json:"best_ask"`
	Timestamp int64   `json:"timestamp"`
}

// Trade represents a trade on the CLOB
type Trade struct {
	ID        string    `json:"id"`
	TokenID   string    `json:"token_id"`
	Side      OrderSide `json:"side"`
	Price     string    `json:"price"`
	Size      string    `json:"size"`
	Timestamp time.Time `json:"timestamp"`
}
