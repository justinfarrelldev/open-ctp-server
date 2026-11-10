package engine

import (
	"encoding/json"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func validateRetailRandomState(state State, admitted ...*rules.RuntimeRules) error {
	var pin struct {
		RandomPolicy string `json:"random_policy"`
	}
	// Only the private root validator supplies this graph: it has compiled the
	// SAME actual pin and owns the result. No extra full JSON scan is needed.
	// Standalone/legacy calls still perform the original decoding and guards.
	if len(admitted) > 0 && admitted[0] != nil {
		pin.RandomPolicy = admitted[0].RandomPolicy
	} else if len(state.Rules.Definitions) > 0 {
		if err := json.Unmarshal(state.Rules.Definitions, &pin); err != nil {
			return err
		}
	}
	if state.RetailRNG == nil {
		if pin.RandomPolicy == ctp2rng.Version || state.Barbarians != nil {
			return errors.New("original shared RNG state is missing")
		}
		return nil
	}
	return state.RetailRNG.Validate()
}

// All native gameplay random calls share the original serialized generator.
// Domain counters and injected RNG providers remain untouched for legacy pins.
// Hold State, not its RNG pointer: transactional helpers may replace the state.
type retailRandomSource struct {
	state    *State
	fallback RNGSource
}

func (r retailRandomSource) Next(domain string, current uint64) (uint64, uint64) {
	if r.state.RetailRNG != nil {
		return current, r.state.RetailRNG.Raw()
	}
	return r.fallback.Next(domain, current)
}

func sourcesForState(state *State, sources Sources) Sources {
	if state.RetailRNG != nil {
		sources.RNG = retailRandomSource{state: state, fallback: sources.RNG}
	}
	return sources
}
