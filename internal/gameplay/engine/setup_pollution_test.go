package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"testing"
)

func TestPollutionOffSuppressesCityEmissionAndDisastersButNotNuclearDamage(t *testing.T) {
	runtime := &rules.RuntimeRules{PollutionDisabled: true, PollutionTriggers: []rules.RuntimePollutionTriggerDefinition{{ID: "POLLUTION_TRIGGER_LIST_SMALL_MAP", TriggerLevels: []int64{1}, DisasterTypes: []string{"POLLUTION_FLOOD_DISASTER"}}}, Constants: rules.RuntimeConstants{PollutionCausedByNuke: 100}}
	state := runtimeStartedState(t)
	state.Tiles[0].Pollution = 10
	state.Pollution = &PollutionState{History: []int64{100}}
	before := *state.Pollution
	before.History = append([]int64(nil), before.History...)
	advancePollution(&state, runtime)
	if !reflect.DeepEqual(*state.Pollution, before) {
		t.Fatalf("disabled pollution changed history: %+v", state.Pollution)
	}
	city := City{ID: "city", OwnerID: "player-a", TileID: state.Tiles[0].ID, Population: 100, Yields: Yield{Production: 500}}
	if got := cityPollution(state, city, rules.RuntimePollutionModel{}, runtime); got != 0 {
		t.Fatalf("disabled city pollution = %d", got)
	}
	// Pollution.cpp::AddNukePollution is deliberately NOT gated by GetPollution.
	addNukeGlobalPollution(&state, runtime)
	if state.Pollution.History[0] != 200 {
		t.Fatal("pollution switch incorrectly disabled nuclear pollution/damage")
	}
}
