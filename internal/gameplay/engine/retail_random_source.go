package engine

import (
	"encoding/json"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
)

func validateRetailRandomState(state State) error {
	var pin struct {
		RandomPolicy string `json:"random_policy"`
	}
	if len(state.Rules.Definitions) > 0 {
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
