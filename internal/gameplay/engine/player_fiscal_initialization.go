package engine

import (
	"fmt"
	"slices"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// InitializePlayerFiscalState is a one-time new-game construction operation,
// never a read-time repair. Starting discoveries must be assigned first, because
// Player.cpp chooses the first eligible government in DB order (not rank/ID order).
// It preserves treasury, discoveries, RNG and all unrelated state.
func InitializePlayerFiscalState(state State) (State, error) {
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		return State{}, err
	}
	if runtime.PlayerFiscalInitialization == nil {
		return state, nil
	}
	if runtime.NativeController != nil {
		return State{}, fmt.Errorf("native player fiscal state belongs to its source constructor")
	}
	if state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Cities) != 0 || len(state.Players) != len(state.Nations) {
		return State{}, fmt.Errorf("player fiscal initialization requires fresh new-game state")
	}
	if runtime.StartingAdvances != nil && !state.StartingAdvancesInitialized {
		return State{}, fmt.Errorf("player fiscal initialization requires completed starting discoveries")
	}
	candidate := state
	candidate.Nations = append([]Nation(nil), state.Nations...)
	seen := map[string]bool{}
	for _, player := range state.Players {
		nation := nationForID(&candidate, player.NationID)
		if nation == nil || seen[player.NationID] || player.Lifecycle != PlayerActive || (player.Controller != ControllerHuman && player.Controller != ControllerAI) {
			return State{}, fmt.Errorf("invalid initial fiscal player/nation binding")
		}
		seen[player.NationID] = true
		if nation.GovernmentID != "" || nation.SciencePercent != nil || nation.PublicWorksPercent != nil || nation.Workday != nil || nation.Wages != nil || nation.Rations != nil || nation.Readiness != "" {
			return State{}, fmt.Errorf("initial fiscal state cannot overwrite existing player choices")
		}
		for _, effect := range nation.Effects {
			if effect.Kind == EffectMaxSciencePercent || strings.HasPrefix(effect.ID, "government:") {
				return State{}, fmt.Errorf("initial fiscal state cannot replace existing government or science cap effects")
			}
		}
		nation.Effects = cloneEffects(nation.Effects)
		initializeSelectedPlayerFiscalState(nation, &runtime)
	}
	if err := ValidateState(candidate); err != nil {
		return State{}, err
	}
	return candidate, nil
}

// The compiled policy certifies the government references and exact caps.
func initializeSelectedPlayerFiscalState(nation *Nation, runtime *rules.RuntimeRules) {
	policy := runtime.PlayerFiscalInitialization
	initial, _ := runtime.Government(policy.GovernmentOrder[1])
	selected, _ := runtime.Government(policy.GovernmentOrder[0])
	for _, id := range policy.GovernmentOrder[1:] {
		government, _ := runtime.Government(id)
		if government.EnableAdvanceID == "" || slices.Contains(nation.Advances, government.EnableAdvanceID) {
			selected = government
			break
		}
	}
	// Source sliders predate the eligibility scan. Fiscal and readiness effects
	// use the actual selected government instead of the source's pre-fallback one.
	nation.Workday = newNativeConstructorInt(initial.WorkdayExpectation)
	nation.Wages = newNativeConstructorInt(initial.WagesExpectation)
	nation.Rations = newNativeConstructorInt(initial.RationsExpectation)
	nation.SciencePercent = newNativeConstructorInt(*selected.MaxSciencePercent)
	nation.PublicWorksPercent = newNativeConstructorInt(policy.PublicWorksPercent)
	nation.GovernmentID = selected.ID
	nation.Readiness = "war"
	// Birth installs ongoing effects, not a government-change grant.
	replaceGovernmentEffects(nation, selected)
}
