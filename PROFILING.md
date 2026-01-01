# Performance Profiling Guide

This guide explains how to profile the arbitrage bot for performance optimization.

## Prerequisites

```bash
# Install graphviz for visualization
# macOS:
brew install graphviz

# Linux:
sudo apt-get install graphviz
```

## pprof Server

The bot exposes pprof endpoints on port `6060` (development only):

```bash
# Start the bot with pprof enabled
PPROF_ENABLED=true ./bin/arbitrage-bot
```

Available endpoints:
- http://localhost:6060/debug/pprof - Index page
- http://localhost:6060/debug/pprof/heap - Heap profile
- http://localhost:6060/debug/pprof/goroutine - Goroutine profile
- http://localhost:6060/debug/pprof/profile - CPU profile (30s by default)
- http://localhost:6060/debug/pprof/trace - Execution trace

## CPU Profiling

### Capture 30-second CPU profile

```bash
curl http://localhost:6060/debug/pprof/profile?seconds=30 > cpu.prof
```

### Analyze CPU profile

```bash
# Interactive mode
go tool pprof cpu.prof

# Commands in interactive mode:
# top10      - Show top 10 functions by CPU usage
# list FUNC  - Show source code for FUNC
# web        - Generate SVG visualization (requires graphviz)
# pdf        - Generate PDF visualization
```

### Web-based visualization

```bash
go tool pprof -http=:8081 cpu.prof
# Opens browser at http://localhost:8081
```

### Identify hot paths

```bash
# Show functions using >10% CPU
go tool pprof -top cpu.prof | grep -E "^[0-9]+"

# Focus on specific package
go tool pprof -focus=arbitrage cpu.prof
```

## Heap (Memory) Profiling

### Capture heap profile

```bash
curl http://localhost:6060/debug/pprof/heap > heap.prof
```

### Analyze memory usage

```bash
# Show objects allocated
go tool pprof -alloc_objects heap.prof

# Show allocated bytes
go tool pprof -alloc_space heap.prof

# Show in-use objects (objects not yet GC'd)
go tool pprof -inuse_objects heap.prof

# Show in-use bytes
go tool pprof -inuse_space heap.prof
```

### Find memory leaks

```bash
# Compare two heap profiles
go tool pprof -base=heap1.prof heap2.prof

# This shows memory growth between the two captures
```

### Web visualization

```bash
go tool pprof -http=:8081 heap.prof
```

## Goroutine Profiling

### Capture goroutine profile

```bash
curl http://localhost:6060/debug/pprof/goroutine > goroutine.prof
```

### Analyze goroutines

```bash
# View goroutine stacks
go tool pprof goroutine.prof

# In interactive mode:
# top     - Show functions with most goroutines blocked
# traces  - Show full stack traces
```

### Detect goroutine leaks

```bash
# Take two profiles 5 minutes apart
curl http://localhost:6060/debug/pprof/goroutine > g1.prof
sleep 300
curl http://localhost:6060/debug/pprof/goroutine > g2.prof

# Compare
go tool pprof -base=g1.prof g2.prof
```

## Execution Trace

### Capture 5-second trace

```bash
curl http://localhost:6060/debug/pprof/trace?seconds=5 > trace.out
```

### Analyze trace

```bash
go tool trace trace.out
# Opens web browser with trace viewer
```

Trace viewer shows:
- Goroutine execution timeline
- Network blocking
- Syscall blocking
- GC activity
- Scheduler events

## Benchmark Tests

### Run benchmarks

```bash
# Run all benchmarks
go test -bench=. -benchmem ./...

# Run specific benchmark
go test -bench=BenchmarkMessageParsing -benchmem ./internal/models

# CPU profile during benchmark
go test -bench=. -cpuprofile=bench_cpu.prof ./...
go tool pprof bench_cpu.prof

# Memory profile during benchmark
go test -bench=. -memprofile=bench_mem.prof ./...
go tool pprof bench_mem.prof
```

### Benchmark output interpretation

```
BenchmarkMessageParsing-8    50000    25000 ns/op    4096 B/op    2 allocs/op
                         │       │       │            │           │
                         │       │       │            │           └─ Allocations per op
                         │       │       │            └─ Bytes allocated per op
                         │       │       └─ Nanoseconds per operation
                         │       └─ Number of iterations
                         └─ Benchmark name (8 = GOMAXPROCS)
```

## Performance Targets

### Hot Path Latency (p99)
- WebSocket message parsing: < 500μs
- Arbitrage detection: < 200μs
- Order placement: < 10ms

### Memory
- GC pause time: < 1ms (p99)
- Heap allocation rate: < 100MB/s
- Goroutine count: < 100

### Identifying Issues

#### High CPU Usage
```bash
# Find CPU hotspots
go tool pprof -top -cum cpu.prof | head -20

# Look for:
# - Excessive JSON parsing (not using easyjson?)
# - String concatenation in loops
# - Inefficient algorithms
```

#### High Memory Usage
```bash
# Find allocation hotspots
go tool pprof -top -alloc_space heap.prof | head -20

# Look for:
# - Large slice allocations
# - String concatenation
# - Missing sync.Pool usage
```

#### High GC Pressure
```bash
# Check allocation rate
go tool pprof -alloc_space heap.prof

# Reduce allocations:
# - Use sync.Pool for frequently allocated objects
# - Preallocate slices with correct capacity
# - Avoid string concatenation, use strings.Builder
# - Reuse buffers
```

#### Goroutine Leaks
```bash
# Monitor goroutine count over time
watch -n 5 'curl -s http://localhost:6060/debug/pprof/goroutine | grep goroutine'

# Look for growing numbers
# Common causes:
# - Channels never closed
# - Context not cancelled
# - Goroutines waiting on blocked operations
```

## Continuous Monitoring

### Prometheus Metrics

The bot exposes metrics at http://localhost:8080/metrics:

```bash
# Watch key metrics
watch -n 1 'curl -s http://localhost:8080/metrics | grep -E "(ws_message_processing|arbitrage_opportunities|gc_pause)"'
```

### Key metrics to monitor:
- `ws_message_processing_microseconds` - Message processing latency
- `order_latency_microseconds` - Order placement latency
- `gc_pause_microseconds` - GC pause times
- `heap_alloc_bytes` - Current heap allocation
- `goroutines_count` - Active goroutines

## Production Profiling

⚠️ **WARNING**: Never enable pprof in production without proper security!

If you must profile in production:

1. **Use SSH tunnel**:
   ```bash
   ssh -L 6060:localhost:6060 user@production-server
   # Access via http://localhost:6060
   ```

2. **Limit exposure time**: Only enable for short periods

3. **Use sampling profiles**: They have minimal overhead
   - CPU: ~5% overhead
   - Heap: Negligible overhead
   - Goroutine: Negligible overhead
   - Trace: 10-20% overhead (use sparingly!)

4. **Secure with authentication**: Add auth middleware to pprof endpoints

## Tools and Resources

- [pprof documentation](https://github.com/google/pprof/blob/main/doc/README.md)
- [Go execution tracer](https://pkg.go.dev/cmd/trace)
- [Profiling Go Programs](https://go.dev/blog/pprof)
- [Diagnostics guide](https://go.dev/doc/diagnostics)
