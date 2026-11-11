package rules

// SourceMovementCell contains current visible permission facts only. It is not
// occupancy, fuel, movement allowance, city assault or command authority.
type SourceMovementCell struct {
	Movement          NativeMovementMask `json:"movement"`
	Road              bool               `json:"road,omitempty"`
	OwnCity           bool               `json:"own_city,omitempty"`
	AllBoatsDeepWater bool               `json:"all_boats_deep_water,omitempty"`
}

// SourceMovementMasksCanEnter preserves CellUnitList::CanEnter's shared-mask
// branch and, only when the intersection is empty, its per-member branch. Air
// on space differs between those branches in the released source.
func SourceMovementMasksCanEnter(movements []NativeMovementMask, cell SourceMovementCell) bool {
	if len(movements) == 0 || cell.OwnCity {
		return true
	}
	if cell.Movement&^allNativeMovement != 0 {
		return false
	}
	intersection := allNativeMovement
	for _, movement := range movements {
		if movement&^allNativeMovement != 0 {
			return false
		}
		intersection &= movement
	}
	if intersection != 0 {
		return SourceMovementMaskCanEnter(intersection, cell, true)
	}
	for _, movement := range movements {
		if !SourceMovementMaskCanEnter(movement, cell, false) {
			return false
		}
	}
	return true
}

// SourceMovementMaskCanEnter is the common scalar branch used by actual source
// cell rosters and hypothetical moving cohorts, after empty/own-city checks.
func SourceMovementMaskCanEnter(movement NativeMovementMask, cell SourceMovementCell, common bool) bool {
	if movement&^allNativeMovement != 0 || cell.Movement&^allNativeMovement != 0 {
		return false
	}
	return movement&cell.Movement != 0 || movement&NativeMoveAir != 0 && (!common || cell.Movement&NativeMoveSpace == 0) || movement&NativeMoveLand != 0 && cell.Road || movement&NativeMoveShallowWater != 0 && movement&NativeMoveSea == 0 && cell.Movement&NativeMoveSea != 0 && cell.AllBoatsDeepWater
}
