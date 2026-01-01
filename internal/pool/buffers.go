package pool

import (
	"sync"
)

// BufferPool provides reusable byte buffers to reduce allocations
// This is critical for high-throughput message processing
var BufferPool = sync.Pool{
	// New is called when the pool is empty
	New: func() interface{} {
		// Allocate a 4KB buffer (adjust based on typical message sizes)
		buf := make([]byte, 0, 4096)
		return &buf
	},
}

// GetBuffer retrieves a buffer from the pool
func GetBuffer() *[]byte {
	return BufferPool.Get().(*[]byte)
}

// PutBuffer returns a buffer to the pool
// IMPORTANT: Reset the buffer before returning to avoid data leaks
func PutBuffer(buf *[]byte) {
	// Reset length but keep capacity
	*buf = (*buf)[:0]
	BufferPool.Put(buf)
}

// GetBufferWithCapacity retrieves a buffer with at least the specified capacity
func GetBufferWithCapacity(minCap int) *[]byte {
	buf := GetBuffer()
	if cap(*buf) < minCap {
		// Buffer too small, allocate a new one
		newBuf := make([]byte, 0, minCap)
		return &newBuf
	}
	return buf
}
