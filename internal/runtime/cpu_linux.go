//go:build linux

package runtime

import (
	"fmt"
	"runtime"

	"golang.org/x/sys/unix"
)

// PinToCore pins the current goroutine to a specific CPU core
// This reduces context switching overhead and keeps CPU cache warm
// IMPORTANT: Only works on Linux
func PinToCore(coreID int) error {
	// Lock this goroutine to the current OS thread
	// Without this, Go's scheduler might move the goroutine to another thread
	runtime.LockOSThread()

	// Create a CPU set with only our target core
	var cpuSet unix.CPUSet
	cpuSet.Zero()
	cpuSet.Set(coreID)

	// Apply the affinity mask to the current thread (0 = current thread)
	if err := unix.SchedSetaffinity(0, &cpuSet); err != nil {
		runtime.UnlockOSThread()
		return fmt.Errorf("failed to set CPU affinity: %w", err)
	}

	return nil
}

// UnpinFromCore releases the goroutine from its pinned core
func UnpinFromCore() {
	runtime.UnlockOSThread()
}

// GetCoreCount returns the number of available CPU cores
func GetCoreCount() int {
	return runtime.NumCPU()
}

// GetCurrentCore returns the CPU core the current thread is running on
func GetCurrentCore() (int, error) {
	var cpuSet unix.CPUSet
	if err := unix.SchedGetaffinity(0, &cpuSet); err != nil {
		return -1, fmt.Errorf("failed to get CPU affinity: %w", err)
	}

	// Find which core is set
	for i := 0; i < runtime.NumCPU(); i++ {
		if cpuSet.IsSet(i) {
			return i, nil
		}
	}

	return -1, fmt.Errorf("no CPU affinity set")
}

// SetThreadPriority attempts to set the thread priority
// priority should be between -20 (highest) and 19 (lowest)
func SetThreadPriority(priority int) error {
	// Get current thread ID
	pid := unix.Gettid()

	// Set priority using setpriority
	if err := unix.Setpriority(unix.PRIO_PROCESS, pid, priority); err != nil {
		return fmt.Errorf("failed to set thread priority: %w", err)
	}

	return nil
}
