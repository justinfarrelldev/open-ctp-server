package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestBarbarianBirthIsCanonicalAtEveryPolicyBoundary(t *testing.T) {
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			state, _ := barbarianFixture(t)
			state.Phase.Mode = mode
			state.Phase.Turn = 1
			runtime, err := runtimeRulesForState(state)
			if err != nil {
				t.Fatal(err)
			}
			profiles, err := rules.RetailRiskProfiles()
			if err != nil {
				t.Fatal(err)
			}
			profile := profiles[1]
			profile.BarbarianChanceBPS = 10000
			profile.FirstTurn = 0
			runtime.Risk = &profile
			for i := range runtime.Units {
				runtime.Units[i].Attack = 10
				runtime.Units[i].Prerequisites = nil
			}
			raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
			if err != nil {
				t.Fatal(err)
			}
			state.Rules = RulesPin{Version: runtime.CompatibilityVersion, ContentHash: hash, Definitions: raw}
			closeType := CommandPass
			if mode == "simultaneous" || mode == "hybrid" {
				closeType = CommandRoundComplete
			}
			for _, actor := range []string{"player-a", "player-b"} {
				state, _, _, err = Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "close-" + actor, ActorPlayerID: actor, Type: closeType}, state.Rules, fixtureSources())
				if err != nil {
					t.Fatal(err)
				}
			}
			if len(state.Players) != 3 || state.Phase.ActivePlayerOrder[0] != "barbarian" {
				t.Fatal("neutral actor missing from next-year policy")
			}
			encoded, err := CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := DecodeCanonicalStateJSON(encoded); err != nil {
				t.Fatalf("new neutral actor is not reloadable: %v", err)
			}
		})
	}
}
