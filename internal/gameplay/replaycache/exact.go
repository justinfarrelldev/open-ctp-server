// Package replaycache memoizes pure kernel results. It never accepts a digest
// in place of the exact input bytes. A collision only evicts an older result.
package replaycache

import (
	"strings"
	"sync"
)

const MaxBytes = 64 << 10

// Tiered keeps large entries in a separate FIFO window. Its zero value
// permits four large entries of at most 1 MiB apiece.
type Tiered[T any] struct {
	small    Exact[T]
	mu       sync.RWMutex
	large    []entry[T]
	maxBytes int
	next     int
}

// NewTiered sizes the large window independently of the ordinary exact slots.
func NewTiered[T any](largeSlots, maxBytes int) *Tiered[T] {
	if largeSlots < 1 || maxBytes <= MaxBytes {
		panic("invalid large replay window")
	}
	return &Tiered[T]{large: make([]entry[T], largeSlots), maxBytes: maxBytes}
}

func (c *Tiered[T]) Eligible(raw []byte, digest string) bool {
	if c.maxBytes == 0 {
		return EligibleTiered(raw, digest)
	}
	return eligible(raw, digest, c.maxBytes)
}

func EligibleTiered(raw []byte, digest string) bool {
	return eligible(raw, digest, 1<<20)
}
func (c *Tiered[T]) Get(raw []byte, digest string) (T, bool) {
	if len(raw) <= MaxBytes {
		return c.small.Get(raw, digest)
	}
	if c.Eligible(raw, digest) {
		c.mu.RLock()
		defer c.mu.RUnlock()
		for i := range c.large {
			e := &c.large[i]
			if e.key == digest && e.raw == string(raw) {
				return e.value, true
			}
		}
	}
	var zero T
	return zero, false
}
func (c *Tiered[T]) Put(raw []byte, digest string, value T) {
	if len(raw) <= MaxBytes {
		c.small.Put(raw, digest, value)
		return
	}
	if !c.Eligible(raw, digest) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.large {
		e := &c.large[i]
		if e.key == digest && e.raw == string(raw) {
			return
		}
	}
	if c.large == nil {
		c.large = make([]entry[T], 4)
	}
	// Do not retain a large caller-owned backing string through a digest slice.
	c.large[c.next] = entry[T]{strings.Clone(digest), string(raw), value}
	c.next = (c.next + 1) % len(c.large)
}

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
	return eligible(raw, digest, MaxBytes)
}
func eligible(raw []byte, digest string, maxBytes int) bool {
	return len(raw) > 0 && len(raw) <= maxBytes && len(digest) == 64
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
