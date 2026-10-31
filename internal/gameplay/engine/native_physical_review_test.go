package engine

import (
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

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
