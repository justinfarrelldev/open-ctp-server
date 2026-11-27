package engine

import (
	"bytes"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// One ValidateState invocation, one pin, no callbacks or mutation. The root
// can seed these read-only rules; standalone optional reads use the exact-pin
// engine cache. A strict read must compile even a legacy/absent definition
// rather than treating an unavailable graph as success.
type stateValidationRules struct {
	pin     RulesPin
	loaded  bool
	runtime rules.RuntimeRules
	err     error
}

func validationRuntime(state State, prepared *stateValidationRules, required bool) (*rules.RuntimeRules, error) {
	if prepared == nil && !required {
		return readOnlyRuntimeForState(state)
	}
	if prepared != nil && (state.Rules.Version != prepared.pin.Version || state.Rules.ContentHash != prepared.pin.ContentHash || !bytes.Equal(state.Rules.Definitions, prepared.pin.Definitions)) {
		return validationRuntime(state, nil, required)
	}
	// Successful compilation of this exact pin already checked its document
	// version. A failed strict load does not establish a version: optional
	// readers of malformed/unversioned inputs retain their ordinary behavior.
	if !required {
		if prepared.loaded && prepared.err == nil {
			return &prepared.runtime, nil
		}
		if !hasRuntimeDefinitions(state.Rules.Definitions) {
			return nil, nil
		}
	}
	if prepared == nil {
		runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
		if err != nil {
			return nil, err
		}
		return &runtime, nil
	}
	if !prepared.loaded {
		prepared.runtime, prepared.err = rules.CompileRuntime(prepared.pin.Definitions, prepared.pin.ContentHash)
		prepared.loaded = true
	}
	if prepared.err != nil {
		return nil, prepared.err
	}
	return &prepared.runtime, nil
}

// Reuse only this pure validation invocation's successfully compiled static
// graph. Never load rules earlier here: legacy/malformed standalone decoding
// and the root's original first-error ordering remain unchanged. This retains
// no actor/world/source/work-CAS/factory decision across validation boundaries.
func validateRetailRandomStatePrepared(state State, prepared *stateValidationRules) error {
	if prepared == nil || !prepared.loaded || prepared.err != nil ||
		state.Rules.Version != prepared.pin.Version || state.Rules.ContentHash != prepared.pin.ContentHash ||
		!bytes.Equal(state.Rules.Definitions, prepared.pin.Definitions) || prepared.runtime.ContentHash != state.Rules.ContentHash {
		return validateRetailRandomState(state)
	}
	return validateRetailRandomState(state, &prepared.runtime)
}

func validateNativeTradePoolStatePrepared(state State, prepared *stateValidationRules) error {
	runtime, err := validationRuntime(state, prepared, false)
	if err != nil {
		return err
	}
	return validateNativeTradePool(state, runtime)
}
func validateNativeUnitMovementStatePrepared(state State, prepared *stateValidationRules) error {
	runtime, err := validationRuntime(state, prepared, false)
	if err != nil {
		return err
	}
	return validateNativeUnitMovementWithRuntime(state, runtime)
}
func validateNativeUnitHealthStatePrepared(state State, prepared *stateValidationRules) error {
	runtime, err := validationRuntime(state, prepared, false)
	if err != nil {
		return err
	}
	return validateNativeUnitHealthWithRuntime(state, runtime)
}
