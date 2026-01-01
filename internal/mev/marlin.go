package mev

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/valyala/fasthttp"
	"go.uber.org/zap"
)

const (
	// MarlinRelayURL is the Marlin MEV-Bor relay endpoint
	MarlinRelayURL = "https://bor.txrelay.marlin.org/"

	// MaxBundleSize is the maximum number of transactions per bundle
	MaxBundleSize = 5

	// MaxBundleGas is the maximum gas limit per bundle
	MaxBundleGas = 2500000
)

// MarlinClient provides MEV bundle submission via Marlin relay
type MarlinClient struct {
	client *fasthttp.Client
	logger *zap.Logger
}

// NewMarlinClient creates a new Marlin MEV client
func NewMarlinClient(logger *zap.Logger) *MarlinClient {
	return &MarlinClient{
		client: &fasthttp.Client{
			MaxConnsPerHost:     10,
			MaxIdleConnDuration: 30 * time.Second,
			ReadTimeout:         10 * time.Second,
			WriteTimeout:        10 * time.Second,
		},
		logger: logger,
	}
}

// Bundle represents a Marlin MEV bundle
type Bundle struct {
	Txs         []string `json:"txs"`         // Signed raw transactions (hex with 0x prefix)
	BlockNumber string   `json:"blockNumber"` // Target block number (hex)
}

// SendBundle submits a bundle to the Marlin relay
// Note: Marlin MEV-Bor has limited validator adoption as of 2025
// Use this experimentally to test if it provides any advantage
func (m *MarlinClient) SendBundle(signedTxs [][]byte, targetBlock uint64) error {
	if len(signedTxs) == 0 {
		return fmt.Errorf("bundle must contain at least one transaction")
	}

	if len(signedTxs) > MaxBundleSize {
		return fmt.Errorf("bundle size %d exceeds maximum %d", len(signedTxs), MaxBundleSize)
	}

	// Convert transactions to hex strings
	txHexes := make([]string, len(signedTxs))
	for i, tx := range signedTxs {
		txHexes[i] = hexutil.Encode(tx)
	}

	bundle := Bundle{
		Txs:         txHexes,
		BlockNumber: hexutil.EncodeUint64(targetBlock),
	}

	// Create JSON-RPC request
	rpcReq := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "eth_sendBundle",
		"params":  []interface{}{bundle},
		"id":      1,
	}

	body, err := json.Marshal(rpcReq)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)

	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseResponse(resp)

	req.SetRequestURI(MarlinRelayURL)
	req.Header.SetMethod(fasthttp.MethodPost)
	req.Header.SetContentType("application/json")
	req.SetBody(body)

	if err := m.client.Do(req, resp); err != nil {
		return fmt.Errorf("bundle submission failed: %w", err)
	}

	// Parse response
	var result struct {
		Result interface{} `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(resp.Body(), &result); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}

	if result.Error != nil {
		return fmt.Errorf("bundle rejected [%d]: %s", result.Error.Code, result.Error.Message)
	}

	m.logger.Info("Bundle submitted to Marlin relay",
		zap.Int("tx_count", len(signedTxs)),
		zap.Uint64("target_block", targetBlock),
	)

	return nil
}

// SimulateBundle would simulate a bundle, but Marlin doesn't support eth_callBundle
// This is a limitation compared to Flashbots
func (m *MarlinClient) SimulateBundle(signedTxs [][]byte, targetBlock uint64) error {
	return fmt.Errorf("bundle simulation not supported by Marlin MEV-Bor")
}

// Close closes the Marlin client
func (m *MarlinClient) Close() {
	// FastHTTP clients don't need explicit cleanup
}

// Note: Marlin MEV-Bor Limitations
// - No eth_callBundle (can't simulate before sending)
// - Unknown validator adoption (may not be widely used)
// - Max 5 transactions per bundle
// - Max 2.5M gas per bundle
// - Best effort delivery (no guarantees)
//
// For Polymarket arbitrage, Marlin has limited usefulness because:
// 1. CLOB orders are off-chain (can't bundle with blockchain tx)
// 2. Can only bundle the mint/merge transaction itself
// 3. Uncertainty about validator adoption means it may not help
//
// Recommendation: Use multi-RPC broadcast as primary strategy,
// try Marlin as an experimental addition
