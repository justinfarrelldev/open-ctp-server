package engine

import (
	"slices"
	"sync"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// All lanes of one synchronous sweep have the same checked program, order pin
// and runtime. Share only catalog-derived operands, never actor or goal data.
type exploreSweepProducers struct {
	mu      sync.Mutex
	entries [rules.OriginalMaxPlayers]*exploreProducerInputs
}
type exploreProducerInputs struct {
	id       string
	strategy rules.OriginalAIRetainedStrategy
	weights  retail.PriorityWeights
	needed   retail.Strength
}

func (p *nativeExploreStaticPreparation) sharesExploreProducers(rulesHash string, r *rules.RuntimeRules) bool {
	return p != nil && p.producers != nil && p.scanProgram != nil && p.runtime == r && p.rulesHash == rulesHash
}
func equalRetainedSortStrategy(a, b rules.OriginalAIRetainedStrategy) bool {
	return a.Version == b.Version && a.CatalogHash == b.CatalogHash && a.Base == b.Base && (a.Overlays == nil) == (b.Overlays == nil) && slices.Equal(a.Overlays, b.Overlays)
}
func (k *exploreProducerInputs) matches(id string, s rules.OriginalAIRetainedStrategy) bool {
	return k != nil && k.id == id && equalRetainedSortStrategy(k.strategy, s)
}
func (p *nativeExploreStaticPreparation) lookupProducer(id string, s rules.OriginalAIRetainedStrategy) *exploreProducerInputs {
	if p.producer.matches(id, s) {
		return p.producer
	}
	t := p.producers
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, k := range t.entries {
		if k == nil {
			break
		}
		if k.matches(id, s) {
			p.producer = k
			return k
		}
	}
	return nil
}

// strategyKey was detached when this lane composed the effective strategy;
// later compositions replace the slice rather than writing to that storage.
func (p *nativeExploreStaticPreparation) rememberProducer(id string, terms exploreStaticTerms) {
	k := &exploreProducerInputs{id, p.strategyKey, terms.weights, terms.needed}
	t := p.producers
	t.mu.Lock()
	defer t.mu.Unlock()
	for i, existing := range t.entries {
		if existing == nil {
			t.entries[i] = k
			break
		}
		if existing.matches(id, k.strategy) {
			k = existing
			break
		}
	}
	p.producer = k
}
