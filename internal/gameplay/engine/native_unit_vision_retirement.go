package engine

import (
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// Unit::RemoveAllReferences -> KillVision -> UndoVision. This is a real death
// writer over retained masks, not a repair from a post-death census. The generic
// physical departure conservatively invalidates unjoined LOS; this closure owns
// the exact joined result before departure and publishes it at that same body.
func nativeUnitVisionRetirement(state *State, dying Unit, r *rules.RuntimeRules) func() {
	if state == nil || state.Topology == nil || state.Topology.Shape != topology.Flat || len(state.Cities) != 0 || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.NativeSourceTurn.Events.LegacyTriggerLinkVersion != NativeLegacySlicLinkVersion || !nativeSourceScriptsExcludeEvent(r, "KillUnit") {
		return nil
	}
	plan := prepareNativeUnitUndoVision(state, dying, r)
	if plan == nil {
		return nil
	}
	return func() { plan.publish(state) }
}

type nativeUndoVisionPlan struct {
	units  map[string]NativeUnitVision
	cities map[string]NativeUnitVision
}

func (plan nativeUndoVisionPlan) publish(state *State) {
	for i := range state.Units {
		if v, ok := plan.units[state.Units[i].ID]; ok {
			state.Units[i].NativeVision = &v
		}
	}
	for i := range state.Cities {
		c := &state.Cities[i]
		if v, ok := plan.cities[c.ID]; ok {
			c.NativeEconomy = cloneNativeCityEconomy(c.NativeEconomy)
			c.NativeEconomy.Vision = &v
		}
	}
}

// prepareNativeUnitUndoVision computes mask effects on owned data before the
// unit tree changes. The plan alone grants no permission to retire a unit.
func prepareNativeUnitUndoVision(state *State, dying Unit, r *rules.RuntimeRules) *nativeUndoVisionPlan {
	if state == nil || r == nil || r.NativeUnitVision == nil || rules.ValidateNativeUnitVision(r.NativeUnitVision) != nil || math.Trunc(r.NativeUnitVision.MaxRadius) != r.NativeUnitVision.MaxRadius {
		return nil
	}
	grid := state.Topology
	if grid == nil || grid.Validate() != nil || grid.Width > math.MaxInt16 || grid.Height > math.MaxInt16 || len(state.Overlays) != 0 || len(state.Wonders) != 0 {
		return nil
	}
	player, known := playerByIDValue(*state, dying.OwnerID)
	if !known || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= rules.OriginalMaxPlayers {
		return nil
	}
	type subject struct {
		id, owner string
		rule      rules.NativeUnitVisionRule
		tile      Tile
		radius    float64
		city      bool
	}
	subjects := make([]subject, 0, len(state.Units)+len(state.Cities))
	plan := &nativeUndoVisionPlan{units: make(map[string]NativeUnitVision, len(state.Units)), cities: make(map[string]NativeUnitVision, len(state.Cities))}
	loadSubject := func(id, owner, kind, tileID string, city bool) (subject, bool) {
		d, known := r.Unit(kind)
		row, observed := r.NativeUnitVision.Unit(kind)
		tile, located := tileByID(*state, tileID)
		if !known || !observed || row.CityOrTrader != city || d.NativeBegin == nil || d.NativeBegin.SourceSHA256 != r.NativeUnitVision.SourceSHA256 || d.NativeBegin.SourceIndex != row.SourceIndex || !located || tile.X < 0 || tile.Y < 0 || tile.X >= grid.Width || tile.Y >= grid.Height {
			return subject{}, false
		}
		return subject{id: id, owner: owner, rule: row, tile: tile, radius: row.Radius, city: city}, true
	}
	var origin Tile
	var radius float64
	found := false
	for _, unit := range state.Units {
		if unit.TransportID != "" || unit.InSpace || unit.NativeVision == nil || unit.NativeVision.Version != nativeUnitVisionVersion {
			return nil
		}
		s, ok := loadSubject(unit.ID, unit.OwnerID, unit.TypeID, unit.TileID, false)
		if !ok {
			return nil
		}
		subjects = append(subjects, s)
		plan.units[unit.ID] = *unit.NativeVision
		if unit.ID == dying.ID {
			if unit.OwnerID != dying.OwnerID {
				return nil
			}
			origin, radius, found = s.tile, s.radius, true
		}
	}
	if !found {
		return nil
	}
	for _, city := range state.Cities {
		if city.NativeEconomy == nil || city.NativeEconomy.Vision == nil || city.NativeEconomy.Vision.Version != nativeUnitVisionVersion {
			return nil
		}
		plan.cities[city.ID] = *city.NativeEconomy.Vision
		// UndoVision never removes a foreign city's visibility.
		if city.OwnerID != dying.OwnerID {
			continue
		}
		s, ok := loadSubject(city.ID, city.OwnerID, city.TypeID, city.TileID, true)
		if !ok || city.NativeEconomy.Size == nil || !city.NativeEconomy.Size.VisionAdded || validateNativeCitySize(city, r) != nil {
			return nil
		}
		s.radius = city.NativeEconomy.Size.VisionRadius
		subjects = append(subjects, s)
	}
	ambiguousPole := func(a, b Tile) bool {
		if grid.Shape != topology.Earth {
			return false
		}
		max := r.NativeUnitVision.MaxRadius + .5
		return float64(a.Y+b.Y) <= max || float64(2*(grid.Height-1)-a.Y-b.Y) <= max
	}
	bit := uint32(1) << uint(*player.NativeIndex)
	maxSquared := int64((r.NativeUnitVision.MaxRadius + .5) * (r.NativeUnitVision.MaxRadius + .5))
	for _, hostile := range subjects {
		v := plan.units[hostile.id]
		if hostile.owner == dying.OwnerID || v.Direct&bit == 0 {
			continue
		}
		if ambiguousPole(origin, hostile.tile) {
			return nil
		}
		dx, dy := grid.Delta(origin.X, origin.Y, hostile.tile.X, hostile.tile.Y)
		// Declared RECT projection of the source dying-unit search neighbourhood.
		rangeCells := int(radius)
		if dx < -rangeCells || dx > rangeCells || dy < -rangeCells || dy > rangeCells {
			continue
		}
		seen := false
		for _, friendly := range subjects {
			if friendly.owner != dying.OwnerID || (!friendly.city && friendly.id == dying.ID) || friendly.rule.CanSee&hostile.rule.VisionClass == 0 {
				continue
			}
			if ambiguousPole(friendly.tile, hostile.tile) {
				return nil
			}
			fx, fy := grid.Delta(friendly.tile.X, friendly.tile.Y, hostile.tile.X, hostile.tile.Y)
			distance := int64(fx)*int64(fx) + int64(fy)*int64(fy)
			if distance <= maxSquared && distance <= int64((friendly.radius+.5)*(friendly.radius+.5)) {
				seen = true
				break
			}
		}
		if !seen {
			v.Direct &^= bit
			plan.units[hostile.id] = v
		}
	}
	return plan
}
