# Polymarket Arbitrage Bot

High-performance arbitrage bot for Polymarket prediction markets, optimized for microsecond-level latency.

## Features

- **Real-time arbitrage detection** via WebSocket order book updates
- **Three arbitrage strategies**:
  - **Mint arbitrage**: When YES + NO asks > $1.00 (splitPosition + sell)
  - **Merge arbitrage**: When YES + NO bids < $1.00 (buy + mergePositions)
  - **Price arbitrage**: Underpriced token opportunities
- **High-performance architecture**:
  - FastHTTP for 45% lower HTTP overhead
  - easyjson for 6-7x faster JSON parsing
  - sync.Pool for zero-allocation hot paths
  - TCP_NODELAY for immediate packet transmission
  - Multi-RPC broadcasting for fastest transaction propagation
- **Microsecond-level observability** with Prometheus metrics
- **Production-ready** with systemd bare-metal deployment and monitoring stack

## Architecture

```
┌─────────────────┐
│   Gamma API     │──────┐
│  (Market Data)  │      │
└─────────────────┘      │
                         ▼
                   ┌──────────────┐
                   │ Market Service│
                   └──────┬────────┘
                          │
┌─────────────────┐       │       ┌──────────────────┐
│  WebSocket      │       │       │  Order Book      │
│  (Live Updates) │───────┼──────▶│  Manager         │
└─────────────────┘       │       └────────┬─────────┘
                          │                │
                          ▼                ▼
                   ┌──────────────────────────┐
                   │  Arbitrage Detector      │
                   └────────┬─────────────────┘
                            │
                            ▼
                   ┌──────────────────────────┐
                   │  Arbitrage Executor      │
                   └────┬──────────────┬──────┘
                        │              │
                        ▼              ▼
              ┌──────────────┐  ┌──────────────┐
              │  CLOB API    │  │  Polygon     │
              │  (Orders)    │  │  (CTF Ops)   │
              └──────────────┘  └──────────────┘
```

## Quick Start

### Prerequisites

- Go 1.24+
- Ethereum private key with USDC on Polygon
- RPC provider API keys (Alchemy/QuickNode recommended)

### Installation

```bash
# Clone repository
git clone https://github.com/srkyaganti/polymarket-arbitrage-bot
cd polymarket-arbitrage-bot

# Install dependencies
go mod download

# Install code generation tools
make install-tools

# Create .env file
cp .env.example .env
# Edit .env and fill in your values
```

### Configuration

1. **Set environment variables** in `.env`:

```bash
# Required
CONFIG_PATH=./envs/config.yaml
PRIVATE_KEY=0x... # Your Ethereum private key

# Recommended (premium RPC endpoints)
ALCHEMY_RPC_URL=https://polygon-mainnet.g.alchemy.com/v2/YOUR_KEY
QUICKNODE_RPC_URL=https://your-endpoint.quiknode.pro/YOUR_KEY

# Optional
BLOXROUTE_KEY=your_bloxroute_key
```

2. **Review `envs/config.yaml`** (defaults are production-ready):

```yaml
gamma:
  base_url: "https://gamma-api.polymarket.com/markets"
  limit: 100
  tag_id: 2  # Sports markets

websocket:
  url: "wss://ws-subscriptions-clob.polymarket.com/ws/market"
  ping_interval: 20s

arbitrage:
  threshold: 0.98  # 2% profit buffer

blockchain:
  chain_id: 137  # Polygon mainnet
  gas_multiplier: 1.5  # 50% gas premium for priority

logging:
  level: "info"
  format: "console"
```

### Build and Run

```bash
# Build (generates code and compiles)
make build

# Run
./bin/arbitrage-bot
```

## Development

### Code Generation

The bot uses code generation for performance:

```bash
# Generate easyjson serialization and contract bindings
make generate

# This creates:
# - internal/models/*_easyjson.go
# - internal/contracts/ctf.go
# - internal/contracts/erc20.go
```

### Testing

```bash
# Run tests
make test

# Run with coverage
go test -cover ./...

# Benchmark hot paths
go test -bench=. -benchmem ./internal/models
```

### Profiling

Enable pprof in development:

```bash
PPROF_ENABLED=true ./bin/arbitrage-bot
```

Access profiling at http://localhost:6060/debug/pprof

See [PROFILING.md](PROFILING.md) for detailed profiling guide.

## Deployment

### AWS EC2 Deployment (Recommended)

**Step 1: Test latency from multiple regions**

```bash
# Run latency test from different EC2 instances
bash scripts/test_latency.sh
```

Expected best region: **us-east-2 (Ohio)** based on Polymarket infrastructure.

The script measures:
- **Gamma API latency** - Market metadata fetching (less critical)
- **CLOB API latency** - Order placement/book data (critical for arbitrage)
- **WebSocket latency** - Real-time market updates (critical for opportunities)

**Target latencies for optimal arbitrage**:
- CLOB API: < 100ms (primary bottleneck)
- WebSocket: < 100ms (faster market updates = better arbitrage detection)
- Gamma API: < 200ms (used only for periodic updates)

If CLOB and WebSocket latencies are similar, they're likely in the same region. If WebSocket is significantly faster, Polymarket may have optimized their real-time infrastructure.

**Step 2: Launch EC2 instance**

Recommended instance: **c6i.xlarge** or **c7i.xlarge**
- Compute-optimized for single-thread performance
- Enhanced networking included
- Cost: ~$0.17/hr (c6i.xlarge in us-east-2)

**Step 3: Setup instance**

```bash
# SSH into instance
ssh ec2-user@your-ec2-ip

# Clone repository
git clone https://github.com/srkyaganti/polymarket-arbitrage-bot
cd polymarket-arbitrage-bot

# Run setup script (applies kernel tuning, installs systemd service)
./deploy/scripts/setup_instance.sh
```

**Step 4: Deploy application**

```bash
# From local machine
export EC2_HOST=ec2-user@your-ec2-ip
./deploy/scripts/deploy.sh
```

**Step 5: Verify deployment**

```bash
# Check service status
ssh $EC2_HOST 'sudo systemctl status arbitrage-bot'

# View logs
ssh $EC2_HOST 'sudo journalctl -u arbitrage-bot -f'

# Check metrics
ssh $EC2_HOST 'curl http://localhost:8080/metrics'
```

### Monitoring

**Start monitoring stack** (Prometheus + Grafana):

```bash
cd deploy
docker-compose -f docker-compose.monitoring.yml up -d
```

- **Prometheus**: http://localhost:9090
- **Grafana**: http://localhost:3000 (admin/admin)

See [deploy/grafana/DASHBOARD_GUIDE.md](deploy/grafana/DASHBOARD_GUIDE.md) for dashboard setup.

## Performance Optimizations

The bot implements aggressive optimizations for low-latency trading:

| Optimization | Impact | Status |
|--------------|--------|--------|
| **easyjson** | 6-7x faster JSON parsing | ✅ Implemented |
| **FastHTTP** | 45% lower HTTP overhead | ✅ Implemented |
| **sync.Pool** | Near-zero GC pressure | ✅ Implemented |
| **TCP_NODELAY** | Eliminates 40ms Nagle delay | ✅ Implemented |
| **Multi-RPC** | Parallel transaction broadcast | ✅ Implemented |
| **Pre-signing** | Orders ready instantly | ✅ Implemented |
| **μs Metrics** | Microsecond precision tracking | ✅ Implemented |
| **CPU Pinning** | Reduces context switching (Linux) | ✅ Implemented |

### Performance Targets

- WebSocket message parsing: **< 500μs** (p99)
- Arbitrage detection: **< 200μs** (p99)
- Order placement: **< 10ms** (p99)
- GC pause time: **< 1ms** (p99)

See [docs/PERFORMANCE_OPTIMIZATION_GUIDE.md](docs/PERFORMANCE_OPTIMIZATION_GUIDE.md) for detailed analysis.

## Project Structure

```
polymarket-arbitrage-bot/
├── cmd/
│   └── main.go                    # Application entry point
├── internal/
│   ├── arbitrage/                 # Arbitrage detection & execution
│   ├── auth/                      # EIP-712 order signing
│   ├── blockchain/                # Polygon integration
│   ├── boot/                      # Dependency injection setup
│   ├── clob/                      # Polymarket CLOB client
│   ├── config/                    # Configuration management
│   ├── contracts/                 # Generated contract bindings
│   ├── debug/                     # Profiling utilities
│   ├── metrics/                   # Prometheus metrics
│   ├── mev/                       # Marlin MEV bundles
│   ├── models/                    # Data structures
│   ├── orderbook/                 # Order book management
│   ├── pool/                      # Object pooling
│   ├── runtime/                   # CPU pinning (Linux)
│   ├── services/                  # Business logic
│   └── websocket/                 # WebSocket client
├── abi/                           # Contract ABIs
├── deploy/                        # Deployment configs
├── tools/                         # Utility tools
├── envs/                          # Configuration files
└── docs/                          # Documentation
```

## How It Works

### 1. Market Discovery
- Fetches active sports markets from Gamma API
- Extracts token IDs for YES/NO outcomes
- Registers markets in order book manager

### 2. Real-Time Monitoring
- Connects to Polymarket WebSocket
- Subscribes to order book updates for all tokens
- Parses updates with zero-allocation easyjson

### 3. Arbitrage Detection
- **Mint arbitrage**: Detects when YES_ASK + NO_ASK > 1.00
- **Merge arbitrage**: Detects when YES_BID + NO_BID < 1.00
- Calculates profit in basis points
- Filters by profitability threshold

### 4. Execution
- **For mint arbitrage**:
  1. Pre-sign CLOB sell orders
  2. Execute `splitPosition()` on Polygon
  3. Broadcast to multiple RPCs simultaneously
  4. Wait for confirmation (~5 seconds)
  5. Submit pre-signed sell orders immediately

- **For merge arbitrage**:
  1. Place buy orders on CLOB
  2. Wait for fills
  3. Execute `mergePositions()` to redeem USDC

## Security Considerations

- **Private key**: Loaded from `PRIVATE_KEY` env var
  - Never commit to git
  - Use environment files with restricted permissions (chmod 600)
  - Consider using encrypted keystores for production

- **API keys**: Loaded from environment variables
  - Rotate regularly
  - Monitor usage for unauthorized access

- **Network exposure**:
  - Metrics port (8080) should not be publicly accessible
  - Use firewall rules to restrict access
  - Consider VPN or SSH tunneling for monitoring

## Monitoring

### Key Metrics to Watch

```bash
# Check opportunities detected
curl -s http://localhost:8080/metrics | grep arbitrage_opportunities_total

# Check message processing latency
curl -s http://localhost:8080/metrics | grep ws_message_processing

# Check order success rate
curl -s http://localhost:8080/metrics | grep orders_placed_total

# Check GC pause times
curl -s http://localhost:8080/metrics | grep gc_pause
```

### Logs

```bash
# Development (console)
./bin/arbitrage-bot

# Production (systemd)
sudo journalctl -u arbitrage-bot -f
```

## Troubleshooting

### No opportunities detected
- Check WebSocket connection: `curl localhost:8080/metrics | grep ws_connection_status`
- Verify markets are loaded: Check logs for "Markets fetched"
- Adjust threshold: Lower `arbitrage.threshold` in config

### High latency
- Check you're in optimal AWS region (run `bash scripts/test_latency.sh`)
- Verify TCP_NODELAY is enabled (check WebSocket/CLOB logs)
- Profile with pprof to find bottlenecks

### Transactions failing
- Check USDC balance: Ensure sufficient collateral
- Verify private key is correct
- Check gas prices aren't too low
- Review transaction errors in logs

### Out of memory
- Monitor heap allocation: `curl localhost:8080/metrics | grep heap_alloc`
- Check for goroutine leaks: `curl localhost:6060/debug/pprof/goroutine`
- Verify sync.Pool is being used (check generated code)

## Advanced Features

### CPU Pinning (Linux Only)

For dedicated servers, pin critical goroutines to specific cores:

```go
import "github.com/srkyaganti/polymarket-arbitrage-bot/internal/runtime"

// In your hot path
if err := runtime.PinToCore(1); err != nil {
    logger.Warn("Failed to pin to CPU core", zap.Error(err))
}
defer runtime.UnpinFromCore()
```

Recommended layout for 4-core system:
- Core 0: System tasks
- Core 1: WebSocket processing (pinned)
- Core 2: Order execution (pinned)
- Core 3: Logging, metrics

### Marlin MEV Bundles (Experimental)

For mint arbitrage, try using Marlin MEV bundles:

```go
import "github.com/srkyaganti/polymarket-arbitrage-bot/internal/mev"

marlinClient := mev.NewMarlinClient(logger)
marlinClient.SendBundle([][]byte{signedTx}, targetBlock)
```

Note: Limited validator adoption as of 2025. Use multi-RPC as primary strategy.

## Documentation

- [Performance Optimization Guide](docs/PERFORMANCE_OPTIMIZATION_GUIDE.md) - Comprehensive optimization analysis
- [Profiling Guide](PROFILING.md) - Performance profiling and debugging
- [Dashboard Guide](deploy/grafana/DASHBOARD_GUIDE.md) - Grafana dashboard setup

## Cost Analysis

### Transaction Costs (Polygon)

| Operation | Gas | Cost @ 50 gwei |
|-----------|-----|----------------|
| USDC Approve (one-time) | ~46k | ~$0.002 |
| splitPosition (mint) | ~120k | ~$0.006 |
| mergePositions | ~100k | ~$0.005 |

### Infrastructure Costs (Monthly)

| Component | Option | Cost |
|-----------|--------|------|
| **EC2 Instance** | c6i.xlarge (us-east-2) | ~$120/mo |
| **RPC Calls** | Alchemy/QuickNode | ~$10-50/mo |
| **bloXroute BDN** | Premium (optional) | ~$300/mo |
| **Monitoring** | Local Prometheus/Grafana | Free |

**Total**: $130-470/month depending on RPC usage and bloXroute.

## License

MIT License - See LICENSE file for details

## Disclaimer

This software is provided for educational purposes. Trading carries risk of loss. Always test thoroughly before deploying with real funds. The authors assume no liability for losses incurred.

## Contributing

Contributions welcome! Please:
1. Fork the repository
2. Create a feature branch
3. Add tests for new functionality
4. Ensure all tests pass
5. Submit a pull request

## Support

- Issues: https://github.com/srkyaganti/polymarket-arbitrage-bot/issues
- Documentation: See `docs/` directory
- Performance questions: See PERFORMANCE_OPTIMIZATION_GUIDE.md
