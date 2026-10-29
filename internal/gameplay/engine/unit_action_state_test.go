package engine

import (
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func nativeActionRuntime() *rules.RuntimeRules {
	return &rules.RuntimeRules{UnitActionStateVersion: rules.OriginalUnitActionStateVersion, Movement: rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1}, Constants: rules.RuntimeConstants{SpecialActionMoveCost: 100}, Starter: rules.RuntimeStarter{Movement: 300}}
}
func TestNativeActionStateTracksActualSpecialSpendWithoutChangingOrdinaryCost(t *testing.T) {
	rt := nativeActionRuntime()
	u := Unit{Movement: 300, FirstMove: NewFirstMove(rt), ActionState: NewUnitActionState(rt)}
	if u.ActionState == nil || *u.ActionState.UsedSpecial || *u.ActionState.Fought {
		t.Fatalf("new flags unavailable/not reset %+v", u)
	}
	if err := spendSpecialMove(&u, rt); err != nil {
		t.Fatal(err)
	}
	if u.Movement != 200 || *u.FirstMove || !*u.ActionState.UsedSpecial || *u.ActionState.Fought {
		t.Fatalf("spent flags %+v", u)
	}
	rejected := u
	if err := spendSpecialMove(&rejected, &rules.RuntimeRules{Constants: rules.RuntimeConstants{SpecialActionMoveCost: 301}}); err == nil {
		t.Fatal("unaffordable action accepted")
	}
	if rejected.Movement != 200 || !*rejected.ActionState.UsedSpecial {
		t.Fatal("failed spend mutated flags")
	}
	var old Unit
	old.Movement = 200
	if err := spendSpecialMove(&old); err != nil || old.ActionState != nil || old.Movement != 199 {
		t.Fatalf("legacy action changed %+v/%v", old, err)
	}
	raw, _ := json.Marshal(old)
	var data map[string]json.RawMessage
	_ = json.Unmarshal(raw, &data)
	if _, ok := data["action_state"]; ok {
		t.Fatalf("legacy omission changed %s", raw)
	}
}
func TestActualRoundResetClearsFlagsIncludingCargoButNotLegacy(t *testing.T) {
	rt := nativeActionRuntime()
	u := Unit{TransportID: "carrier", Movement: 0, ActionState: NewUnitActionState(rt)}
	*u.ActionState.UsedSpecial = true
	*u.ActionState.Fought = true
	s := State{Units: []Unit{u, {Movement: 0}}}
	refreshStarterMovement(&s, rt)
	for _, u := range s.Units {
		if u.ActionState == nil || *u.ActionState.UsedSpecial || *u.ActionState.Fought {
			t.Fatalf("actual reset leaves spent/missing own flags %+v", u)
		}
	}
	legacy := State{Units: []Unit{{Movement: 0}}}
	refreshStarterMovement(&legacy, &rules.RuntimeRules{Starter: rules.RuntimeStarter{Movement: 3}})
	if legacy.Units[0].ActionState != nil {
		t.Fatal("legacy flag migration")
	}
}
func TestNativeActionResetCoversSpaceAndDoesNotDependOnMovementRefresh(t *testing.T) {
	rt := nativeActionRuntime()
	rt.Starter.Movement = 0
	s := State{Units: []Unit{{ID: "space", InSpace: true, ReentryTurns: 9, ActionState: NewUnitActionState(rt)}, {ID: "cargo", TransportID: "ship", ActionState: NewUnitActionState(rt)}}}
	for _, u := range s.Units {
		*u.ActionState.UsedSpecial = true
		*u.ActionState.Fought = true
	}
	advanceYearEffects(&s, rt)
	for _, u := range s.Units {
		if *u.ActionState.UsedSpecial || *u.ActionState.Fought {
			t.Fatal("turn action reset incorrectly tied to movement/space eligibility")
		}
	}
}
func TestSpecialSpendPreservesUnknownFoughtAndBattlePreservesUnknownSpecial(t *testing.T) {
	rt := nativeActionRuntime()
	u := Unit{Movement: 200}
	if err := spendSpecialMove(&u, rt); err != nil {
		t.Fatal(err)
	}
	if u.ActionState == nil || u.ActionState.UsedSpecial == nil || !*u.ActionState.UsedSpecial || u.ActionState.Fought != nil {
		t.Fatal("special spend invented absent fought history")
	}
	other := Unit{}
	markUnitFought(&other, rt)
	if other.ActionState == nil || other.ActionState.Fought == nil || !*other.ActionState.Fought || other.ActionState.UsedSpecial != nil {
		t.Fatal("battle invented absent special history")
	}
}
