package engine

import (
	"errors"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeArmyVictoryMoveRecordsSailingFeat(t *testing.T) {
	state := nativePhysicalOrderFixture(t, func(r *rules.RuntimeRules) {
		r.Feats = append(r.Feats, rules.RuntimeFeatDefinition{ID: "FEAT_SAILED_AROUND_WORLD", Duration: 1, Effects: []rules.RuntimeStarterEffect{{ID: "sail", Kind: EffectIncreaseBoatMovement, Value: 1}}})
	})
	if err := InitializeNativePhysicalOrder(&state); err != nil {
		t.Fatal(err)
	}
	appendPhysicalUnit(t, &state, "ship", "player-a", "t0", 0)
	u := &state.Units[0]
	u.ArmyID, u.Domain, u.CircumnavigatedColumns = "fleet", DomainSea, []int{0}
	state.Armies = []Army{{ID: "fleet", OwnerID: u.OwnerID, UnitIDs: []string{u.ID}, MemberOrderVersion: rules.OriginalArmyMemberOrderVersion}}
	moveArmyToTile(&state, "fleet", "t1")
	if state.NativePhysicalOrderError != nil || u.TileID != "t1" || !containsString(state.AchievedFeatIDs, "FEAT_SAILED_AROUND_WORLD") {
		t.Fatalf("victory movement lost sailing history: unit=%s feats=%v err=%v", u.TileID, state.AchievedFeatIDs, state.NativePhysicalOrderError)
	}
}

func TestNativePhysicalSelectedUnknownCannotUseLegacyRemovalFallback(t *testing.T) {
	for _, kind := range []string{"remove", "move-army", "flood"} {
		t.Run(kind, func(t *testing.T) {
			state := nativePhysicalOrderFixture(t)
			if err := InitializeNativePhysicalOrder(&state); err != nil {
				t.Fatal(err)
			}
			appendPhysicalUnit(t, &state, "review-unit", "player-a", "t0", 0)
			state.Units[0].ArmyID = "review-army"
			state.Armies = []Army{{ID: "review-army", OwnerID: "player-a", UnitIDs: []string{"review-unit"}, MemberOrderVersion: rules.OriginalArmyMemberOrderVersion}}
			state.NativePhysicalOrder = nil
			// Canonical absence remains valid at construction, not permission to execute
			// a legacy ID-sorted removal path for a selected native profile.
			before := len(state.Units)
			if before == 0 {
				t.Fatal("review fixture must contain real appended units")
			}
			switch kind {
			case "remove":
				removeUnitAndCargo(&state, state.Units[0].ID)
			case "move-army":
				moveArmyToTile(&state, "review-army", "t1")
			case "flood":
				removeFloodedOccupants(&state, "t0")
			}
			if !errors.Is(state.NativePhysicalOrderError, ErrNativePhysicalOrderUnknown) || len(state.Units) != before || state.Units[0].TileID != "t0" {
				t.Fatal("selected missing authority used ordinary legacy fallback", state.NativePhysicalOrderError, len(state.Units), before)
			}
		})
	}
}
