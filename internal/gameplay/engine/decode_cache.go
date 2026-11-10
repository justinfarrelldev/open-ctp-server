package engine

import "sync"

// Exact validated bytes select a private typed representation, not a game or
// revision authority. The decoder's parsed graph and its normalized owned copy
// are already distinct: retain the former, return the latter. Every warm read
// still validates, copies and normalizes that retained graph before use.
var decodedStates = newDecodedStateCache(8, 8<<20)

type decodedStateCache struct {
	mu         sync.RWMutex
	misses     sync.Mutex        // a cold world must not stall cached worlds
	entries    map[string]*State // immutable private parsed graphs, never returned
	order      []string
	bytes      int
	maxEntries int
	maxBytes   int
}

func newDecodedStateCache(maxEntries, maxBytes int) *decodedStateCache {
	return &decodedStateCache{entries: make(map[string]*State), maxEntries: maxEntries, maxBytes: maxBytes}
}

func (c *decodedStateCache) decode(raw []byte) (State, error) {
	if len(raw) > c.maxBytes || c.maxEntries < 1 {
		return decodeCanonicalStateJSON(raw)
	}
	c.mu.RLock()
	retained := c.entries[string(raw)]
	c.mu.RUnlock()
	if retained != nil {
		return cloneOwnedState(*retained)
	}
	c.misses.Lock()
	defer c.misses.Unlock()
	c.mu.RLock()
	retained = c.entries[string(raw)]
	c.mu.RUnlock()
	if retained != nil {
		return cloneOwnedState(*retained)
	}
	parsed, err := parseCanonicalStateJSON(raw)
	if err != nil {
		return State{}, err
	}
	owned, err := cloneOwnedState(parsed)
	if err != nil {
		return State{}, err
	}
	// Full raw/typed admission and normalization succeeded. The parsed graph has
	// never escaped; the copier owns ALL mutable children in the returned world.
	c.mu.Lock()
	for len(c.entries) >= c.maxEntries || c.bytes+len(raw) > c.maxBytes {
		oldest := c.order[0]
		delete(c.entries, oldest)
		c.order[0] = ""
		c.order = c.order[1:]
		c.bytes -= len(oldest)
	}
	key := string(raw) // immutable owned input, only after successful admission
	c.entries[key] = &parsed
	c.order = append(c.order, key)
	c.bytes += len(raw)
	c.mu.Unlock()
	return owned, nil
}
