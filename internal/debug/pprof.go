package debug

import (
	"fmt"
	"net/http"
	_ "net/http/pprof" // Import pprof for side effects
	"os"
	"runtime"
	"runtime/pprof"
	"time"

	"go.uber.org/zap"
)

// StartPprofServer starts an HTTP server for pprof profiling
// This should only be used in development/debugging
func StartPprofServer(port int, logger *zap.Logger) {
	go func() {
		addr := fmt.Sprintf("localhost:%d", port)
		logger.Info("Starting pprof server (DEVELOPMENT ONLY)",
			zap.String("addr", addr),
			zap.String("url", fmt.Sprintf("http://%s/debug/pprof", addr)),
		)

		if err := http.ListenAndServe(addr, nil); err != nil {
			logger.Error("pprof server failed", zap.Error(err))
		}
	}()
}

// CPUProfile starts CPU profiling and returns a stop function
// Usage:
//   stop := debug.CPUProfile("cpu.prof", logger)
//   defer stop()
func CPUProfile(filename string, logger *zap.Logger) func() {
	f, err := os.Create(filename)
	if err != nil {
		logger.Error("Failed to create CPU profile", zap.Error(err))
		return func() {}
	}

	if err := pprof.StartCPUProfile(f); err != nil {
		logger.Error("Failed to start CPU profile", zap.Error(err))
		f.Close()
		return func() {}
	}

	logger.Info("CPU profiling started", zap.String("file", filename))

	return func() {
		pprof.StopCPUProfile()
		f.Close()
		logger.Info("CPU profiling stopped", zap.String("file", filename))
	}
}

// HeapProfile writes a heap profile to a file
func HeapProfile(filename string, logger *zap.Logger) error {
	f, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("failed to create heap profile: %w", err)
	}
	defer f.Close()

	runtime.GC() // Get up-to-date statistics

	if err := pprof.WriteHeapProfile(f); err != nil {
		return fmt.Errorf("failed to write heap profile: %w", err)
	}

	logger.Info("Heap profile written", zap.String("file", filename))
	return nil
}

// GoroutineProfile writes a goroutine profile to a file
func GoroutineProfile(filename string, logger *zap.Logger) error {
	f, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("failed to create goroutine profile: %w", err)
	}
	defer f.Close()

	if err := pprof.Lookup("goroutine").WriteTo(f, 0); err != nil {
		return fmt.Errorf("failed to write goroutine profile: %w", err)
	}

	logger.Info("Goroutine profile written", zap.String("file", filename))
	return nil
}

// PrintMemStats logs current memory statistics
func PrintMemStats(logger *zap.Logger) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	logger.Info("Memory statistics",
		zap.Uint64("alloc_mb", m.Alloc/1024/1024),
		zap.Uint64("total_alloc_mb", m.TotalAlloc/1024/1024),
		zap.Uint64("sys_mb", m.Sys/1024/1024),
		zap.Uint32("num_gc", m.NumGC),
		zap.Uint64("gc_pause_ns", m.PauseNs[(m.NumGC+255)%256]),
	)
}

// MonitorMemory periodically logs memory statistics
func MonitorMemory(interval time.Duration, logger *zap.Logger) {
	ticker := time.NewTicker(interval)
	go func() {
		for range ticker.C {
			PrintMemStats(logger)
		}
	}()
}

// Profiling commands for reference:
//
// CPU Profile (30 seconds):
//   curl http://localhost:6060/debug/pprof/profile?seconds=30 > cpu.prof
//   go tool pprof cpu.prof
//
// Heap Profile:
//   curl http://localhost:6060/debug/pprof/heap > heap.prof
//   go tool pprof heap.prof
//
// Goroutine Profile:
//   curl http://localhost:6060/debug/pprof/goroutine > goroutine.prof
//   go tool pprof goroutine.prof
//
// Live view (requires graphviz):
//   go tool pprof -http=:8081 http://localhost:6060/debug/pprof/heap
//
// Trace (5 seconds):
//   curl http://localhost:6060/debug/pprof/trace?seconds=5 > trace.out
//   go tool trace trace.out
