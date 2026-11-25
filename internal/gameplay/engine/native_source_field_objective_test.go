package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceFieldObjectiveUsesOnlyDetectedArmy(t *testing.T) {
	s, _ := bombardOpportunityFixture()
	u := s.Units[0]
	s.Tiles[1].OwnerID = u.OwnerID
	target := observedNativeFieldTarget(s, u.OwnerID)
	if target == nil || target.TargetArmyID != "defenders" {
		t.Fatalf("missing subject: %+v", target)
	}
	s.Units[1].NativeVision.Direct = 0
	if observedNativeFieldTarget(s, u.OwnerID) != nil {
		t.Fatal("hidden army retained")
	}
	s.Units[1].NativeVision.Direct = 2
	s.Policy.Wars = nil
	if observedNativeFieldTarget(s, u.OwnerID) != nil {
		t.Fatal("peace did not retire hostile subject")
	}
}

func TestNativeSourceFieldApproachThenAdjacentCellCombat(t *testing.T) {
	s := task8State()
	s.Cities = nil
	s.Units = s.Units[:2]
	u := &s.Units[0]
	u.ArmyID = "scout"
	u.VisibilityRange = 4
	u.Movement = 200
	u.FirstMove = new(bool)
	*u.FirstMove = true
	u.Health = 10
	u.Attack = 5
	s.Units[1].TileID = "e"
	s.Units[1].ArmyID = "invaders"
	s.Policy.Wars = []TurnPolicyWar{{A: "player-a", B: "player-b"}}
	s.Armies = []Army{{ID: "scout", OwnerID: u.OwnerID, UnitIDs: []string{u.ID}}}
	goal := observedNativeFieldTarget(s, u.OwnerID)
	if goal == nil {
		t.Fatal("missing visible invader")
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	u.TypeID = "ground"
	s.Units[1].TypeID = "ground"
	r.Units = []rules.RuntimeUnitDefinition{{ID: "fighter", MaxFuel: 2400}, {ID: "ground", Domain: DomainLand, Movement: 4}}
	w := newNativeSourceSchedulerWork()
	w.Squads = []retail.AllocationSquad{{ID: "scout", Agents: []retail.AllocationAgent{{ID: "scout", Executable: true, Class: retail.ClassExplore}}}}
	if observedNativeFieldApproach(s, u.OwnerID, s.Units[:1], w, goal, r) != nil {
		t.Fatal("scout acquired attack class")
	}
	w.Squads[0].Agents[0].Class |= retail.ClassAttack
	o := observedNativeFieldApproach(s, u.OwnerID, s.Units[:1], w, goal, r)
	if o == nil || o.Kind != CommandMoveUnit || o.TileID == "e" {
		t.Fatalf("approach = %+v", o)
	}
	kind, err := applyUnitCommand(&s, Command{ActorPlayerID: u.OwnerID, Type: o.Kind, Payload: o.Payload()}, r)
	if err != nil || !o.applied(s, kind) {
		t.Fatalf("ordinary approach: %s %v", kind, err)
	}
	contact := observedNativeFieldApproach(s, u.OwnerID, s.Units[:1], w, goal, r)
	if contact == nil || contact.Kind != CommandCombat || contact.Target != "scout" || contact.TileID != "e" {
		t.Fatalf("adjacent contact: %+v", contact)
	}
	raw, err := NormalizeNativeSourceBodyPayload(contact.Kind, contact.Payload())
	if err != nil || !bytes.Equal(raw, contact.Payload()) || bytes.Contains(raw, []byte("invaders")) {
		t.Fatalf("field contact payload: %s %v", raw, err)
	}
	s.Units[1].TypeID = "fighter"
	if o := observedNativeFieldApproach(s, u.OwnerID, s.Units[:1], w, goal, r); o != nil {
		t.Fatal("sealed field melee against disclosed fuel-dependent fighter", o)
	}
	s.Units[1].TypeID = "ground"
	s.Phase.Mode = "hybrid"
	if o := observedNativeFieldApproach(s, u.OwnerID, s.Units[:1], w, goal, r); o != nil {
		t.Fatal("attack crossed hybrid conflict components")
	}
	s.Policy.Components = [][]string{{u.OwnerID, s.Units[1].OwnerID}}
	if o := observedNativeFieldApproach(s, u.OwnerID, s.Units[:1], w, goal, r); o == nil || *o != *contact {
		t.Fatal("lost same-component contact")
	}

}

func TestNativeFieldObjectiveYearRefresh(t *testing.T) {
	path := filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "aidata", "Goals.txt")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// The checked-in later catalog has fields beyond the selected controller schema.
	// Read just the shipped field attack profile, not the entire mod as an installation.
	start := bytes.Index(raw, []byte("\nGOAL_ATTACK {"))
	if start < 0 {
		t.Fatal("no attack definition")
	}
	raw = raw[start:]
	end := bytes.Index(raw, []byte("\n}"))
	if end < 0 {
		t.Fatal("unterminated attack definition")
	}
	goals, err := rules.ParseRetailRawRecords("Goals.txt", raw[:end+2], rules.RetailCatalog{Prefixes: []string{"GOAL_"}})
	if err != nil {
		t.Fatal(err)
	}
	var attack rules.OriginalAIIndexedRecord
	for i, row := range goals {
		if row.ID == nativeFieldAttackGoal {
			attack = rules.OriginalAIIndexedRecord{Ordinal: i, Record: row}
			break
		}
	}
	if !nativeFieldAttackDefinition(attack) {
		t.Fatal("released GOAL_ATTACK profile not bound")
	}
	s, _ := bombardOpportunityFixture()
	p, _ := playerByID(&s, s.Units[0].OwnerID)
	p.Controller = ControllerAI
	s.NativeSourceTurn.Scheduler = newNativeSourceScheduler()
	slot := &s.NativeSourceTurn.Scheduler.Slots[*p.NativeIndex]
	session := nativeSourceResolutionSession{state: &s, actor: p.ID}
	budget := []rules.OriginalAIGoalElement{{GoalID: nativeFieldAttackGoal, MaxEval: 1, MaxExec: 1}}
	for i := int32(1); i <= 4; i++ {
		if i == 2 {
			budget[0].MaxExec = 0
		}
		if i == 3 {
			budget[0].MaxExec = 1
		}
		if i == 4 {
			s.Policy.Wars = nil
		}
		ref := NativeSourceCallbackReference{Actor: p.ID, PlayerRound: i}
		if err := session.refreshNativeFieldObjective(ref, budget, attack); err != nil {
			t.Fatal(err)
		}
		g := slot.FieldObjective
		if i%2 == 0 {
			if g != nil {
				t.Fatal("retained ineligible goal", g)
			}
			continue
		}
		if g == nil || g.Created != ref || g.TargetArmyID != "defenders" || g.TypeIndex != attack.Ordinal {
			t.Fatal("lost yearly subject or writer", g)
		}
		c := cloneNativeSourceSchedulerSlot(*slot)
		c.FieldObjective.TargetArmyID = "bad"
		if slot.FieldObjective.TargetArmyID != "defenders" {
			t.Fatal("aliased subject")
		}
	}
}
