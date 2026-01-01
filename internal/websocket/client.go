package websocket

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	"github.com/srkyaganti/polymarket-arbitrage-bot/internal/config"
)

// MessageHandler is a callback function for handling incoming messages
type MessageHandler func([]byte)

// Client manages the WebSocket connection to Polymarket
type Client struct {
	config config.WebSocketConfig
	conn   *websocket.Conn
	dialer *websocket.Dialer
	logger *zap.Logger

	// Message handler callback
	onMessage MessageHandler

	// Connection state
	mu        sync.RWMutex
	connected bool

	// Reconnection backoff
	reconnectDelay time.Duration

	// Context for graceful shutdown
	ctx    context.Context
	cancel context.CancelFunc
}

// NewClient creates a new WebSocket client
func NewClient(cfg config.WebSocketConfig, logger *zap.Logger, onMessage MessageHandler) *Client {
	ctx, cancel := context.WithCancel(context.Background())

	return &Client{
		config:         cfg,
		logger:         logger,
		onMessage:      onMessage,
		reconnectDelay: cfg.ReconnectMin,
		ctx:            ctx,
		cancel:         cancel,
		dialer: &websocket.Dialer{
			HandshakeTimeout: 10 * time.Second,
			// Custom NetDial to set TCP_NODELAY for low latency
			NetDial: func(network, addr string) (net.Conn, error) {
				conn, err := net.DialTimeout(network, addr, 10*time.Second)
				if err != nil {
					return nil, err
				}

				// Set TCP_NODELAY to disable Nagle's algorithm
				// This reduces latency by sending packets immediately
				if tcpConn, ok := conn.(*net.TCPConn); ok {
					if err := tcpConn.SetNoDelay(true); err != nil {
						logger.Warn("Failed to set TCP_NODELAY", zap.Error(err))
					}
					// Set linger to 0 for faster connection cleanup
					if err := tcpConn.SetLinger(0); err != nil {
						logger.Warn("Failed to set linger", zap.Error(err))
					}
				}

				return conn, nil
			},
		},
	}
}

// Connect establishes the WebSocket connection
func (c *Client) Connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	conn, _, err := c.dialer.DialContext(c.ctx, c.config.URL, nil)
	if err != nil {
		return fmt.Errorf("failed to connect: %w", err)
	}

	c.conn = conn
	c.connected = true
	c.reconnectDelay = c.config.ReconnectMin // Reset backoff on success

	// Configure connection
	c.conn.SetReadLimit(1024 * 1024) // 1MB max message size

	// Set up pong handler for connection health
	c.conn.SetPongHandler(func(appData string) error {
		// Reset read deadline on pong
		return c.conn.SetReadDeadline(time.Now().Add(c.config.PingInterval * 2))
	})

	c.logger.Info("WebSocket connected",
		zap.String("url", c.config.URL),
	)

	return nil
}

// Subscribe sends a subscription message for specific market tokens
func (c *Client) Subscribe(tokenIDs []string) error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if !c.connected {
		return fmt.Errorf("not connected")
	}

	// Polymarket subscription format
	msg := map[string]interface{}{
		"type":    "subscribe",
		"channel": "book",
		"markets": tokenIDs,
	}

	if err := c.conn.WriteJSON(msg); err != nil {
		return fmt.Errorf("failed to send subscription: %w", err)
	}

	c.logger.Info("Subscribed to markets",
		zap.Int("count", len(tokenIDs)),
	)

	return nil
}

// ReadLoop continuously reads messages from the WebSocket
// This should be run in a goroutine
func (c *Client) ReadLoop() {
	defer c.logger.Info("ReadLoop exited")

	for {
		select {
		case <-c.ctx.Done():
			return
		default:
			c.mu.RLock()
			conn := c.conn
			connected := c.connected
			c.mu.RUnlock()

			if !connected || conn == nil {
				time.Sleep(time.Second)
				continue
			}

			// Set read deadline
			if err := conn.SetReadDeadline(time.Now().Add(c.config.PingInterval * 2)); err != nil {
				c.logger.Error("Failed to set read deadline", zap.Error(err))
				c.handleDisconnect()
				continue
			}

			_, message, err := conn.ReadMessage()
			if err != nil {
				c.logger.Error("WebSocket read error", zap.Error(err))
				c.handleDisconnect()
				continue
			}

			// Process message via callback
			// This is the HOT PATH - keep it fast
			if c.onMessage != nil {
				c.onMessage(message)
			}
		}
	}
}

// PingLoop sends periodic pings to keep connection alive
// This should be run in a goroutine
func (c *Client) PingLoop() {
	ticker := time.NewTicker(c.config.PingInterval)
	defer ticker.Stop()
	defer c.logger.Info("PingLoop exited")

	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			c.mu.RLock()
			if c.connected && c.conn != nil {
				err := c.conn.WriteControl(
					websocket.PingMessage,
					[]byte{},
					time.Now().Add(5*time.Second),
				)
				if err != nil {
					c.logger.Warn("Ping failed", zap.Error(err))
				}
			}
			c.mu.RUnlock()
		}
	}
}

// handleDisconnect manages reconnection with exponential backoff
func (c *Client) handleDisconnect() {
	c.mu.Lock()
	c.connected = false
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}
	c.mu.Unlock()

	c.logger.Warn("Disconnected, attempting reconnection",
		zap.Duration("delay", c.reconnectDelay),
	)

	for {
		select {
		case <-c.ctx.Done():
			return
		default:
			time.Sleep(c.reconnectDelay)

			if err := c.Connect(); err != nil {
				c.logger.Error("Reconnection failed", zap.Error(err))

				// Exponential backoff
				c.reconnectDelay *= 2
				if c.reconnectDelay > c.config.ReconnectMax {
					c.reconnectDelay = c.config.ReconnectMax
				}
				continue
			}

			// Reconnected successfully
			c.logger.Info("Reconnected successfully")
			return
		}
	}
}

// Close gracefully closes the WebSocket connection
func (c *Client) Close() error {
	c.cancel() // Signal all goroutines to stop

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn != nil {
		// Send close frame
		err := c.conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
			time.Now().Add(5*time.Second),
		)
		if err != nil {
			c.logger.Warn("Failed to send close frame", zap.Error(err))
		}
		return c.conn.Close()
	}
	return nil
}

// IsConnected returns the current connection status
func (c *Client) IsConnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.connected
}
