// Package replaycache memoizes pure kernel results. It never accepts a digest
// in place of the exact input bytes. A collision only evicts an older result.
package replaycache

import "sync"

const MaxBytes = 64 << 10

type entry[T any] struct {
	key, raw string
	value    T
}

// Exact stores immutable, caller-owned values. Clone mutable children before
// insertion and never return shared writable children to a kernel caller.
type Exact[T any] struct {
	mu    sync.RWMutex
	slots [64]entry[T]
}

func slot(d string) int { return (int(d[0])*31 + int(d[1])) % 64 }
func Eligible(raw []byte, digest string) bool {
	return len(raw) > 0 && len(raw) <= MaxBytes && len(digest) == 64
}
func (c *Exact[T]) Get(raw []byte, digest string) (T, bool) {
	if Eligible(raw, digest) {
		c.mu.RLock()
		e := c.slots[slot(digest)]
		c.mu.RUnlock()
		if e.key == digest && e.raw == string(raw) {
			return e.value, true
		}
	}
	var zero T
	return zero, false
}
func (c *Exact[T]) Put(raw []byte, digest string, value T) {
	if !Eligible(raw, digest) {
		return
	}
	e := entry[T]{digest, string(raw), value}
	c.mu.Lock()
	c.slots[slot(digest)] = e
	c.mu.Unlock()
}
