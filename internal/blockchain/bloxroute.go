package blockchain

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/valyala/fasthttp"
	"go.uber.org/zap"
)

const (
	// BloXrouteEndpoint is the bloXroute BDN endpoint for Polygon
	BloXrouteEndpoint = "https://polygon.rpc.blxrbdn.com"
)

// BloXrouteClient provides fast transaction propagation via bloXroute BDN
type BloXrouteClient struct {
	client   *fasthttp.Client
	endpoint string
	authKey  string
	logger   *zap.Logger
}

// NewBloXrouteClient creates a new bloXroute client
func NewBloXrouteClient(authKey string, logger *zap.Logger) *BloXrouteClient {
	return &BloXrouteClient{
		client: &fasthttp.Client{
			MaxConnsPerHost:     10,
			MaxIdleConnDuration: 30 * time.Second,
			ReadTimeout:         5 * time.Second,
			WriteTimeout:        5 * time.Second,
		},
		endpoint: BloXrouteEndpoint,
		authKey:  authKey,
		logger:   logger,
	}
}

// SendRawTransaction sends a raw transaction via bloXroute BDN
func (b *BloXrouteClient) SendRawTransaction(rawTxHex string) (string, error) {
	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)

	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseResponse(resp)

	req.SetRequestURI(b.endpoint)
	req.Header.SetMethod(fasthttp.MethodPost)
	req.Header.SetContentType("application/json")

	// Add authentication header if provided
	if b.authKey != "" {
		req.Header.Set("Authorization", b.authKey)
	}

	// JSON-RPC request
	rpcReq := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "eth_sendRawTransaction",
		"params":  []string{rawTxHex},
		"id":      1,
	}

	body, err := json.Marshal(rpcReq)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req.SetBody(body)

	if err := b.client.Do(req, resp); err != nil {
		return "", fmt.Errorf("bloXroute request failed: %w", err)
	}

	// Parse response
	var result struct {
		Result string `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(resp.Body(), &result); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	if result.Error != nil {
		return "", fmt.Errorf("bloXroute RPC error [%d]: %s", result.Error.Code, result.Error.Message)
	}

	b.logger.Debug("Transaction sent via bloXroute",
		zap.String("tx_hash", result.Result),
	)

	return result.Result, nil
}

// Close closes the bloXroute client
func (b *BloXrouteClient) Close() {
	// FastHTTP clients don't need explicit cleanup
}
