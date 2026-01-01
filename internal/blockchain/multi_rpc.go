package blockchain

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"go.uber.org/zap"
)

// MultiRPCClient broadcasts transactions to multiple RPC endpoints simultaneously
type MultiRPCClient struct {
	clients []*ethclient.Client
	urls    []string
	logger  *zap.Logger
	mu      sync.RWMutex
}

// NewMultiRPCClient creates a new multi-RPC client
func NewMultiRPCClient(endpoints []string, logger *zap.Logger) (*MultiRPCClient, error) {
	clients := make([]*ethclient.Client, 0)
	urls := make([]string, 0)

	for _, endpoint := range endpoints {
		// Expand environment variables
		expandedEndpoint := os.ExpandEnv(endpoint)

		// Skip if environment variable is not set
		if strings.Contains(expandedEndpoint, "${") {
			logger.Debug("Skipping endpoint with unset env var",
				zap.String("endpoint", endpoint),
			)
			continue
		}

		client, err := ethclient.Dial(expandedEndpoint)
		if err != nil {
			logger.Warn("Failed to connect to RPC endpoint",
				zap.String("endpoint", expandedEndpoint),
				zap.Error(err),
			)
			continue
		}

		clients = append(clients, client)
		urls = append(urls, expandedEndpoint)

		logger.Debug("Connected to RPC endpoint",
			zap.String("endpoint", expandedEndpoint),
		)
	}

	if len(clients) == 0 {
		return nil, fmt.Errorf("no RPC endpoints available")
	}

	logger.Info("Multi-RPC client initialized",
		zap.Int("endpoints", len(clients)),
	)

	return &MultiRPCClient{
		clients: clients,
		urls:    urls,
		logger:  logger,
	}, nil
}

// BroadcastTransaction submits a transaction to ALL endpoints simultaneously
// Returns on first success (fastest endpoint wins)
func (m *MultiRPCClient) BroadcastTransaction(
	ctx context.Context,
	tx *types.Transaction,
) error {
	var wg sync.WaitGroup
	successChan := make(chan struct{}, 1)
	errorsChan := make(chan error, len(m.clients))

	m.mu.RLock()
	clients := m.clients
	urls := m.urls
	m.mu.RUnlock()

	m.logger.Debug("Broadcasting transaction to multiple endpoints",
		zap.String("tx_hash", tx.Hash().Hex()),
		zap.Int("endpoints", len(clients)),
	)

	for i, client := range clients {
		wg.Add(1)
		go func(c *ethclient.Client, url string) {
			defer wg.Done()

			err := c.SendTransaction(ctx, tx)
			if err == nil {
				// Signal success (non-blocking)
				select {
				case successChan <- struct{}{}:
					m.logger.Debug("Transaction accepted",
						zap.String("endpoint", url),
						zap.String("tx_hash", tx.Hash().Hex()),
					)
				default:
					// Another goroutine already succeeded
				}
			} else {
				errorsChan <- fmt.Errorf("%s: %w", url, err)
			}
		}(client, urls[i])
	}

	// Wait for completion in background
	go func() {
		wg.Wait()
		close(successChan)
		close(errorsChan)
	}()

	// Return on first success or context cancellation
	select {
	case <-successChan:
		m.logger.Info("Transaction broadcast successful",
			zap.String("tx_hash", tx.Hash().Hex()),
		)
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// GetPrimaryClient returns the first available client for reading
func (m *MultiRPCClient) GetPrimaryClient() *ethclient.Client {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if len(m.clients) > 0 {
		return m.clients[0]
	}
	return nil
}

// Close closes all RPC connections
func (m *MultiRPCClient) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, client := range m.clients {
		client.Close()
	}

	m.logger.Info("Multi-RPC client closed")
}
