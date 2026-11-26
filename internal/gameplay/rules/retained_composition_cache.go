package rules

import (
	"slices"
	"sync"
)

// NewOriginalAIProgram owns the closed, immutable source graph. Its private
// non-zero-size domain identifies that graph even if an external caller copies
// or replaces the whole exported program struct. It retains no mutable data.
type compositionDomain struct{ reserved byte }

// Order matters. Cache only the field graph, never a country's choice.
var compositions retainedCompositions

type retainedCompositions struct {
	mu      sync.RWMutex
	entries [16]retainedComposition
	next    int
}
type retainedComposition struct {
	domain   *compositionDomain
	base     string
	overlays []string
	fields   *OriginalAIEffectiveRecord
}

func (p *OriginalAIProgram) retainedFields(key OriginalAIRetainedStrategy) (*OriginalAIEffectiveRecord, error) {
	c := &compositions
	if p.compositionDomain == nil || len(key.Overlays) > 64 {
		return p.Strategy(key.Base, key.Overlays)
	}
	c.mu.RLock()
	for _, e := range c.entries {
		if e.domain == p.compositionDomain && e.base == key.Base && slices.Equal(e.overlays, key.Overlays) {
			fields := *e.fields
			c.mu.RUnlock()
			return &fields, nil
		}
	}
	c.mu.RUnlock()
	r, err := p.Strategy(key.Base, key.Overlays)
	if err != nil {
		return nil, err
	}
	// Getters copy all arrays and blocks. Only the unexported immutable graph
	// is shared; callers may freely replace the entire record returned to them.
	fields := *r
	c.mu.Lock()
	c.entries[c.next] = retainedComposition{p.compositionDomain, key.Base, slices.Clone(key.Overlays), &fields}
	c.next = (c.next + 1) % len(c.entries)
	c.mu.Unlock()
	return r, nil
}
