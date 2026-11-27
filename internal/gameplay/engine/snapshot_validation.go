package engine

import "reflect"

// Compare validation inputs, not graphs suitable for transfer to a writer.
// Pure ValidateState traverses visible slice elements. Compare all of them
// in order (including nil vs empty), not unused backing elements. Non-wire
// observations/errors are ineligible, not world facts that a receipt covers.
func sameValidationWorld(a, b State) bool {
	if a.NativeSourcePreflight || b.NativeSourcePreflight || a.NativePhysicalOrderError != nil || b.NativePhysicalOrderError != nil || a.AIObservationTrace != nil || b.AIObservationTrace != nil {
		return false
	}
	if len(a.Tiles) != len(b.Tiles) || (a.Tiles == nil) != (b.Tiles == nil) {
		return false
	}
	if len(a.Tiles) != 0 && &a.Tiles[0] != &b.Tiles[0] {
		for i := range a.Tiles {
			if !sameGuardTile(a.Tiles[i], b.Tiles[i]) {
				return false
			}
		}
	}
	a.Tiles, b.Tiles = nil, nil
	return samePhysicalValue(reflect.ValueOf(a), reflect.ValueOf(b))
}
