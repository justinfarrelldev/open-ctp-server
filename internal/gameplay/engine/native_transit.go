package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Source k_UDF_IN_WORMHOLE is distinct from orbital k_UDF_IN_SPACE. Missing old
// state is UNKNOWN, never a fabricated false. No public setter mints a transit.
type NativeUnitTransit struct {
	Version    string `json:"version"`
	InWormhole bool   `json:"in_wormhole"`
}

var ErrNativeTransitUnknown = errors.New("native unit transit flag unavailable")
var ErrNativeWormholeUnavailable = errors.New("actual legacy wormhole mechanics unavailable")

func (f *NativeUnitTransit) UnmarshalJSON(raw []byte) error {
	var v NativeUnitTransit
	if err := decodePhysicalOrderObject(raw, map[string]any{"version": &v.Version, "in_wormhole": &v.InWormhole}); err != nil {
		return err
	}
	if v.Version != rules.NativeTransitVersion {
		return ErrNativeTransitUnknown
	}
	*f = v
	return nil
}
func CloneNativeUnitTransit(f *NativeUnitTransit) *NativeUnitTransit {
	if f == nil {
		return nil
	}
	out := *f
	return &out
}
func initializeNativeUnitTransitAtAppend(state *State, u *Unit) error {
	rt, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if rt == nil || rt.NativeTransitVersion == "" {
		if u.NativeTransit != nil {
			return ErrNativeTransitUnknown
		}
		return nil
	}
	if u.NativeTransit != nil {
		return fmt.Errorf("actual new unit already has native transit state")
	}
	u.NativeTransit = &NativeUnitTransit{Version: rules.NativeTransitVersion, InWormhole: false}
	return nil
}
func validateNativeTransitState(state State, admitted ...*rules.RuntimeRules) error {
	var rt *rules.RuntimeRules
	for _, u := range state.Units {
		if u.NativeTransit != nil {
			if rt == nil {
				var err error
				rt, err = nativeValidationRuntime(state, admitted)
				if err != nil {
					return err
				}
			}
			if rt == nil || rt.NativeTransitVersion != rules.NativeTransitVersion || u.NativeTransit.Version != rules.NativeTransitVersion {
				return ErrNativeTransitUnknown
			}
		}
	}
	return nil
}
func SourceUnitInWormhole(state State, id string) (bool, error) {
	u, ok := unitByID(state, id)
	if !ok || u.NativeTransit == nil {
		return false, ErrNativeTransitUnknown
	}
	rt, err := runtimeRulesForState(state)
	if err != nil {
		return false, err
	}
	if rt == nil || rt.NativeTransitVersion != rules.NativeTransitVersion || u.NativeTransit.Version != rules.NativeTransitVersion {
		return false, ErrNativeTransitUnknown
	}
	return u.NativeTransit.InWormhole, nil
}
func preflightNativeTransitBody(state *State, command Command, rt *rules.RuntimeRules) error {
	if rt == nil || rt.NativeTransitVersion == "" {
		return nil
	}
	_, subjects, err := NormalizePhysicalCommandExecution(command.Type, command.Payload, physicalExecutionVersion(command.Type, rt))
	if err != nil {
		return nil
	}
	refs := physicalOwnReferenceClosure(state, command.ActorPlayerID, subjects)
	for _, unit := range state.Units {
		if !refs[unit.ID] {
			continue
		}
		if unit.NativeTransit == nil || unit.NativeTransit.Version != rules.NativeTransitVersion {
			return ErrNativeTransitUnknown
		}
		if unit.NativeTransit.InWormhole {
			return ErrNativeWormholeUnavailable
		}
	}
	return nil
}
func validateNativeTransitStateJSON(raw []byte) error {
	root := json.NewDecoder(bytes.NewReader(raw))
	if token, err := root.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("native transit requires state object")
	}
	var units []json.RawMessage
	unitKeys, aliased := 0, false
	for root.More() {
		key, err := root.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := root.Decode(&value); err != nil {
			return err
		}
		if !strings.EqualFold(key.(string), "units") {
			continue
		}
		unitKeys++
		aliased = aliased || key != "units"
		var list []json.RawMessage
		if err := json.Unmarshal(value, &list); err != nil {
			return err
		}
		units = append(units, list...)
	}
	for _, unit := range units {
		d := json.NewDecoder(bytes.NewReader(unit))
		token, err := d.Token()
		if err != nil {
			return err
		}
		// This guard inspects optional object fields only. Arrays can yield a
		// numeric/bool token where a key was assumed, causing a type-assertion
		// panic. The unchanged typed Unit decoder/invariants reject nonobjects.
		if token != json.Delim('{') {
			continue
		}
		seen := false
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			var value json.RawMessage
			if err := d.Decode(&value); err != nil {
				return err
			}
			if !strings.EqualFold(key.(string), "native_transit") {
				continue
			}
			if seen || key != "native_transit" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("duplicate/null/aliased native transit state")
			}
			if unitKeys != 1 || aliased {
				return fmt.Errorf("ambiguous native transit unit envelope")
			}
			seen = true
		}
	}
	return nil
}
