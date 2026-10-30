package engine

import (
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestNeutralLeaderUsesCivilizationDefaultNotSystemAccountLabel(t *testing.T) {
	state, runtime := barbarianFixture(t)
	runtime.CityNaming = &rules.RuntimeCityNaming{Civilizations: []rules.RuntimeCivilization{{ID: "BARBARIAN", LeaderName: "Attila"}}}
	if _, err := addBarbarians(&state, fmtTile(6, 6), true, runtime); err != nil {
		t.Fatal(err)
	}
	if n := nationForID(&state, "nation-barbarian"); n == nil || n.LeaderName != "Attila" {
		t.Fatal("neutral leader does not use civilization metadata")
	}
}

func TestBarbarianFactionCannotBePacifiedOrResearch(t *testing.T) {
	state, runtime := barbarianFixture(t)
	if added, err := addBarbarians(&state, fmtTile(6, 6), true, runtime); err != nil || !added {
		t.Fatal("fixture spawn failed")
	}
	body, _ := json.Marshal(map[string]any{"target_player_id": "barbarian", "at_war": false})
	if _, _, err := applyDiplomacyCommand(&state, Command{Type: CommandSetWar, ActorPlayerID: "player-a", Payload: body}); err == nil {
		t.Fatal("neutral barbarians accepted peace")
	}
	body, _ = json.Marshal(map[string]string{"proposal_id": "peace", "target_player_id": "barbarian", "kind": "peace"})
	if _, _, err := applyDiplomacyCommand(&state, Command{Type: CommandProposeAgreement, ActorPlayerID: "player-a", Payload: body}); err == nil {
		t.Fatal("neutral barbarians accepted treaty negotiations")
	}
	if BarbarianCommandAllowed(CommandSetResearch) || BarbarianCommandAllowed(CommandSetGovernment) {
		t.Fatal("barbarian strategy permits empire research/government choices")
	}
	if !BarbarianCommandAllowed(CommandCombat) || !BarbarianCommandAllowed(CommandPass) {
		t.Fatal("barbarian strategy cannot fight/end turn")
	}
}

func TestOriginalFirstCitySupportRuleKeepsRoamingBarbariansAlive(t *testing.T) {
	state, runtime := barbarianFixture(t)
	if _, err := addBarbarians(&state, fmtTile(6, 6), true, runtime); err != nil {
		t.Fatal(err)
	}
	for i := range state.Units {
		state.Units[i].ShieldHunger = 5
	}
	count := len(state.Units)
	applyReadinessSupportTax(&state, runtime)
	if len(state.Units) != count {
		t.Fatal("units were disbanded before civilization's first city (Player::BeginTurnProduction)")
	}
	for i := range state.Nations {
		if state.Nations[i].ID == "nation-barbarian" {
			state.Nations[i].MaxCityCount = 1
		}
	}
	applyReadinessSupportTax(&state, runtime)
	if len(state.Units) != 0 {
		t.Fatal("civilization that lost its cities was incorrectly exempted forever")
	}
}
