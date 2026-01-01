package clob

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/valyala/fasthttp"
	"go.uber.org/zap"
)

const (
	// DefaultCLOBBaseURL is the default Polymarket CLOB API endpoint
	DefaultCLOBBaseURL = "https://clob.polymarket.com"
)

// Client is a high-performance HTTP client for the Polymarket CLOB
type Client struct {
	client  *fasthttp.Client
	baseURL string
	logger  *zap.Logger
}

// NewClient creates a new CLOB client with FastHTTP
func NewClient(baseURL string, logger *zap.Logger) *Client {
	if baseURL == "" {
		baseURL = DefaultCLOBBaseURL
	}

	return &Client{
		baseURL: baseURL,
		logger:  logger,
		client: &fasthttp.Client{
			// Connection pooling - CRITICAL for performance
			// Keeps connections alive to avoid TCP/TLS handshake per request
			MaxConnsPerHost: 100,

			// How long to keep idle connections in the pool
			MaxIdleConnDuration: 30 * time.Second,

			// Aggressive timeouts - fail fast rather than wait
			// Adjust based on observed p99 latencies
			ReadTimeout:  50 * time.Millisecond,
			WriteTimeout: 50 * time.Millisecond,

			// Total request timeout including connection
			MaxConnWaitTimeout: 100 * time.Millisecond,

			// Disable header normalization for lower latency
			DisableHeaderNamesNormalizing: true,

			// Enable TCP_NODELAY (disabled Nagle's algorithm)
			// This is automatic in fasthttp, but we note it here
		},
	}
}

// GetOrderBook fetches the order book for a token
func (c *Client) GetOrderBook(tokenID string) (*OrderBook, error) {
	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)

	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseResponse(resp)

	url := fmt.Sprintf("%s/book?token_id=%s", c.baseURL, tokenID)
	req.SetRequestURI(url)
	req.Header.SetMethod(fasthttp.MethodGet)

	if err := c.client.Do(req, resp); err != nil {
		return nil, fmt.Errorf("failed to get order book: %w", err)
	}

	if resp.StatusCode() != fasthttp.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode())
	}

	var book OrderBook
	if err := json.Unmarshal(resp.Body(), &book); err != nil {
		return nil, fmt.Errorf("failed to parse order book: %w", err)
	}

	return &book, nil
}

// PlaceOrder places an order on the CLOB
func (c *Client) PlaceOrder(order *OrderRequest) (*OrderResponse, error) {
	startTime := time.Now()

	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)

	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseResponse(resp)

	// Serialize order to JSON
	orderJSON, err := json.Marshal(order)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal order: %w", err)
	}

	// Configure request
	url := fmt.Sprintf("%s/order", c.baseURL)
	req.SetRequestURI(url)
	req.Header.SetMethod(fasthttp.MethodPost)
	req.Header.SetContentType("application/json")
	req.SetBody(orderJSON)

	// Execute request
	if err := c.client.Do(req, resp); err != nil {
		c.logger.Error("Order placement failed",
			zap.Error(err),
			zap.Duration("latency", time.Since(startTime)),
		)
		return nil, fmt.Errorf("failed to place order: %w", err)
	}

	// Copy response body (it's only valid until ReleaseResponse)
	body := make([]byte, len(resp.Body()))
	copy(body, resp.Body())

	c.logger.Info("Order placed",
		zap.Int("status", resp.StatusCode()),
		zap.Duration("latency", time.Since(startTime)),
	)

	if resp.StatusCode() != fasthttp.StatusOK && resp.StatusCode() != fasthttp.StatusCreated {
		return nil, fmt.Errorf("unexpected status code: %d, body: %s", resp.StatusCode(), string(body))
	}

	var orderResp OrderResponse
	if err := json.Unmarshal(body, &orderResp); err != nil {
		return nil, fmt.Errorf("failed to parse order response: %w", err)
	}

	return &orderResp, nil
}

// CancelOrder cancels an existing order
func (c *Client) CancelOrder(orderID string) error {
	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)

	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseResponse(resp)

	url := fmt.Sprintf("%s/order/%s", c.baseURL, orderID)
	req.SetRequestURI(url)
	req.Header.SetMethod(fasthttp.MethodDelete)

	if err := c.client.Do(req, resp); err != nil {
		return fmt.Errorf("failed to cancel order: %w", err)
	}

	if resp.StatusCode() != fasthttp.StatusOK && resp.StatusCode() != fasthttp.StatusNoContent {
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode())
	}

	return nil
}

// GetMarketPrice fetches the current market price for a token
func (c *Client) GetMarketPrice(tokenID string) (*MarketPrice, error) {
	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)

	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseResponse(resp)

	url := fmt.Sprintf("%s/price?token_id=%s", c.baseURL, tokenID)
	req.SetRequestURI(url)
	req.Header.SetMethod(fasthttp.MethodGet)

	if err := c.client.Do(req, resp); err != nil {
		return nil, fmt.Errorf("failed to get market price: %w", err)
	}

	if resp.StatusCode() != fasthttp.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode())
	}

	var price MarketPrice
	if err := json.Unmarshal(resp.Body(), &price); err != nil {
		return nil, fmt.Errorf("failed to parse market price: %w", err)
	}

	return &price, nil
}

// GetTrades fetches recent trades for a token
func (c *Client) GetTrades(tokenID string, limit int) ([]Trade, error) {
	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)

	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseResponse(resp)

	url := fmt.Sprintf("%s/trades?token_id=%s&limit=%d", c.baseURL, tokenID, limit)
	req.SetRequestURI(url)
	req.Header.SetMethod(fasthttp.MethodGet)

	if err := c.client.Do(req, resp); err != nil {
		return nil, fmt.Errorf("failed to get trades: %w", err)
	}

	if resp.StatusCode() != fasthttp.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode())
	}

	var trades []Trade
	if err := json.Unmarshal(resp.Body(), &trades); err != nil {
		return nil, fmt.Errorf("failed to parse trades: %w", err)
	}

	return trades, nil
}

// Close closes the client and releases resources
func (c *Client) Close() {
	// FastHTTP clients don't need explicit cleanup
	// Connections will be closed automatically
}
