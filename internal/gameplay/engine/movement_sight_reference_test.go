package engine

// referenceMovementSight freezes the scanner before indexed/counted sight.
// Purpose: compatibility oracle for existing pinned geometry/range/LOS, not a
// claim that the server's rectangular coordinates are native skew MapPoint cells.
func referenceMovementSight(state State, playerID string, globalRadar bool) map[string]bool {
	visible := map[string]bool{}
	add := func(id string, radius int) {
		origin, ok := tileByID(state, id)
		if !ok {
			return
		}
		for _, tile := range state.Tiles {
			if state.TileDistance(origin, tile) <= radius && combatHasLOS(state, origin, tile) {
				visible[tile.ID] = true
			}
		}
	}
	for _, unit := range state.Units {
		if unit.OwnerID == playerID {
			add(unit.TileID, max(2, unit.VisibilityRange))
		}
	}
	for _, city := range state.Cities {
		if city.OwnerID == playerID {
			add(city.TileID, 2)
		}
	}
	for _, overlay := range state.Overlays {
		if overlay.OwnerID != playerID || overlay.Remaining > 0 || overlay.Kind != "improvement" {
			continue
		}
		radius := max(overlay.VisionRange, overlay.RadarRange)
		if overlay.ListeningPost {
			radius = max(radius, 2)
		}
		if radius > 0 {
			add(overlay.TileID, radius)
		}
	}
	if globalRadar && HasActiveWonderEffect(state, playerID, EffectGlobalRadar) {
		for _, tile := range state.Tiles {
			visible[tile.ID] = true
		}
	}
	return visible
}
