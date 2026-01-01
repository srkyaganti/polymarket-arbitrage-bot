package models

//go:generate easyjson -all websocket.go

// WSMessage represents a generic WebSocket message
//
//easyjson:json
type WSMessage struct {
	Type    string `json:"type"`
	Channel string `json:"channel,omitempty"`
	ID      string `json:"id,omitempty"`
}

// SubscribeMessage is sent to subscribe to a token's order book
//
//easyjson:json
type SubscribeMessage struct {
	Type    string `json:"type"`
	Channel string `json:"channel"`
	ID      string `json:"id"`
}

// NewSubscribeMessage creates a subscription message for a token
func NewSubscribeMessage(tokenID string) SubscribeMessage {
	return SubscribeMessage{
		Type:    "subscribe",
		Channel: "book",
		ID:      tokenID,
	}
}

// BookUpdate represents an order book update from the WebSocket
//
//easyjson:json
type BookUpdate struct {
	Type      string      `json:"type"`
	ID        string      `json:"id"` // Token ID
	Asks      [][]string  `json:"asks,omitempty"`
	Bids      [][]string  `json:"bids,omitempty"`
	Timestamp int64       `json:"timestamp,omitempty"`
	Hash      string      `json:"hash,omitempty"`
}

// GetBestAsk returns the best (lowest) ask price from the update
// Returns price and true if asks exist, 0 and false otherwise
func (b *BookUpdate) GetBestAsk() (float64, bool) {
	if len(b.Asks) == 0 {
		return 0, false
	}

	// Asks should be sorted by price ascending, so first is best
	if len(b.Asks[0]) < 1 {
		return 0, false
	}

	var price float64
	_, err := parseFloat(b.Asks[0][0], &price)
	if err != nil {
		return 0, false
	}

	return price, true
}

// GetBestBid returns the best (highest) bid price from the update
// Returns price and true if bids exist, 0 and false otherwise
func (b *BookUpdate) GetBestBid() (float64, bool) {
	if len(b.Bids) == 0 {
		return 0, false
	}

	// Bids should be sorted by price descending, so first is best
	if len(b.Bids[0]) < 1 {
		return 0, false
	}

	var price float64
	_, err := parseFloat(b.Bids[0][0], &price)
	if err != nil {
		return 0, false
	}

	return price, true
}

// parseFloat is a helper to parse string to float64
func parseFloat(s string, result *float64) (bool, error) {
	var f float64
	n, err := parseFloatValue(s)
	if err != nil {
		return false, err
	}
	f = n
	*result = f
	return true, nil
}

func parseFloatValue(s string) (float64, error) {
	var f float64
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '.' {
			// Parse decimal part
			multiplier := 0.1
			for j := i + 1; j < len(s); j++ {
				if s[j] >= '0' && s[j] <= '9' {
					f += float64(s[j]-'0') * multiplier
					multiplier *= 0.1
				}
			}
			break
		}
		if c >= '0' && c <= '9' {
			f = f*10 + float64(c-'0')
		}
	}
	return f, nil
}
