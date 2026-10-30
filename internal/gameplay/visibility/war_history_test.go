package visibility

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func visibleWarDate(value int) *int { return &value }
func visibleWarHistoryState(t *testing.T) engine.State {
	t.Helper()
	state := fixtureState()
	runtime := rules.RuntimeRules{WarHistoryVersion: rules.OriginalWarHistoryVersion, CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 1, Health: 1}, Units: []rules.RuntimeUnitDefinition{{ID: "unit", Domain: engine.DomainLand, Movement: 1, Health: 1}}, Production: []rules.RuntimeProduction{{ID: "unit", Kind: engine.ProductionUnit, Cost: 1}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = engine.RulesPin{Version: rules.CTP2CompatibilityVersion, Definitions: raw, ContentHash: hash}
	state.Players = append(state.Players, engine.Player{ID: "c", NationID: "c", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI})
	state.Nations = []engine.Nation{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	state.Policy.Wars = []engine.TurnPolicyWar{{A: "a", B: "b"}, {A: "b", B: "c"}}
	state.Diplomacy = []engine.DiplomaticRelation{{ID: "a:b", PlayerAID: "a", PlayerBID: "b", Contact: true, WarHistory: &engine.DiplomaticWarHistory{Version: rules.OriginalWarHistoryVersion, StartedTurn: visibleWarDate(3)}}, {ID: "b:c", PlayerAID: "b", PlayerBID: "c", Contact: true, WarHistory: &engine.DiplomaticWarHistory{Version: rules.OriginalWarHistoryVersion, StartedTurn: visibleWarDate(1)}}}
	return state
}
func TestOwnWarClockProjectionHasNoForeignPairCensusAndOwnsDates(t *testing.T) {
	state := visibleWarHistoryState(t)
	projection, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if projection.Diplomacy == nil || projection.Diplomacy.OwnWars == nil || !projection.Diplomacy.OwnWars.Complete || projection.Diplomacy.OwnWars.Version != rules.OriginalWarHistoryVersion || len(projection.Diplomacy.OwnWars.Wars) != 1 || projection.Diplomacy.OwnWars.Wars[0].TargetPlayerID != "b" || *projection.Diplomacy.OwnWars.Wars[0].StartedTurn != 3 || projection.Rules.WarHistoryVersion != rules.OriginalWarHistoryVersion {
		t.Fatal("owner current war timing missing or foreign pairs exposed")
	}
	original, _ := json.Marshal(projection.Diplomacy.OwnWars)
	*projection.Diplomacy.OwnWars.Wars[0].StartedTurn = 99
	if *state.Diplomacy[0].WarHistory.StartedTurn != 3 {
		t.Fatal("owner war projection aliased canonical date")
	}
	state.Diplomacy[1].WarHistory.StartedTurn = visibleWarDate(2)
	other, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(other.Diplomacy.OwnWars)
	if !bytes.Equal(original, raw) {
		t.Fatal("unrelated foreign war date changed own timing bytes")
	}
	both, err := Project(state, "b")
	if err != nil || both.Diplomacy == nil || len(both.Diplomacy.OwnWars.Wars) != 2 {
		t.Fatal("reciprocal owner did not receive both of ITS actual wars", err)
	}
	neutral := state
	neutral.Players = append([]engine.Player(nil), state.Players...)
	for i := range neutral.Players {
		if neutral.Players[i].ID == "b" {
			neutral.Players[i].NationID = "CIVILIZATION_BARBARIAN"
		}
	}
	excluded, err := Project(neutral, "a")
	if err != nil || len(excluded.Diplomacy.OwnWars.Wars) != 0 {
		t.Fatal("source civilization0 exclusion used inferred ordinals rather than canonical neutral identity", err)
	}
	state.Policy.Wars = nil
	none, err := Project(state, "a")
	if err != nil || none.Diplomacy == nil || none.Diplomacy.OwnWars == nil || len(none.Diplomacy.OwnWars.Wars) != 0 || !none.Diplomacy.OwnWars.Complete {
		t.Fatal("complete empty owner war roster became unknown", err)
	}
}
func TestOwnWarProjectionDoesNotMigrateUnknownDatesOrLegacyPins(t *testing.T) {
	state := visibleWarHistoryState(t)
	state.Diplomacy[0].WarHistory = nil
	projection, err := Project(state, "a")
	if err != nil || projection.Diplomacy.OwnWars.Wars[0].StartedTurn != nil {
		t.Fatal("unknown prior war start reconstructed from contact/current round", err)
	}
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &runtime); err != nil {
		t.Fatal(err)
	}
	runtime.WarHistoryVersion = ""
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.Diplomacy[1].WarHistory = nil
	projection, err = Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(projection)
	if bytes.Contains(encoded, []byte("own_wars")) || bytes.Contains(encoded, []byte("war_history_version")) {
		t.Fatal("legacy viewer DTO acquired timing defaults")
	}
}
