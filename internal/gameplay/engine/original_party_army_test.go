package engine

import (
	"bytes"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestBoundNativePartyRequiresEveryCurrentArmyMemberReadyNotOnlyActingDiplomat(t *testing.T) {
	// ArmyData::TestOrderHere may return OK for a ready valid actor, but
	// ExecuteOrder first requires ArmyData::CanPerformSpecialAction: ALL top-level
	// members. Pretest/bid success therefore cannot grant ordinary permission.
	s := sharedNativePartyState(t, 500, 100)
	spent := false
	s.Units[0].ArmyID = "group"
	rt, err := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	escort := Unit{ID: "escort", OwnerID: "player-a", ArmyID: "group", TileID: "tile-a", Movement: 300, FirstMove: &spent, ActionState: NewUnitActionState(&rt)}
	*escort.ActionState.UsedSpecial = true
	s.Units = append(s.Units, escort)
	s.Armies = []Army{{ID: "group", OwnerID: "player-a", UnitIDs: []string{"diplomat", "escort"}}}
	before, _ := CanonicalStateJSON(s)
	if _, _, _, err := Apply(s, ordinaryPartyCommand(t), s.Rules, fixtureSources()); err == nil {
		t.Fatal("acting-ready unit bypassed original ALL army readiness guard")
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) {
		t.Fatal("failed whole-army readiness mutated canonical resources")
	}
	*s.Units[1].ActionState.UsedSpecial = false
	next, _, _, err := Apply(s, ordinaryPartyCommand(t), s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range next.Units {
		if u.ID == "diplomat" && (u.Movement != 200 || !*u.ActionState.UsedSpecial) {
			t.Fatal("acting group member did not pay actual order Move")
		}
		if u.ID == "escort" && (u.Movement != 300 || *u.ActionState.UsedSpecial) {
			t.Fatal("unrelated group member incorrectly paid acting-unit Move")
		}
	}
}
