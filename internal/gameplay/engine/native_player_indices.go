package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func validateNativePlayerIndices(state State, admitted ...*rules.RuntimeRules) error {
	present := false
	for _, player := range state.Players {
		present = present || player.NativeIndex != nil
	}
	if !present {
		return nil
	}
	runtime, err := nativeValidationRuntime(state, admitted)
	if err != nil {
		return err
	}
	if runtime == nil {
		return fmt.Errorf("native player indices lack immutable runtime")
	}
	if runtime.PlayerIndexVersion != rules.OriginalPlayerIndexVersion {
		return fmt.Errorf("native player indices lack immutable profile")
	}
	seen := [rules.OriginalMaxPlayers]bool{}
	for _, player := range state.Players {
		if player.NativeIndex == nil {
			continue
		} // Older/partial identities are UNKNOWN.
		index := *player.NativeIndex
		if index < 0 || index >= rules.OriginalMaxPlayers || seen[index] || (index == 0) != isBarbarianPlayer(state, player.ID) {
			return fmt.Errorf("invalid/duplicate native political player index")
		}
		seen[index] = true
	}
	return nil
}

// InitializeNativePlayerIndices uses the actual NEW source-construction roster,
// never a canonical-ID/color/controller/civilization sort or old snapshot guess.
// Allocation reserves0 for an existing neutral identity and uses first free
// positive slots in caller creation order. Later death/takeover never renumbers.
func InitializeNativePlayerIndices(state State, creationOrder []string) (State, error) {
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		return State{}, err
	}
	if runtime.PlayerIndexVersion == "" {
		return state, nil
	}
	if err := ValidateState(state); err != nil {
		return State{}, err
	}
	expected := make(map[string]int, len(state.Players))
	normal := map[string]bool{}
	for _, player := range state.Players {
		if isBarbarianPlayer(state, player.ID) {
			expected[player.ID] = 0
		} else {
			normal[player.ID] = true
		}
	}
	if len(creationOrder) != len(normal) || len(creationOrder) >= rules.OriginalMaxPlayers {
		return State{}, fmt.Errorf("native constructor roster count exceeds/misses source slots")
	}
	for i, id := range creationOrder {
		if !normal[id] {
			return State{}, fmt.Errorf("native constructor roster repeats/omits actor")
		}
		delete(normal, id)
		expected[id] = i + 1
	}
	any := false
	complete := true
	for _, player := range state.Players {
		any = any || player.NativeIndex != nil
		complete = complete && player.NativeIndex != nil
		if player.NativeIndex != nil && *player.NativeIndex != expected[player.ID] {
			return State{}, fmt.Errorf("native player index assignment cannot rebind")
		}
	}
	if any {
		if !complete {
			return State{}, fmt.Errorf("partial native identities cannot be initialized from a snapshot")
		}
		return state, nil
	}
	if state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 {
		return State{}, fmt.Errorf("native player indices require fresh constructor state")
	}
	for _, player := range state.Players {
		if player.Lifecycle != PlayerActive {
			return State{}, fmt.Errorf("native constructor actor is not active")
		}
	}
	next, err := canonicalClone(state)
	if err != nil {
		return State{}, err
	}
	for i := range next.Players {
		index := expected[next.Players[i].ID]
		next.Players[i].NativeIndex = &index
	}
	if err := ValidateState(next); err != nil {
		return State{}, err
	}
	return next, nil
}
