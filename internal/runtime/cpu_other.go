//go:build !linux

package runtime

import (
	"errors"
	"runtime"
)

// PinToCore is not supported on non-Linux platforms
func PinToCore(coreID int) error {
	return errors.New("CPU pinning is only supported on Linux")
}

// UnpinFromCore is a no-op on non-Linux platforms
func UnpinFromCore() {
	// No-op
}

// GetCoreCount returns the number of available CPU cores
func GetCoreCount() int {
	return runtime.NumCPU()
}

// GetCurrentCore is not supported on non-Linux platforms
func GetCurrentCore() (int, error) {
	return -1, errors.New("CPU affinity detection is only supported on Linux")
}

// SetThreadPriority is not supported on non-Linux platforms
func SetThreadPriority(priority int) error {
	return errors.New("thread priority setting is only supported on Linux")
}
