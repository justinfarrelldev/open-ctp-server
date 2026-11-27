package engine

import (
	"sync"
	"sync/atomic"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The engine privately owns a compiled graph for synchronous, read-only
// validators and canonical-side inspectors. Do not return it to a policy/factory, publish it in State, or
// use it as execution admission. Consumers requiring writable results still
// use runtimeRulesForState. Retain only the last bounded verified input;
// eviction and simultaneous misses affect cost, never which rules are used.
type validationRulesEntry struct {
	hash, definitions string
	graph             *rules.RuntimeRules
	guardOnce         sync.Once
	guard             *guardRuntimeEncoding
}

var recentValidationRules atomic.Pointer[validationRulesEntry]

func readOnlyRuntimeForState(s State) (*rules.RuntimeRules, error) {
	d := s.Rules.Definitions
	const maxBytes = 8 << 20
	if len(d) > maxBytes {
		return runtimeRulesForState(s)
	}
	if e := recentValidationRules.Load(); e != nil && e.hash == s.Rules.ContentHash && e.definitions == string(d) {
		return e.graph, nil
	}
	graph, err := runtimeRulesForState(s)
	if err != nil || graph == nil {
		return graph, err
	}
	recentValidationRules.Store(&validationRulesEntry{hash: s.Rules.ContentHash, definitions: string(d), graph: graph})
	return graph, nil
}
