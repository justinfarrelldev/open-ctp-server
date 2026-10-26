package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestPollutionOffSuppressesResidualCityUnhappiness(t *testing.T) {
	state := runtimeStartedState(t)
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	runtime.PollutionDisabled = true
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = RulesPin{Version: runtime.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	state.Tiles[0].Pollution = 100
	state.Nations[0].Effects = []Effect{{ID: "pollution", Kind: EffectPollutionUnhappyCoef, Value: 100}}
	if got := pollutionUnhappinessPenalty(state, City{OwnerID: "player-a", TileID: "tile-a"}); got != 0 {
		t.Fatalf("pollution off still caused %d unhappiness", got)
	}
}

func TestProductionTurnPoliciesApplyPollutionOnce(t *testing.T) {
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			state := runtimeStartedState(t)
			state.Phase.Mode = mode
			runtime, err := runtimeRulesForState(state)
			if err != nil {
				t.Fatal(err)
			}
			runtime.PollutionTriggers = []rules.RuntimePollutionTriggerDefinition{{ID: "POLLUTION_TRIGGER_LIST_SMALL_MAP", TriggerLevels: []int64{4000000}, DisasterTypes: []string{"POLLUTION_FLOOD_DISASTER"}}}
			raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
			if err != nil {
				t.Fatal(err)
			}
			state.Rules = RulesPin{Version: runtime.CompatibilityVersion, ContentHash: hash, Definitions: raw}
			state.Pollution = &PollutionState{History: []int64{100}}
			state.Tiles[0].Pollution = 2
			commandType := CommandPass
			if mode == "simultaneous" || mode == "hybrid" {
				commandType = CommandRoundComplete
			}
			for _, actor := range []string{"player-a", "player-b"} {
				state, _, _, err = Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "close-" + actor, ActorPlayerID: actor, Type: commandType}, state.Rules, fixtureSources())
				if err != nil {
					t.Fatal(err)
				}
				if actor == "player-a" && state.Pollution.History[0] != 100 {
					t.Fatal("pollution advanced before the round ended")
				}
			}
			if state.Phase.Turn != 2 {
				t.Fatalf("policy did not advance exactly one year: %d", state.Phase.Turn)
			}
			if state.Pollution.History[0] != 102 {
				t.Fatalf("production %s policy omitted yearly pollution: %+v", mode, state.Pollution)
			}
		})
	}
}
