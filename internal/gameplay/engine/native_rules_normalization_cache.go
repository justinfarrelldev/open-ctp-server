package engine

import (
	"bytes"
	"strings"
	"sync"
)

const nativeRulesNormalizationEntries = 4
const nativeRulesNormalizationBytes = 8 << 20

// Bounded derived admission memo, not execution authority or another rules pin.
// Keys are OWNED exact input bytes AND hash. Values are privately owned; callers
// always get copies. Nil normalized value explicitly preserves legacy bytes.
type nativeRuleNormalizationEntry struct {
	raw, canonical []byte
	hash           string
}
type nativeRuleNormalizationCache struct {
	mu      sync.RWMutex
	entries []nativeRuleNormalizationEntry
	used    int
}

var nativeRulesNormalizationMemo nativeRuleNormalizationCache

func (c *nativeRuleNormalizationCache) get(raw []byte, hash string) ([]byte, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, entry := range c.entries {
		if entry.hash == hash && bytes.Equal(entry.raw, raw) {
			return bytes.Clone(entry.canonical), true
		}
	}
	return nil, false
}
func (c *nativeRuleNormalizationCache) put(raw []byte, hash string, canonical []byte) {
	if len(raw) > nativeRulesNormalizationBytes || len(canonical) > nativeRulesNormalizationBytes || len(hash) > nativeRulesNormalizationBytes {
		return
	}
	size := len(raw) + len(canonical) + len(hash)
	if size > nativeRulesNormalizationBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, entry := range c.entries {
		if entry.hash == hash && bytes.Equal(entry.raw, raw) {
			return
		}
	}
	for len(c.entries) > 0 && (len(c.entries) >= nativeRulesNormalizationEntries || c.used > nativeRulesNormalizationBytes-size) {
		oldest := c.entries[0]
		c.used -= len(oldest.raw) + len(oldest.canonical) + len(oldest.hash)
		copy(c.entries, c.entries[1:])
		c.entries[len(c.entries)-1] = nativeRuleNormalizationEntry{}
		c.entries = c.entries[:len(c.entries)-1]
	}
	c.entries = append(c.entries, nativeRuleNormalizationEntry{raw: bytes.Clone(raw), canonical: bytes.Clone(canonical), hash: strings.Clone(hash)})
	c.used += size
}
