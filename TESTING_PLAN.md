# POLYMARKET ARBITRAGE BOT - COMPREHENSIVE TESTING PLAN

**Created**: 2026-01-01
**Region**: us-east-1 (confirmed optimal via latency testing)
**Status**: Ready for execution

---

## TABLE OF CONTENTS

1. [Phase 1: Infrastructure & Foundation](#phase-1-infrastructure--foundation)
2. [Phase 2: WebSocket Streaming Subsystem](#phase-2-websocket-streaming-subsystem)
3. [Phase 3: Market Filtering & Limits Subsystem](#phase-3-market-filtering--limits-subsystem)
4. [Phase 4: ERC20 Token Approval Subsystem](#phase-4-erc20-token-approval-subsystem)
5. [Phase 5: Database Persistence Subsystem](#phase-5-database-persistence-subsystem)
6. [Phase 6: Arbitrage Detection Subsystem](#phase-6-arbitrage-detection-subsystem)
7. [Phase 7: Order Execution Subsystem](#phase-7-order-execution-subsystem)
8. [Phase 8: Strategy Refinement Workflow](#phase-8-strategy-refinement-workflow)
9. [Phase 9: Complete End-to-End Test](#phase-9-complete-end-to-end-test)
10. [Testing Summary Table](#testing-summary-table)

---

## PHASE 1: INFRASTRUCTURE & FOUNDATION

### 1.1 Regional Deployment Validation

**Objective**: Confirm us-east-1 is optimal and document baseline metrics

**Status**: ✅ COMPLETE - THREE-REGION ANALYSIS DONE

**Test Results**:

1. **Latency Baseline Establishment** ✅
   - [x] Tested us-east-1 EC2 instance with 100 samples
   - [x] Tested us-east-2 EC2 instance with 100 samples
   - [x] Tested us-west-1 EC2 instance with 100 samples
   - [x] Documented p50, p95, p99 latencies for all endpoints
   - [x] Identified critical variance issue in us-west-1

2. **Key Findings** ✅
   - **us-east-1 (WINNER)**: p50=378ms (CLOB), p99=513ms (predictable, lowest variance)
   - **us-east-2 (ACCEPTABLE)**: p50=510ms (CLOB), p99=571ms (58ms slower, acceptable fallback)
   - **us-west-1 (REJECTED)**: p50=259ms (good), p99=831ms (bimodal distribution, unreliable for trading)

3. **Actual Results** ✅
   - REST API (CLOB p99): us-east-1=513ms, us-east-2=571ms, us-west-1=831ms
   - WebSocket (all excellent): us-east-1=8.98ms, us-east-2=8.63ms, us-west-1=8.44ms
   - Variance (p50→p99 spread): us-east-1=35ms (tight), us-east-2=61ms, us-west-1=572ms (CRITICAL)

**Artifacts Created**:
- [x] `scripts/runs/us-east-1-baseline.txt` (100 sample run)
- [x] `scripts/runs/us-east-2-baseline.txt` (100 sample run)
- [x] `scripts/runs/us-west-1-baseline.txt` (100 sample run)
- [x] `docs/LATENCY_REGION_COMPARISON.md` (comprehensive 3-region analysis)

**Recommendation**: Deploy to us-east-1 with us-east-2 as fallback. Do NOT use us-west-1 (bimodal latency distribution makes it unsuitable for time-critical arbitrage).

---

## PHASE 2: WEBSOCKET STREAMING SUBSYSTEM

### 2.1 WebSocket Connection Lifecycle

**Objective**: Validate connection establishment, keepalive, and reconnection

**Test Steps**:

#### 2.1.1 Initial Connection Test

```bash
# Modify internal/websocket/client.go to add debug logging
# Log: connection attempt, TCP_NODELAY setting, TLS handshake completion

# Run bot for 30 seconds, capture logs:
# 2026-01-01T14:23:45.123Z [websocket] Dialing ws-subscriptions-clob.polymarket.com:443
# 2026-01-01T14:23:45.234Z [websocket] TCP_NODELAY enabled
# 2026-01-01T14:23:45.456Z [websocket] WebSocket connected (52 tokens subscribed)
```

**Validation Checklist**:
- [ ] Connection established within 500ms
- [ ] All 52 tokens subscribed successfully
- [ ] No connection errors in logs
- [ ] Prometheus metric `websocket_connection_time_seconds` recorded

#### 2.1.2 Ping/Pong Keepalive Test

```bash
# Let bot run for 5 minutes, monitor:
# - Ping sent every 20 seconds (per config)
# - Pong received within 5 seconds of each ping
# - Read deadline reset on each pong

# Expected log pattern (every ~20s):
# 2026-01-01T14:24:05Z [websocket] Ping sent
# 2026-01-01T14:24:05.234Z [websocket] Pong received (234ms RTT)
```

**Validation Checklist**:
- [ ] Minimum 10 ping/pong cycles captured
- [ ] 100% pong response rate
- [ ] RTT consistent (<500ms variance)
- [ ] No read deadline timeouts

#### 2.1.3 Message Reception Test

```bash
# Monitor WebSocket message throughput during market activity
# Expected behavior: 10-50 book updates per second per token

# Capture for 1 minute:
grep "received.*message" logs.txt | wc -l  # Should be 600-3000
```

**Validation Checklist**:
- [ ] Receiving messages at expected rate
- [ ] Message parse time <500μs (check Prometheus histogram)
- [ ] No dropped messages (verify against broker timestamps)
- [ ] Zero JSON unmarshaling errors

#### 2.1.4 Disconnection & Reconnection Test

```bash
# Simulate network hiccup:
# 1. Let bot run normally for 30s
# 2. Kill WebSocket connection at network level (iptables, tc, or netcat)
# 3. Monitor reconnection behavior

# Expected pattern:
# 2026-01-01T14:25:00Z [websocket] Connection closed unexpectedly
# 2026-01-01T14:25:01Z [websocket] Reconnecting (attempt 1, backoff 1s)
# 2026-01-01T14:25:02Z [websocket] Reconnecting (attempt 2, backoff 2s)
# 2026-01-01T14:25:04Z [websocket] Connected successfully (attempt 2)
```

**Validation Checklist**:
- [ ] Exponential backoff working (1s, 2s, 4s, 8s, 16s, 30s, 30s...)
- [ ] Reconnection succeeds within 30 seconds
- [ ] Token subscriptions renewed after reconnect
- [ ] No data loss > 5 seconds
- [ ] Prometheus metric `websocket_reconnection_attempts` increments

#### 2.1.5 Message Type Coverage Test

```bash
# Subscribe and capture real message examples
# Verify parser handles all message types in websocket.go:
# - BookUpdate (primary)
# - Error messages
# - Connection confirmations
# - Subscription confirmations

# Run with mock/real broker, log each message type received
grep "type=" bot.log | sort | uniq -c
```

**Validation Checklist**:
- [ ] BookUpdate messages parsed correctly
- [ ] Fields extracted: type, token ID, timestamp, asks, bids
- [ ] Timestamp parsing consistent with market time
- [ ] All asks/bids arrays properly populated

**Success Criteria**: ✓
- WebSocket maintains persistent connection for >1 hour without manual intervention
- Automatic reconnection succeeds 100% of the time
- Message reception rate stays within ±5% of baseline

**Tools Needed**:
- Enhanced logging (add timestamps to websocket/client.go)
- Prometheus scraper for real-time metrics
- Network simulation tools (iptables, tc)

---

### 2.2 WebSocket Message Latency & Throughput

**Objective**: Validate message processing isn't bottleneck

#### 2.2.1 End-to-End Message Latency

```bash
# Measure: Book update received → Order book updated
# Use Prometheus histogram: websocket_message_latency_microseconds

# Run for 1 hour, analyze distribution:
curl -s http://localhost:9090/api/v1/query?query=\
  histogram_quantile(0.99,websocket_message_latency_microseconds) | jq

# Expected: p99 < 1000 microseconds (1ms)
```

**Validation Checklist**:
- [ ] p50 latency < 200μs
- [ ] p99 latency < 1000μs (1ms)
- [ ] p99.9 latency < 5000μs (5ms)
- [ ] No outliers >10ms (unless GC pause)

#### 2.2.2 Message Parsing Performance (easyjson)

```bash
# Verify easyjson marshaling is used and performant

# Check generated file exists:
ls -la internal/models/*_easyjson.go

# Benchmark (if test file exists):
go test -bench=BenchmarkUnmarshal ./internal/models -benchmem

# Expected: <100 ns/op for BookUpdate, 0 allocs/op
```

**Validation Checklist**:
- [ ] `*_easyjson.go` files exist and are current
- [ ] Unmarshaling completes in <100ns/op
- [ ] Zero allocation performance confirmed
- [ ] No reflection-based JSON operations in hot path

#### 2.2.3 Throughput Under Load

```bash
# Monitor during high-volume market activity (peak trading hours)
# or simulate with mock WebSocket server sending 100+ msg/sec

# Capture metrics:
# - Messages processed per second
# - Goroutine count (should stay stable)
# - Heap allocation rate
# - GC pause frequency

# Commands:
go tool pprof http://localhost:6060/debug/pprof/heap
go tool pprof http://localhost:6060/debug/pprof/goroutine
```

**Validation Checklist**:
- [ ] Handle 100+ msg/sec without latency degradation
- [ ] Goroutine count stays constant (<50 for WebSocket subsystem)
- [ ] Heap size stable (no memory leaks)
- [ ] GC <100ms pause duration

**Success Criteria**: ✓
- Message latency stays <1ms p99 during peak load
- Zero memory leaks detected in 1-hour continuous operation
- CPU usage scales linearly with message volume

---

## PHASE 3: MARKET FILTERING & LIMITS SUBSYSTEM

### 3.1 Gamma API Market Fetching

**Objective**: Validate market filtering and registration

#### 3.1.1 Basic Market Fetch

```bash
# Test internal/services/market.go FetchMarkets()

# Check current implementation:
cat internal/services/market.go | grep -A 20 "FetchMarkets"

# Manual API call (should match bot behavior):
curl -s "https://gamma-api.polymarket.com/markets?limit=100&active=true" | \
  jq 'length, .[0] | keys' > /tmp/market_sample.json

# Expected response (sample market):
{
  "id": "0x1234....",
  "question": "Will BTC exceed $100K by end of 2025?",
  "conditionId": "0xabcd...",
  "slug": "will-btc-exceed-100k-2025",
  "active": true,
  "tokens": [
    {
      "tokenId": "0x1111...",
      "outcome": "Yes"
    },
    {
      "tokenId": "0x2222...",
      "outcome": "No"
    }
  ]
}
```

**Validation Checklist**:
- [ ] Gamma API responds within 1 second
- [ ] Status code 200 for valid queries
- [ ] JSON parses without errors
- [ ] All required fields present in response

#### 3.1.2 Market Filtering by tag_id

```bash
# Test tag_id filtering (tag_id=2 for Sports)

# Configuration check:
grep -r "tag_id" internal/config/

# Query with tag_id:
curl -s "https://gamma-api.polymarket.com/markets?limit=100&tag_id=2&active=true" | \
  jq '.[].tags' | grep -i "sport"

# Expected: All returned markets have sports tag
```

**Validation Checklist**:
- [ ] tag_id parameter correctly passed to API
- [ ] Returned markets match filter criteria
- [ ] Response time <2 seconds (even with tag_id filter)
- [ ] Pagination works if >100 results

#### 3.1.3 Market Limit Testing

```bash
# Test different limit values (10, 50, 100, 500)

# Current default in config:
grep "limit:" internal/config/config.go

# Fetch with different limits:
for limit in 10 50 100 500; do
  time curl -s "https://gamma-api.polymarket.com/markets?limit=$limit&active=true" | \
    jq 'length' > /tmp/limit_$limit.txt
done

# Expected: Response time <2s for limit 100, <5s for limit 500
```

**Validation Checklist**:
- [ ] Each limit returns exactly N markets (or fewer if unavailable)
- [ ] Limit=100 completes <2 seconds (recommended default)
- [ ] Limit=500 completes <5 seconds
- [ ] Response size reasonable (<50MB)

#### 3.1.4 Market Freshness

```bash
# Verify market refresh interval (should be 5 minutes per main.go)

# Monitor logs for refresh timing:
grep "Refreshing markets" bot.log | head -5

# Expected output:
# 2026-01-01T14:23:00Z Refreshing markets (previous: 28 markets)
# 2026-01-01T14:28:00Z Refreshing markets (previous: 28 markets, new: 29 markets)
# 2026-01-01T14:33:00Z Refreshing markets (previous: 29 markets)
```

**Validation Checklist**:
- [ ] Refresh interval matches configuration (5 minutes)
- [ ] New markets detected and added
- [ ] Closed markets removed from active set
- [ ] Token subscriptions updated on WebSocket

#### 3.1.5 Error Handling

```bash
# Test API error scenarios:

# A. Network timeout
# B. API server error (500)
# C. Malformed response
# D. Rate limiting (429)

# Expected behavior: Log error, use cached market list, retry on next interval

# Simulate by blocking Gamma API temporarily:
sudo iptables -A OUTPUT -d gamma-api.polymarket.com -j DROP
# Let bot run, watch error handling
sudo iptables -D OUTPUT -d gamma-api.polymarket.com -j DROP
```

**Validation Checklist**:
- [ ] Errors logged with timestamp and reason
- [ ] Bot continues using previous market list (fallback)
- [ ] Retry occurs on next refresh interval
- [ ] Recovery happens automatically after API comes back

**Success Criteria**: ✓
- Market list fetches complete in <2 seconds
- Market registration maps 100% of tokens correctly
- Filtering by tag_id works as expected
- Error handling doesn't crash bot

---

### 3.2 Market Limit Strategy Testing

**Objective**: Validate ability to monitor selected subset of markets

#### 3.2.1 Current Strategy Assessment

```bash
# Review current market selection logic:
grep -r "tag_id\|market.*filter\|limit:" internal/ | head -20

# Determine if currently:
# - Fixed tag_id filter (Sports only)?
# - All active markets?
# - User-configurable list?
```

**Current State**: ⚠️ tag_id=2 (Sports) appears to be hardcoded

#### 3.2.2 Strategy 1: Single Market Testing (Baseline)

```yaml
# Modify config to test single market first:
# internal/config/config.yaml

gamma:
  limit: 1000
  tag_id: 2  # Sports
  active: true

# Or add new filter:
market_ids:  # Whitelist specific markets
    - "0x1234..."
    - "0x5678..."
```

**Test Steps**:
- Deploy with whitelist of 3-5 sports markets
- Verify WebSocket subscribes to exactly those token IDs
- Monitor arbitrage opportunities for those markets
- Expected: Fewer but more focused opportunities

#### 3.2.3 Strategy 2: Multi-Tag Expansion

```bash
# Available tags (query API):
curl -s "https://gamma-api.polymarket.com/tags" | jq '.[] | {id, label}' | head -20

# Example tags:
# - 1: Entertainment
# - 2: Sports
# - 3: Economics
# - 4: Politics
# - 5: Technology

# Test with multiple tag_ids:
# Fetch markets for tag_id=2,3,4 (Sports + Economics + Politics)
curl -s "https://gamma-api.polymarket.com/markets?limit=500&tags=2,3,4&active=true" | \
  jq 'length'
```

**Expected**: 50-200 total markets across tags

#### 3.2.4 Strategy 3: Liquidity-Based Filtering

```bash
# Filter by order book depth (only monitor markets with >$10k liquidity)

# Logic to implement:
# 1. Fetch all active markets
# 2. For each, check CLOB /book endpoint
# 3. Sum total bid/ask liquidity
# 4. Keep only markets >$10k depth

# Test implementation:
for market_id in $MARKETS; do
  liquidity=$(curl -s "https://clob.polymarket.com/book?token_id=$market_id" | \
    jq '[.bids[], .asks[]] | map(.[1] | tonumber) | add')
  [ "$liquidity" -gt 10000 ] && echo "Keep: $market_id ($liquidity)"
done
```

#### 3.2.5 Performance Impact Test

```bash
# Measure bot performance with different market counts:

# Scenario A: 10 markets (10 tokens)
# Scenario B: 50 markets (100 tokens)
# Scenario C: 200 markets (400 tokens)

# For each, measure:
# - WebSocket message rate (msg/sec)
# - CPU usage (%)
# - Memory usage (MB)
# - Opportunity detection latency (ms)
# - Order execution latency (ms)

# Commands:
time go run cmd/main.go  # 30-second run
top -b -n 1 | grep bot-process
ps aux | grep bot
```

**Expected Results**:
- Linear scaling of message rate with token count
- CPU <30% for 100 tokens
- Memory <200MB resident set size
- Opportunity detection <100ms

**Success Criteria**: ✓
- Can easily configure market subset via config
- WebSocket subscriptions match configured markets exactly
- Performance scales linearly with market count
- Option to filter by tag_id, whitelist, or liquidity

---

## PHASE 4: ERC20 TOKEN APPROVAL SUBSYSTEM

### 4.1 Initial Approval Transaction

**Objective**: Validate ERC20 approve() call for USDC to CTF contract

#### 4.1.1 Approval Setup & Verification

```bash
# Review current approval logic:
grep -r "Approve\|USDC\|CTF_MANAGER" internal/contracts/ internal/boot/

# Expected files:
# - internal/contracts/erc20.go (auto-generated binding)
# - internal/boot/blockchain.go (approval at startup)

# Check what token is used:
grep -r "0x[a-f0-9]\{40\}" internal/config/ | grep -i "usdc\|token"
```

**Current Configuration**: Need to verify USDC contract address and CTF Manager address

#### 4.1.2 Pre-Execution Checks

```bash
# Deploy to test environment (Polygon Mumbai testnet)

# 1. Check current USDC allowance:
cast call 0x... "allowance(address,address)" \
  "0xYourWalletAddress" "0xCTFManagerAddress" --rpc-url=$MUMBAI_RPC

# Expected: 0 (no prior approval)

# 2. Check USDC balance:
cast call 0x... "balanceOf(address)" \
  "0xYourWalletAddress" --rpc-url=$MUMBAI_RPC

# Expected: >0 (have testnet USDC)
```

#### 4.1.3 Approval Transaction Test

```bash
# Modify internal/boot/blockchain.go to add test approval logic

# Add debug logging:
log.Printf("Approving USDC for CTF Manager...")
log.Printf("Tx hash: %s", txHash)
log.Printf("Approval amount: max uint256")

# Expected transaction flow:
# 1. Build transaction (approve spender=CTFManager, amount=max uint256)
# 2. Sign with private key
# 3. Broadcast to Polygon mainnet (or testnet)
# 4. Wait for confirmation (12 blocks ~= 30 seconds)
# 5. Verify allowance was updated
```

**Validation Checklist**:
- [ ] Approval tx submitted successfully
- [ ] Tx hash returned immediately
- [ ] Tx confirmed within 60 seconds
- [ ] Gas used ~46,000 gwei (typical for ERC20 approve)
- [ ] Allowance updated to max uint256

#### 4.1.4 Post-Approval Verification

```bash
# Verify approval was applied:

# Check on-chain state:
cast call 0xUSDCAddress "allowance(address,address)" \
  "0xYourWalletAddress" "0xCTFManagerAddress" --rpc-url=$POLYGON_RPC

# Expected: 115792089237316195423570985008687907853269984665640564039457584007913129639935
# (max uint256 = 2^256 - 1)

# Or via Etherscan:
# https://polygonscan.com/token/0xaddress?a=0xwallet#tokenAnalytics
```

**Validation Checklist**:
- [ ] Allowance equals max uint256
- [ ] Allowance visible on-chain immediately
- [ ] Allowance persists across blocks

#### 4.1.5 Approval Idempotency

```bash
# Run bot again - approval should be checked first
# Expected behavior: Skip second approval (already approved)

# Logs should show:
# 2026-01-01T14:23:00Z [blockchain] Checking USDC allowance...
# 2026-01-01T14:23:01Z [blockchain] Allowance sufficient (max uint256)
# 2026-01-01T14:23:01Z [blockchain] Skipping approval (already approved)

# Or if re-running same private key:
# Should only happen once per deployment
```

**Validation Checklist**:
- [ ] Approval only submitted once (idempotent)
- [ ] Subsequent checks see existing approval
- [ ] No redundant approval transactions

**Success Criteria**: ✓
- Approval transaction succeeds first time
- Gas cost <100k (realistic for approve())
- Allowance confirmed on-chain
- Never re-approves if already approved

---

### 4.2 Token Transfer During Execution

**Objective**: Validate token transfers work post-approval

#### 4.2.1 Manual Transfer Test (Before Full Bot)

```bash
# Test with cast or web3.py before running full bot

# Send small test transfer:
cast send 0xUSDCAddress "transfer(address,uint256)" \
  "0xCTFManagerAddress" "1000000" \
  --private-key=$PRIVATE_KEY --rpc-url=$POLYGON_RPC

# Verify receipt:
cast call 0xUSDCAddress "balanceOf(address)" \
  "0xCTFManagerAddress" --rpc-url=$POLYGON_RPC

# Expected: Increased by 1,000,000 (1 USDC with 6 decimals)
```

#### 4.2.2 Transfer During Mint Arbitrage

```bash
# Monitor CTFManager.splitPosition() call
# This internally transfers USDC to split into positions

# Expected flow:
# 1. Transfer USDC from wallet → CTF Manager
# 2. CTF Manager mints YES + NO shares
# 3. Shares transferred to wallet

# Log monitoring:
grep "splitPosition\|transfer\|mint" bot.log
```

#### 4.2.3 Error Scenarios

```bash
# A. Insufficient balance
#    - Set USDC balance to $0
#    - Expected: Mint arbitrage rejected, logged as "insufficient balance"

# B. Approval revoked
#    - Manually set allowance to 0 on-chain
#    - Expected: Next mint attempt fails, logged, retried

# C. Transfer slippage
#    - Monitor CTFManager for balance changes
#    - Verify all transfers succeed or all fail (atomicity)
```

**Success Criteria**: ✓
- Transfer succeeds with approved allowance
- Failures logged clearly
- Mint/merge operations don't proceed with insufficient balance

---

## PHASE 5: DATABASE PERSISTENCE SUBSYSTEM

### 5.1 Database Setup & Schema

**Objective**: Establish database for market tracking and strategy refinement

**Current Issue**: ⚠️ No database integration found in codebase

**Recommended Approach**: PostgreSQL with go-migrate

#### 5.1.1 Database Selection & Setup

```bash
# Recommended: PostgreSQL (ACID compliance, JSON support)
# Alternative: SQLite (if simple testing locally)

# Docker setup (PostgreSQL):
docker run --name polymarket-db \
  -e POSTGRES_PASSWORD=postgres \
  -e POSTGRES_DB=polymarket_arbitrage \
  -p 5432:5432 \
  -d postgres:15-alpine

# Verify connection:
psql -h localhost -U postgres -d polymarket_arbitrage
```

#### 5.1.2 Schema Design

```sql
-- Markets table (track all monitored markets)
CREATE TABLE markets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    condition_id VARCHAR(255) UNIQUE NOT NULL,
    market_id VARCHAR(255) NOT NULL,
    question TEXT NOT NULL,
    slug VARCHAR(255),
    active BOOLEAN,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Market tokens (YES/NO outcomes)
CREATE TABLE market_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    market_id UUID NOT NULL REFERENCES markets(id),
    token_id VARCHAR(255) UNIQUE NOT NULL,
    outcome VARCHAR(10),  -- 'Yes' or 'No'
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Order book snapshots (for strategy refinement)
CREATE TABLE order_book_snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token_id VARCHAR(255) NOT NULL,
    timestamp BIGINT NOT NULL,  -- Unix milliseconds
    best_bid DECIMAL(18, 6),
    best_ask DECIMAL(18, 6),
    bid_depth DECIMAL(18, 2),   -- Total $ in bid orders
    ask_depth DECIMAL(18, 2),   -- Total $ in ask orders
    spread_bps INT,              -- Spread in basis points
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (token_id) REFERENCES market_tokens(token_id)
);

-- Arbitrage opportunities detected
CREATE TABLE opportunities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    market_id UUID NOT NULL REFERENCES markets(id),
    type VARCHAR(20),  -- 'mint' or 'merge' or 'price'
    yes_price DECIMAL(18, 6),
    no_price DECIMAL(18, 6),
    profit_bps INT,    -- Profit in basis points
    profit_usd DECIMAL(18, 2),
    execution_status VARCHAR(20) DEFAULT 'pending',  -- 'pending', 'executed', 'failed', 'missed'
    executed_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Executed trades
CREATE TABLE trades (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    opportunity_id UUID REFERENCES opportunities(id),
    trade_type VARCHAR(20),  -- 'buy', 'sell', 'mint', 'merge'
    amount DECIMAL(18, 6),
    price DECIMAL(18, 6),
    tx_hash VARCHAR(255),
    tx_status VARCHAR(20),  -- 'pending', 'confirmed', 'failed'
    gas_used BIGINT,
    gas_price DECIMAL(18, 9),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Create indexes for query performance
CREATE INDEX idx_markets_active ON markets(active) WHERE active = true;
CREATE INDEX idx_snapshots_token_time ON order_book_snapshots(token_id, timestamp DESC);
CREATE INDEX idx_opportunities_status ON opportunities(execution_status);
CREATE INDEX idx_trades_tx_hash ON trades(tx_hash);
```

#### 5.1.3 Migration Testing

```bash
# Use go-migrate for schema versioning:
go get -u github.com/golang-migrate/migrate/v4

# Create migration files:
migrate create -ext sql -dir db/migrations -seq init_schema

# Apply migrations:
migrate -path db/migrations -database \
  "postgresql://postgres:postgres@localhost:5432/polymarket_arbitrage?sslmode=disable" \
  up

# Verify schema created:
psql -h localhost -U postgres -d polymarket_arbitrage -c "\dt"
```

#### 5.1.4 Connection Pool Testing

```bash
# Test database connection reliability

# Connection string:
DSN="postgresql://user:password@localhost:5432/polymarket_arbitrage?sslmode=disable&pool_size=10&max_idle_time=5m"

# Verify connection pool:
# - Min connections: 2
# - Max connections: 20
# - Connection timeout: 5 seconds
# - Idle timeout: 5 minutes
```

**Success Criteria**: ✓
- Database connects without errors
- Schema created successfully
- Queries execute in <100ms
- Connection pool maintains stability

---

### 5.2 Market Persistence & Querying

**Objective**: Save market data and enable historical analysis

#### 5.2.1 Persist Markets on Fetch

```go
// Add to internal/services/market.go

func (s *MarketService) RegisterMarkets(markets []GammaMarket) error {
    for _, market := range markets {
        // Insert or update market
        _, err := s.db.Exec(
            `INSERT INTO markets (condition_id, market_id, question, slug, active)
             VALUES ($1, $2, $3, $4, $5)
             ON CONFLICT (condition_id) DO UPDATE SET
               market_id = $2, active = $5, updated_at = NOW()`,
            market.ConditionID,
            market.ID,
            market.Question,
            market.Slug,
            market.Active,
        )
        if err != nil {
            log.Printf("Error saving market: %v", err)
            continue
        }

        // Insert tokens
        for _, token := range market.Tokens {
            _, err := s.db.Exec(
                `INSERT INTO market_tokens (market_id, token_id, outcome)
                 VALUES ($1, $2, $3)`,
                market.ID,
                token.TokenID,
                token.Outcome,
            )
            if err != nil {
                log.Printf("Error saving token: %v", err)
            }
        }
    }
    return nil
}
```

**Test Steps**:
- Run bot for 5 minutes
- Query database:
  ```sql
  SELECT COUNT(*) FROM markets;
  SELECT COUNT(*) FROM market_tokens;
  ```
- Expected: 28-50 markets, 56-100 tokens

#### 5.2.2 Query Active Markets

```sql
-- Show all active markets
SELECT id, question, slug,
       (SELECT COUNT(*) FROM market_tokens WHERE market_id = markets.id) as token_count
FROM markets
WHERE active = true
ORDER BY created_at DESC;
```

**Validation**: All returned markets have active=true, token_count=2

#### 5.2.3 Track Market Changes

```sql
-- Detect new markets (added in last refresh)
SELECT question, slug, created_at
FROM markets
WHERE created_at > NOW() - INTERVAL '10 minutes'
ORDER BY created_at DESC;

-- Detect closed markets (newly inactive)
SELECT question, slug, updated_at
FROM markets
WHERE active = false
AND updated_at > NOW() - INTERVAL '10 minutes'
ORDER BY updated_at DESC;
```

#### 5.2.4 Database Size Monitoring

```bash
# Monitor growth over time (run for 1 day):

# Every hour, check table sizes:
psql -h localhost -U postgres -d polymarket_arbitrage << EOF
SELECT
    schemaname,
    tablename,
    pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename)) as size
FROM pg_tables
WHERE schemaname NOT IN ('pg_catalog', 'information_schema')
ORDER BY pg_total_relation_size(schemaname||'.'||tablename) DESC;
EOF

# Expected after 1 day:
# - markets: ~100 KB
# - market_tokens: ~50 KB
# - order_book_snapshots: 50-100 MB (depending on snapshot frequency)
```

**Success Criteria**: ✓
- Markets persist correctly to database
- 100% data integrity (no duplicates)
- Queries complete <100ms
- Storage growth reasonable

---

### 5.3 Order Book Snapshots for Strategy Analysis

**Objective**: Capture order book state for strategy refinement

#### 5.3.1 Implement Snapshot Collection

```go
// Add to internal/orderbook/snapshot.go (new file)

type OrderBookSnapshot struct {
    TokenID  string
    Timestamp int64
    BestBid  decimal.Decimal
    BestAsk  decimal.Decimal
    BidDepth decimal.Decimal
    AskDepth decimal.Decimal
    SpreadBps int
}

func (obm *OrderBookManager) CaptureSnapshot(tokenID string) (*OrderBookSnapshot, error) {
    ob, exists := obm.books[tokenID]
    if !exists {
        return nil, fmt.Errorf("token %s not found", tokenID)
    }

    // Calculate metrics
    bestBid := ob.BestBid()
    bestAsk := ob.BestAsk()
    spreadBps := calculateSpreadBps(bestBid, bestAsk)

    return &OrderBookSnapshot{
        TokenID:    tokenID,
        Timestamp:  time.Now().UnixMilli(),
        BestBid:    bestBid,
        BestAsk:    bestAsk,
        BidDepth:   ob.TotalBidDepth(),
        AskDepth:   ob.TotalAskDepth(),
        SpreadBps:  spreadBps,
    }, nil
}
```

#### 5.3.2 Periodic Snapshot Capture

```go
// Add to main.go or detector.go

// Capture snapshots every 10 seconds for 1 hour
ticker := time.NewTicker(10 * time.Second)
defer ticker.Stop()

for range ticker.C {
    for _, tokenID := range markets.GetAllTokenIDs() {
        snapshot, err := orderBookManager.CaptureSnapshot(tokenID)
        if err != nil {
            continue
        }

        // Save to database
        err = db.Exec(
            `INSERT INTO order_book_snapshots (...) VALUES (...)`,
            snapshot.TokenID, snapshot.Timestamp, ...
        )
    }
}
```

#### 5.3.3 Analysis Queries

```sql
-- Spread analysis (what's typical spread for each token?)
SELECT
    token_id,
    COUNT(*) as sample_count,
    MIN(spread_bps) as min_spread,
    PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY spread_bps) as median_spread,
    PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY spread_bps) as p95_spread,
    MAX(spread_bps) as max_spread,
    AVG(spread_bps) as avg_spread
FROM order_book_snapshots
WHERE created_at > NOW() - INTERVAL '1 day'
GROUP BY token_id
ORDER BY avg_spread DESC;

-- Volatility analysis
SELECT
    token_id,
    STDDEV(best_bid) as bid_volatility,
    STDDEV(best_ask) as ask_volatility
FROM order_book_snapshots
WHERE created_at > NOW() - INTERVAL '1 day'
GROUP BY token_id;

-- Liquidity analysis (depth over time)
SELECT
    token_id,
    DATE_TRUNC('minute', to_timestamp(timestamp / 1000)) as minute,
    AVG(bid_depth) as avg_bid_depth,
    AVG(ask_depth) as avg_ask_depth
FROM order_book_snapshots
WHERE created_at > NOW() - INTERVAL '1 day'
GROUP BY token_id, minute
ORDER BY token_id, minute DESC;
```

#### 5.3.4 Performance Under Capture Load

```bash
# Monitor impact of capturing snapshots every 10 seconds (52 tokens)
# = 520 DB writes/minute = 8.7 writes/second

# Expected impact:
# - Additional CPU: <5%
# - Additional memory: <50MB
# - DB query latency: <100ms
# - Write throughput: 10-100 MB/sec typical SSD
```

**Success Criteria**: ✓
- Snapshots capture accurately
- 100% of tokens snapshotted each interval
- DB writes don't block arbitrage detection
- Historical data queryable and meaningful

---

## PHASE 6: ARBITRAGE DETECTION SUBSYSTEM

### 6.1 Mint Arbitrage Detection

**Objective**: Validate detection logic triggers correctly

#### 6.1.1 Manual Calculation Test

```bash
# Find a market with YES_BID + NO_BID > $1.00 (merge arbitrage)
# OR: YES_ASK + NO_ASK < $1.00 (mint arbitrage)

# Query current prices:
curl -s "https://clob.polymarket.com/book?token_id=0x1234..." | \
  jq '{
    yes_best_bid: .bids[0][0],
    no_best_bid: .bids[0][0]  # Different token
  }' > /tmp/prices.json

# Manual calculation for merge:
YES_BID=0.65
NO_BID=0.36
MERGE_PROFIT=$( echo "scale=6; $YES_BID + $NO_BID - 1.00" | bc )

# If MERGE_PROFIT > 0:
# → Merge arbitrage should be detected
```

#### 6.1.2 Detection Threshold Testing

```bash
# Default threshold: 0.98 (2% profit buffer for gas)

# Test scenarios:
# A. Profit = 200 bps (2.0%) → Should trigger (above 98 bps buffer)
# B. Profit = 100 bps (1.0%) → Edge case (at 98 bps after 2% gas)
# C. Profit = 50 bps (0.5%) → Should NOT trigger

# Find markets with these profit levels and verify detection
```

#### 6.1.3 Monitor Detection Latency

```bash
# From WebSocket message arrival → detection
# Expected: <100ms

# Add timing to detector:
# internal/arbitrage/detector.go
start := time.Now()
opportunity := detectMintArbitrage(book1, book2)
latency := time.Since(start).Microseconds()

# Log and record metric
metrics.DetectionLatencyMicroseconds.Observe(float64(latency))
```

#### 6.1.4 False Positive Check

```bash
# Verify detector doesn't trigger on stale data

# Scenario: WebSocket lag = 5 seconds old data
# Decision: Should NOT execute (too risky)

# Implementation check:
# In executor, before executing:
staleness := time.Now().UnixMilli() - opportunity.Timestamp
if staleness > 5000 {  // 5 seconds
    log.Println("Opportunity too stale, skipping")
    return
}
```

**Success Criteria**: ✓
- Detection triggers when YES_BID + NO_BID > $1.00
- Profit calculation includes gas fees
- No false positives on stale data
- Latency <100ms from book update to detection

---

### 6.2 Merge Arbitrage Detection

**Objective**: Validate merge opportunity detection

#### 6.2.1 Manual Merge Scenario

```bash
# Find market where YES_BID + NO_BID > $1.00

# Example:
YES_BID=0.68
NO_BID=0.34
TOTAL_BID=$( echo "scale=6; $YES_BID + $NO_BID" | bc )  # = 1.02

# Profit before gas = $1.02 - $1.00 = $0.02 (200 bps)
# After gas (-80 bps): ~120 bps profit
# Expected: Should detect and execute
```

#### 6.2.2 Order Placement Sequence

```
Expected flow for merge:
1. Detect YES_BID=0.68, NO_BID=0.34
2. Submit market buy order for YES at 0.68
3. Submit market buy order for NO at 0.34
4. Wait for both fills (60 seconds max)
5. Once filled, call mergePositions()
6. Get back $1.00

Timeline: Detection (0ms) → Orders (10ms) → Fills (100-5000ms) → Merge (1000ms)
```

#### 6.2.3 Partial Fill Handling

```bash
# If only YES filled (at $0.68) but NO unfilled:
# Should NOT merge (only have 1 YES, no NO)

# Expected behavior:
# 1. Monitor both orders for fills
# 2. If both filled: execute merge
# 3. If only one filled after 60s: CANCEL both orders
# 4. Mark opportunity as MISSED
```

#### 6.2.4 Monitor Execution Success Rate

```sql
-- After running for 1 day:
SELECT
    type,
    COUNT(*) as total,
    COUNTIF(execution_status = 'executed') as success_count,
    ROUND(COUNTIF(execution_status = 'executed') / COUNT(*) * 100, 2) as success_rate,
    AVG(profit_usd) as avg_profit,
    MAX(profit_usd) as max_profit
FROM opportunities
WHERE created_at > NOW() - INTERVAL '1 day'
GROUP BY type;
```

**Success Criteria**: ✓
- Merge opportunities detected when YES_BID + NO_BID > $1.00
- Order placement succeeds for both positions
- Merge happens within 120 seconds of detection
- Success rate >80%

---

## PHASE 7: ORDER EXECUTION SUBSYSTEM

### 7.1 CLOB Order Placement

**Objective**: Validate order submission to Polymarket CLOB

#### 7.1.1 Pre-Signing Test

```bash
# Verify EIP-712 signature creation before broadcast

# Expected:
# 1. Create order struct (token_id, side, price, amount, expiry)
# 2. Hash according to EIP-712 standard
# 3. Sign with private key
# 4. Verify signature matches wallet

# Manual verification:
go test -v ./internal/clob -run TestSignOrder
```

#### 7.1.2 Order Submission Test

```bash
# Submit test order to CLOB

# Small test order:
ORDER = {
    token_id: "0x1234...",
    side: "BUY",
    price: 0.50,
    amount: 10,
    expiration: now() + 3600  # 1 hour
}

# POST to CLOB:
curl -X POST https://clob.polymarket.com/order \
  -H "Content-Type: application/json" \
  -d '{ ... ORDER JSON ... }'

# Expected response:
{
    "order_id": "0xabcd...",
    "status": "accepted",
    "timestamp": 1234567890
}
```

#### 7.1.3 Order Confirmation

```bash
# Verify order appears in order book:
curl -s "https://clob.polymarket.com/book?token_id=0x1234..." | \
  jq '.bids[] | select(.[2] == "0xabcd...")'  # order_id

# Expected: Order visible in book with correct price/amount
```

#### 7.1.4 Latency Measurement

```bash
# Time from order submission to acceptance

# Expected timeline:
# - Order created: 0ms
# - Signed: +1ms
# - Sent to CLOB: +2ms
# - CLOB receives: +50ms (network latency)
# - CLOB confirms: +10ms
# - Total: ~60ms

# Monitor Prometheus metric:
clob_order_submission_latency_ms percentile(0.99)
```

#### 7.1.5 Order Cancellation

```bash
# Test order cancellation if needed

# DELETE request:
curl -X DELETE https://clob.polymarket.com/order/0xabcd... \
  --data-raw '{ "order_id": "0xabcd..." }'

# Expected:
# - Response: {"status": "cancelled"}
# - Order disappears from book
```

**Success Criteria**: ✓
- Order submitted and accepted <100ms
- Order visible in order book immediately
- Signature valid and verified
- Cancellation works when needed

---

### 7.2 Mint/Merge Blockchain Transaction

**Objective**: Validate CTF Manager contract calls (splitPosition/mergePositions)

#### 7.2.1 Transaction Preparation

```bash
# Pre-flight checks before sending Tx:

# 1. Check nonce:
cast nonce 0xYourWallet --rpc-url=$POLYGON_RPC

# 2. Check gas price:
cast gas-price --rpc-url=$POLYGON_RPC

# 3. Estimate gas for transaction:
cast estimate 0xCTFManager "splitPosition(...)" \
  --from=0xYourWallet --rpc-url=$POLYGON_RPC

# Expected gas:
# - splitPosition (mint): ~200k gas
# - mergePositions: ~100k gas
```

#### 7.2.2 Mint Transaction Test

```bash
# Call CTFManager.splitPosition()

# Parameters:
# collateralToken = 0xUSDCAddress
# parentCollectionId = 0x... (standard for Polymarket)
# conditionId = 0x... (market's condition)
# partition = [1, 2]  # YES (1) and NO (2)
# amount = 1000000    # $1.00 in USDC (6 decimals)

# Submit transaction:
cast send 0xCTFManager "splitPosition(...)" \
  --private-key=$PRIVATE_KEY \
  --gas-limit=250000 \
  --gas-price=50 \  # 50 gwei
  --rpc-url=$POLYGON_RPC

# Expected response:
# transactionHash: 0x...
```

#### 7.2.3 Transaction Confirmation

```bash
# Monitor transaction status:
cast tx 0x... --rpc-url=$POLYGON_RPC | jq '{blockNumber, gasUsed, status}'

# Expected:
# - blockNumber: >0 (included in block)
# - status: 1 (successful)
# - gasUsed: 180-220k (less than estimate due to execution)
```

#### 7.2.4 Verify Outcomes

```bash
# After mint, wallet should have YES + NO shares

# Check balances:
cast call 0xYESToken "balanceOf(address)" 0xYourWallet --rpc-url=$POLYGON_RPC
cast call 0xNOToken "balanceOf(address)" 0xYourWallet --rpc-url=$POLYGON_RPC

# Expected: Both increased by 1000000 (1 unit each)
```

#### 7.2.5 Merge Transaction Test

```bash
# Call CTFManager.mergePositions()

# Parameters:
# collateralToken = 0xUSDCAddress
# parentCollectionId = 0x...
# conditionId = 0x...
# partition = [1, 2]
# amount = 1000000  # Merge 1 YES + 1 NO

# Submit:
cast send 0xCTFManager "mergePositions(...)" \
  --private-key=$PRIVATE_KEY \
  --gas-limit=150000 \
  --rpc-url=$POLYGON_RPC
```

#### 7.2.6 Gas Cost Analysis

```bash
# Track gas costs for cost-benefit analysis:

# Expected costs:
# - Mint: 200k gas × 50 gwei × 0.001 $/gwei = $10
# - Merge: 100k gas × 50 gwei × 0.001 $/gwei = $5
# - Total per arb: $15 in gas
# - Minimum profit needed: >$20 (1.3% on $1500 position)

# Track over time:
SELECT
    trade_type,
    COUNT(*) as count,
    AVG(gas_used) as avg_gas,
    AVG(gas_price) as avg_gas_price,
    AVG(gas_used * gas_price * 0.000000001 * 2600) as avg_cost_usd
FROM trades
WHERE created_at > NOW() - INTERVAL '1 day'
GROUP BY trade_type;
```

**Success Criteria**: ✓
- splitPosition succeeds with correct balance changes
- mergePositions succeeds and redeems to USDC
- Gas costs <$10 per transaction
- Transaction confirmation <90 seconds

---

## PHASE 8: STRATEGY REFINEMENT WORKFLOW

### 8.1 Daily Analysis Report

**Objective**: Review bot performance and identify improvements

#### 8.1.1 Generate Daily Report

```sql
-- Query template for daily analysis:

SELECT
    DATE(created_at) as date,
    COUNT(*) as opportunities_found,
    COUNTIF(execution_status = 'executed') as executed,
    COUNTIF(execution_status = 'missed') as missed,
    COUNTIF(execution_status = 'failed') as failed,
    AVG(profit_bps) as avg_profit_bps,
    SUM(profit_usd) as total_profit_usd,
    MAX(profit_usd) as max_single_profit,
    MODE(market_id) as most_active_market
FROM opportunities
WHERE created_at > NOW() - INTERVAL '1 day'
GROUP BY DATE(created_at);
```

#### 8.1.2 Identify Underperforming Markets

```sql
-- Markets with low execution rate:
SELECT
    m.question,
    COUNT(o.id) as opportunities,
    COUNTIF(o.execution_status = 'executed') as successful,
    ROUND(COUNTIF(o.execution_status = 'executed') / COUNT(o.id) * 100, 2) as success_rate,
    AVG(o.profit_bps) as avg_profit_bps
FROM opportunities o
JOIN markets m ON o.market_id = m.id
WHERE o.created_at > NOW() - INTERVAL '1 day'
GROUP BY m.id
HAVING COUNT(o.id) > 10
ORDER BY success_rate ASC;

-- Action: Remove markets with <50% success rate
```

#### 8.1.3 Liquidity vs Profit Analysis

```sql
-- Correlate liquidity with execution success:
SELECT
    token_id,
    AVG(bid_depth + ask_depth) as avg_total_depth,
    -- Find corresponding opportunities
    ROUND(AVG(opportunity.profit_bps), 2) as avg_profit_bps
FROM order_book_snapshots
WHERE created_at > NOW() - INTERVAL '1 day'
GROUP BY token_id
ORDER BY avg_total_depth DESC;

-- Decision: Focus on markets with >$50k liquidity
```

#### 8.1.4 Time-of-Day Analysis

```sql
-- When are most opportunities available?
SELECT
    EXTRACT(HOUR FROM created_at) as hour_utc,
    COUNT(*) as opportunity_count,
    AVG(profit_bps) as avg_profit,
    COUNTIF(execution_status = 'executed') / COUNT(*) as success_rate
FROM opportunities
WHERE created_at > NOW() - INTERVAL '7 days'
GROUP BY EXTRACT(HOUR FROM created_at)
ORDER BY opportunity_count DESC;

-- Decision: Focus bot on peak hours, reduce elsewhere
```

**Actionable Outputs**:
- [ ] Remove bottom 20% worst-performing markets by success rate
- [ ] Update market whitelist to only high-liquidity markets
- [ ] Adjust bot schedule for peak hours only
- [ ] Increase profit threshold during low-volume hours

---

### 8.2 Gas Fee Optimization

**Objective**: Minimize transaction costs

#### 8.2.1 Gas Price Tracking

```bash
# Monitor Polygon gas prices (Gwei) over time:

# Sample every 5 minutes:
for i in {1..288}; do  # 24 hours
    cast gas-price --rpc-url=$POLYGON_RPC >> gas_prices.log
    sleep 300
done

# Analyze:
# - Min, max, avg gas price
# - Volatility (std dev)
# - Optimal times to trade (low gas periods)
```

#### 8.2.2 Dynamic Gas Pricing Strategy

```bash
# Implement based on findings:

# Off-peak (low gas): 30 gwei
# Normal: 40 gwei
# Peak: 60 gwei

# Only execute arbs when:
# profit_bps > (gas_cost_bps / execution_probability)
```

#### 8.2.3 Multi-RPC Redundancy Impact

```bash
# Broadcasting to multiple RPC endpoints adds latency
# Measure:

# Single RPC:
time cast send ... --rpc-url=$ALCHEMY_RPC

# Multi RPC (parallel):
time go run cmd/main.go  # Uses multi_rpc.go

# Expected overhead: <10ms (negligible)
```

---

### 8.3 Order Placement Optimization

**Objective**: Improve fill rates

#### 8.3.1 Current Fill Rate Analysis

```sql
-- What % of placed orders actually fill?
SELECT
    COUNTIF(execution_status = 'executed') / COUNT(*) as fill_rate,
    COUNT(*) as total_orders,
    AVG(EXTRACT(EPOCH FROM executed_at - created_at)) as avg_fill_time_seconds
FROM trades
WHERE created_at > NOW() - INTERVAL '7 days'
AND trade_type IN ('BUY', 'SELL');  -- Excludes mint/merge

-- Expected: 70-90% fill rate
```

#### 8.3.2 Spread-Based Price Improvement

```bash
# Instead of market order at best ask: 0.72
# Try limit order slightly inside: 0.71 (save 1 bps)
# Risk: Doesn't fill

# Test matrix:
# A. Market order (0.72): Fast fill, worse price
# B. Limit at best ask (0.72): Very fast fill
# C. Limit at midpoint (0.71): Might not fill
# D. Limit at best ask - 1 bps (0.71): Might not fill

# Run each strategy for 1 hour, compare:
# - Fill rate
# - Average fill price
# - Time to fill
# - Realized profit
```

#### 8.3.3 Order Timeout Optimization

```bash
# Current timeout for merge trades: 60 seconds
# Test different timeouts:

# A. 30 seconds: Faster, but more misses
# B. 60 seconds: Current, balanced
# C. 120 seconds: More fills, but order book might change

# Measure for each:
# - Completion rate
# - Slippage from initial quote
```

---

## PHASE 9: COMPLETE END-TO-END TEST

### 9.1 24-Hour Production Test

**Objective**: Validate entire system under real conditions

**Setup**:
1. Deploy on us-east-1 EC2
2. Configure for real mainnet (with small position sizing)
3. Enable all monitoring and logging
4. Set up database with production schema

**Monitoring**:
```bash
# Terminal 1: Watch logs
tail -f /var/log/bot/bot.log | grep -E "opportunity|executed|error"

# Terminal 2: Monitor metrics
watch -n 1 "curl -s http://localhost:9090/api/v1/query?query=up | jq"

# Terminal 3: Database size
watch -n 60 "psql -c 'SELECT COUNT(*) as opportunities, SUM(profit_usd) as total_profit FROM opportunities WHERE created_at > NOW() - INTERVAL 1 hour;'"
```

**Success Criteria** ✓:
- [ ] No crashes in 24 hours
- [ ] Opportunities detected and executed
- [ ] Total profit > gas fees (positive ROI)
- [ ] Database integrity maintained
- [ ] All subsystems working together

---

## TESTING SUMMARY TABLE

| Subsystem | Test Priority | Est. Time | Success Metric |
|---|---|---|---|
| **WebSocket Connection** | 🔴 Critical | 2 hours | 100% uptime, <1ms latency |
| **Market Fetching** | 🔴 Critical | 1 hour | <2s fetch time, 100% accuracy |
| **Arbitrage Detection** | 🔴 Critical | 3 hours | >95% detection rate, <100ms latency |
| **Order Placement** | 🔴 Critical | 2 hours | >80% fill rate, <100ms submission |
| **Blockchain Execution** | 🔴 Critical | 2 hours | 100% success, <90s confirmation |
| **Database Persistence** | 🟡 High | 2 hours | Zero data loss, <100ms queries |
| **Market Filtering** | 🟡 High | 1 hour | Configurable filtering works |
| **Token Approval** | 🟡 High | 30 min | One-time approval succeeds |
| **Performance Analysis** | 🟢 Medium | 4 hours | Identify optimizations |
| **24h Production Test** | 🟢 Medium | 24 hours | System stability confirmed |

---

## NEXT STEPS

### Immediate Priority (Today)
1. **Phase 1**: Confirm us-east-1 latency baseline (run expanded latency test)
2. **Phase 2**: Test WebSocket connection lifecycle (quick 1-hour test)
3. **Phase 3**: Validate market filtering with current config

### Short-term (This Week)
4. **Phase 4**: Implement ERC20 approval on testnet (Mumbai)
5. **Phase 5**: Set up PostgreSQL and schema
6. **Phase 7**: Test order placement with mock orders

### Production (Before Going Live)
7. Run complete **Phase 9: 24-hour production test** with real transactions but small position sizing

---

## TRACKING CHECKLIST

Use this section to track your progress through the testing phases:

### Phase 1: Infrastructure & Foundation
- [x] Latency baseline established (100+ samples per region)
- [x] Latency documented: us-east-1=513ms (p99), us-east-2=571ms (p99), us-west-1=831ms (p99)
- [x] Regional comparison complete - us-west-1 rejected (bimodal distribution)
- [x] **PHASE 1.1 COMPLETE**: us-east-1 confirmed as optimal deployment region

### Phase 2: WebSocket Streaming
- [ ] Connection lifecycle tested (2.1.1-2.1.5)
- [ ] Message latency validated (2.2.1-2.2.3)
- [ ] Reconnection working properly

### Phase 3: Market Filtering
- [ ] Gamma API fetching validated (3.1.1-3.1.5)
- [ ] Market filtering strategies tested (3.2.1-3.2.5)
- [ ] Performance baseline documented

### Phase 4: Token Approval
- [ ] ERC20 approval transaction succeeded (4.1.1-4.1.5)
- [ ] Token transfers validated (4.2.1-4.2.3)
- [ ] Approval idempotency confirmed

### Phase 5: Database
- [ ] PostgreSQL schema deployed (5.1.1-5.1.4)
- [ ] Market persistence working (5.2.1-5.2.4)
- [ ] Snapshot capture implemented (5.3.1-5.3.4)

### Phase 6: Arbitrage Detection
- [ ] Mint arbitrage detection tested (6.1.1-6.1.4)
- [ ] Merge arbitrage detection tested (6.2.1-6.2.4)
- [ ] Detection accuracy >95%

### Phase 7: Order Execution
- [ ] CLOB order placement validated (7.1.1-7.1.5)
- [ ] Blockchain transactions tested (7.2.1-7.2.6)
- [ ] Gas cost analysis complete

### Phase 8: Strategy Refinement
- [ ] Daily analysis report setup (8.1.1-8.1.4)
- [ ] Gas optimization identified (8.2.1-8.2.3)
- [ ] Order placement optimized (8.3.1-8.3.3)

### Phase 9: End-to-End
- [ ] 24-hour production test completed
- [ ] All success criteria met
- [ ] Ready for mainnet deployment

---

**Last Updated**: 2026-01-01
**Status**: Ready for execution
**Next Review**: After Phase 1 completion
