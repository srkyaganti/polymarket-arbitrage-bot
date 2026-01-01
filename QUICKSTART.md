# Quick Start Guide

Get the Polymarket Arbitrage Bot running in 5 minutes.

## Step 1: Prerequisites

```bash
# Check Go version (1.24+ required)
go version

# Install required tools
make install-tools
```

## Step 2: Configuration

```bash
# 1. Create .env file
cp .env.example .env

# 2. Edit .env and add your credentials
nano .env
```

Minimum required variables:
```bash
CONFIG_PATH=./envs/config.yaml
PRIVATE_KEY=0xYOUR_PRIVATE_KEY_HERE
ALCHEMY_RPC_URL=https://polygon-mainnet.g.alchemy.com/v2/YOUR_KEY
```

## Step 3: Build

```bash
# Generate code and build
make build

# Verify binary was created
ls -lh bin/arbitrage-bot
```

## Step 4: Run

```bash
# Source environment variables
export $(cat .env | xargs)

# Run the bot
./bin/arbitrage-bot
```

You should see:
```
{"level":"info","msg":"Polymarket Arbitrage Bot starting..."}
{"level":"info","msg":"Wallet initialized","address":"0x..."}
{"level":"info","msg":"WebSocket connected","url":"wss://..."}
{"level":"info","msg":"Subscribed to markets","token_count":200}
{"level":"info","msg":"Arbitrage bot running","metrics":"http://localhost:8080/metrics"}
```

## Step 5: Verify It's Working

```bash
# Check health
curl http://localhost:8080/health
# Should return: ok

# Check metrics
curl http://localhost:8080/metrics | grep arbitrage
# Should show arbitrage_opportunities_total and other metrics

# Watch for opportunities (in another terminal)
curl -s http://localhost:8080/metrics | grep -E "(arbitrage_opportunities|ws_messages)"
```

## Testing Without Real Funds

The bot will detect and log opportunities without executing them (the execution code has TODO comments).

To enable execution, you'll need to:
1. Have USDC on Polygon in your wallet
2. Uncomment and wire up the Executor in main.go
3. Test with small amounts first!

## Common Issues

### "CONFIG_PATH env must be set"
```bash
# Make sure to export environment variables
export $(cat .env | xargs)
```

### "PRIVATE_KEY environment variable not set"
```bash
# Check .env file exists and has PRIVATE_KEY
cat .env | grep PRIVATE_KEY
```

### "No RPC endpoints available"
```bash
# At least one RPC endpoint must be valid
# Check ALCHEMY_RPC_URL or QUICKNODE_RPC_URL in .env
```

### WebSocket connection fails
```bash
# Check network connectivity
curl -I https://ws-subscriptions-clob.polymarket.com

# Check firewall isn't blocking WebSocket
```

### "No tokens to subscribe to"
```bash
# Markets are still loading. Wait a few seconds.
# Check logs for: "Markets fetched successfully"
```

## Next Steps

1. **Monitor performance**:
   ```bash
   # Start Grafana/Prometheus
   cd deploy
   docker-compose -f docker-compose.monitoring.yml up -d
   # Open http://localhost:3000
   ```

2. **Profile for bottlenecks**:
   ```bash
   # Enable pprof
   PPROF_ENABLED=true ./bin/arbitrage-bot
   # Access http://localhost:6060/debug/pprof
   ```

3. **Deploy to AWS**:
   ```bash
   # Test latency from different regions
   cd tools
   go run latency_test.go

   # Deploy to best region (likely us-east-2)
   export EC2_HOST=ec2-user@your-ec2-ip
   ./deploy/scripts/deploy.sh
   ```

4. **Enable execution** (when ready):
   - Uncomment executor wiring in main.go
   - Test with small amounts
   - Monitor closely

## Development Mode

For development with verbose logging:

```bash
# In envs/config.yaml, change:
logging:
  level: "debug"
  format: "console"

# Rebuild and run
make build && ./bin/arbitrage-bot
```

## Production Checklist

Before deploying with real funds:

- [ ] Test in development environment
- [ ] Verify WebSocket connection is stable
- [ ] Confirm arbitrage detection is working
- [ ] Test order signing (without submitting)
- [ ] Set up monitoring and alerts
- [ ] Start with small position sizes
- [ ] Monitor for 24 hours before scaling up
- [ ] Have circuit breakers for losses
- [ ] Set up notifications for critical errors

## Resources

- [Full README](README.md) - Complete documentation
- [Performance Guide](docs/PERFORMANCE_OPTIMIZATION_GUIDE.md) - Optimization details
- [Profiling Guide](PROFILING.md) - Performance profiling
- [Dashboard Guide](deploy/grafana/DASHBOARD_GUIDE.md) - Grafana setup

## Support

If you encounter issues:
1. Check the logs for error messages
2. Verify all environment variables are set
3. Test network connectivity to Polymarket APIs
4. Review the troubleshooting section in README.md
