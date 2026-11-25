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

// Both sets have passed the state's uniqueness/bound checks (at most four
// entries). Canonical normalization may sort the result.
func sameLegacyRandomDomains(before, after []RNGDomainState) bool {
	if len(before) != len(after) {
		return false
	}
	for _, entry := range before {
		found := false
		for _, next := range after {
			if entry == next {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// Read and advance the actual body owner. Never capture a parent root in
// Sources: nested trial bodies can replace it before the next draw.
func specialActionRoll(state *State, sources Sources) uint64 {
	if state.RetailRNG != nil {
		return state.RetailRNG.Raw()
	}
	next, roll := sources.RNG.Next(RNGDomainSpecialAction, rngValue(*state, RNGDomainSpecialAction))
	setRNG(state, RNGDomainSpecialAction, next)
	return roll
}
