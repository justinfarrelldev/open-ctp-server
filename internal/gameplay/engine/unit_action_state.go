package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// UnitActionState is actual own per-turn action history. Nil flags are unknown,
// not an assertion that no action occurred before observation was activated.
// It supplies native TestOrder policy facts, not additional command permission.
type UnitActionState struct {
	Version     string `json:"version"`
	UsedSpecial *bool  `json:"used_special,omitempty"`
	Fought      *bool  `json:"fought,omitempty"`
}

func nativeActionTracking(runtime *rules.RuntimeRules) bool {
	return runtime != nil && runtime.UnitActionStateVersion == rules.OriginalUnitActionStateVersion
}

// NewUnitActionState is for actual birth/turn reset only, never save migration.
func NewUnitActionState(runtime *rules.RuntimeRules) *UnitActionState {
	if !nativeActionTracking(runtime) {
		return nil
	}
	used, fought := false, false
	return &UnitActionState{Version: rules.OriginalUnitActionStateVersion, UsedSpecial: &used, Fought: &fought}
}
func resetUnitActionStates(state *State, runtime *rules.RuntimeRules) {
	resetUnitActionStatesForActor(state, runtime, "")
}

func resetUnitActionStatesForActor(state *State, runtime *rules.RuntimeRules, actor string) {
	if !nativeActionTracking(runtime) {
		return
	}
	for index := range state.Units {
		if actor != "" && state.Units[index].OwnerID != actor {
			continue
		}
		state.Units[index].ActionState = NewUnitActionState(runtime)
	}
}
func validateUnitActionState(state *UnitActionState) error {
	if state != nil && state.Version != rules.OriginalUnitActionStateVersion {
		return fmt.Errorf("unsupported unit action history version")
	}
	return nil
}
func trackedUnitActions(unit *Unit, runtime *rules.RuntimeRules) *UnitActionState {
	if unit == nil || !nativeActionTracking(runtime) {
		return nil
	}
	if unit.ActionState == nil {
		unit.ActionState = &UnitActionState{Version: rules.OriginalUnitActionStateVersion}
	}
	return unit.ActionState
}
func markUnitSpecialAction(unit *Unit, runtime *rules.RuntimeRules) {
	if state := trackedUnitActions(unit, runtime); state != nil {
		used := true
		state.UsedSpecial = &used
	}
}
func markUnitFought(unit *Unit, runtime *rules.RuntimeRules) {
	if state := trackedUnitActions(unit, runtime); state != nil {
		fought := true
		state.Fought = &fought
	}
}
func cloneUnitActionState(state *UnitActionState) *UnitActionState {
	if state == nil {
		return nil
	}
	copy := *state
	if state.UsedSpecial != nil {
		flag := *state.UsedSpecial
		copy.UsedSpecial = &flag
	}
	if state.Fought != nil {
		flag := *state.Fought
		copy.Fought = &flag
	}
	return &copy
}
