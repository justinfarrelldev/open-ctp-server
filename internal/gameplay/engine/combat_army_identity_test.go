package engine

import (
	"encoding/json"
	"testing"
)

func TestCombatArmyCompactionCannotTurnActualDefenderVictoryIntoRetreat(t *testing.T) {
	state := combatState()
	state.Units = []Unit{
		{ID: "loser", OwnerID: "player-a", TileID: "a", ArmyID: "a-attackers", Attack: 1, Defense: 1, Strength: 1, Armor: 1, Health: 1, MaxHealth: 1},
		{ID: "winner", OwnerID: "player-b", TileID: "b", ArmyID: "z-defenders", Attack: 100, Defense: 100, Strength: 100, Armor: 1, Health: 10, MaxHealth: 10},
	}
	state.Armies = []Army{{ID: "a-attackers", OwnerID: "player-a", UnitIDs: []string{"loser"}}, {ID: "z-defenders", OwnerID: "player-b", UnitIDs: []string{"winner"}}}
	command := combatCommand()
	command.Payload, _ = json.Marshal(map[string]string{"attacker_army_id": "a-attackers", "defender_army_id": "z-defenders"})
	next, _, result, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if result.Combat == nil || result.Combat.Outcome != CombatOutcomeDefenderHeld || result.Combat.CapturedCityID != "" {
		t.Fatal("army compaction changed actual defender victory", result.Combat)
	}
	winner, found := unitByID(next, "winner")
	if !found || winner.TileID != "b" || !winner.Veteran {
		t.Fatal("actual surviving defender lost its victory effects", winner)
	}
	city, found := cityByID(next, "city-b")
	if !found || city.OwnerID != "player-b" {
		t.Fatal("defending city changed owner", city)
	}
}

// Removing the first army compacts the canonical slice. A borrowed defender
// pointer can then name the attacker; outcome/capture/veterans must use saved
// identities, not that pointer. This is a Go lifetime defect, not CTP2 behavior.
func TestCombatArmyCompactionCannotTurnActualAttackerVictoryIntoRetreat(t *testing.T) {
	state := combatState()
	state.Units = []Unit{
		{ID: "winner", OwnerID: "player-a", TileID: "a", ArmyID: "z-attackers", Attack: 100, Defense: 100, Strength: 100, Armor: 1, Health: 10, MaxHealth: 10},
		{ID: "loser", OwnerID: "player-b", TileID: "b", ArmyID: "a-defenders", Attack: 1, Defense: 1, Strength: 1, Armor: 1, Health: 1, MaxHealth: 1},
	}
	state.Armies = []Army{{ID: "a-defenders", OwnerID: "player-b", UnitIDs: []string{"loser"}}, {ID: "z-attackers", OwnerID: "player-a", UnitIDs: []string{"winner"}}}
	command := combatCommand()
	command.Payload, _ = json.Marshal(map[string]string{"attacker_army_id": "z-attackers", "defender_army_id": "a-defenders"})
	next, _, result, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if result.Combat == nil || result.Combat.Outcome != CombatOutcomeAttackerWon || result.Combat.CapturedCityID != "city-b" {
		t.Fatal("army compaction changed actual victory/capture", result.Combat)
	}
	winner, found := unitByID(next, "winner")
	if !found || winner.TileID != "b" || !winner.Veteran {
		t.Fatal("actual surviving attacker lost its victory effects", winner)
	}
	city, found := cityByID(next, "city-b")
	if !found || city.OwnerID != "player-a" {
		t.Fatal("defeated city retained old owner", city)
	}
}
