package rules

import "testing"

// Literal released CellUnitList::CanEnter branches, without decoder/domain
// projection. The two air/space branches intentionally differ in the source.
func originalCellEntryMask(movements []NativeMovementMask, c SourceMovementCell) bool {
	if len(movements) == 0 || c.OwnCity {
		return true
	}
	common := allNativeMovement
	for _, m := range movements {
		common &= m
	}
	if common != 0 {
		if common&c.Movement != 0 {
			return true
		}
		if common&NativeMoveAir != 0 && c.Movement&NativeMoveSpace == 0 {
			return true
		}
		if common&NativeMoveLand != 0 && c.Road {
			return true
		}
		if common&NativeMoveShallowWater != 0 && common&NativeMoveSea == 0 && c.Movement&NativeMoveSea != 0 && c.AllBoatsDeepWater {
			return true
		}
		return false
	}
	for _, m := range movements {
		if m&c.Movement != 0 || m&NativeMoveAir != 0 || m&NativeMoveLand != 0 && c.Road {
			continue
		}
		if m&NativeMoveShallowWater != 0 && m&NativeMoveSea == 0 && c.Movement&NativeMoveSea != 0 && c.AllBoatsDeepWater {
			continue
		}
		return false
	}
	return true
}
func TestSourceMovementAllMasksMatchReleasedBranches(t *testing.T) {
	for left := NativeMovementMask(0); left <= allNativeMovement; left++ {
		for right := NativeMovementMask(0); right <= allNativeMovement; right++ {
			for _, surface := range []NativeMovementMask{0, NativeMoveLand, NativeMoveMountain, NativeMoveShallowWater, NativeMoveSea, NativeMoveSpace, NativeMoveLand | NativeMoveShallowWater, NativeMoveSea | NativeMoveAir} {
				for flags := 0; flags < 8; flags++ {
					c := SourceMovementCell{Movement: surface, OwnCity: flags&1 != 0, Road: flags&2 != 0, AllBoatsDeepWater: flags&4 != 0}
					m := []NativeMovementMask{left, right}
					if got, want := SourceMovementMasksCanEnter(m, c), originalCellEntryMask(m, c); got != want {
						t.Fatal("source common/per-member mask or exception differs", m, c, got, want)
					}
				}
			}
		}
	}
}
func TestRetailAllBoatsDeepWaterPreservesPinnedWonderFlag(t *testing.T) {
	effects := retailWonderRuntimeEffects(RetailWonder{ID: "W", Flags: []string{"AllBoatsDeepWater"}}, nil)
	if len(effects) != 1 || effects[0].Kind != "all_boats_deep_water" {
		t.Fatal("applicable source wonder exception lost", effects)
	}
}
