package engine

import (
	"encoding/json"
	"sync"
)

// This memo recognizes ONLY previously admitted exact canonical object bytes.
// Actor/turn/sequence, hashes, world/profile/history, CAS and locked factories are
// still checked by their ordinary callers. No decoded checkpoint or grant lives
// here. Each key is an owned immutable string; errors are never retained.
var admittedAIWorkData = newAIWorkAdmissionCache(4, 8<<20)

type aiWorkAdmissionCache struct {
	mu                   sync.RWMutex
	entries              map[string]struct{}
	order                []string
	bytes                int
	maxEntries, maxBytes int
}

func newAIWorkAdmissionCache(maxEntries, maxBytes int) *aiWorkAdmissionCache {
	return &aiWorkAdmissionCache{entries: make(map[string]struct{}), maxEntries: maxEntries, maxBytes: maxBytes}
}

func (c *aiWorkAdmissionCache) validate(data json.RawMessage) error {
	if len(data) == 0 || len(data) > MaxAIWorkBytes || c.maxEntries < 1 || len(data) > c.maxBytes {
		return validateUncachedAIWorkData(data)
	}
	c.mu.RLock()
	_, found := c.entries[string(data)]
	c.mu.RUnlock()
	if found {
		return nil
	}
	if err := validateUncachedAIWorkData(data); err != nil {
		return err
	}
	// Conversion copies caller bytes before insertion. A temporary lookup string
	// above cannot escape into the cache. Concurrent duplicate misses are harmless.
	key := string(data)
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, found := c.entries[key]; found {
		return nil
	}
	for len(c.entries) >= c.maxEntries || c.bytes+len(key) > c.maxBytes {
		oldest := c.order[0]
		delete(c.entries, oldest)
		c.order[0] = ""
		c.order = c.order[1:]
		c.bytes -= len(oldest)
	}
	c.entries[key] = struct{}{}
	c.order = append(c.order, key)
	c.bytes += len(key)
	return nil
}
