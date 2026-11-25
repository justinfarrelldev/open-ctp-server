package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The native economy's declared RECT projection uses unit-hop (Chebyshev)
// normalized distance and squared Euclidean fallback distance. These are NOT
// raw MapPoint coordinates or a claim about skew maps' seam/parity conversion.
// Keep its adapter separate from slaveCityGeometry's raw ScreenPoint metric.
type projectedSlaveCityGeometry struct {
	width, height int32
	wrapX, wrapY  bool
}

func (g projectedSlaveCityGeometry) validatePoint(p slaveCityPoint) error {
	if g.width <= 0 || g.height <= 0 || g.width > math.MaxInt16 || g.height > math.MaxInt16 || int64(g.width)*int64(g.height) > 1<<20 || p.x < 0 || p.y < 0 || p.x >= g.width || p.y >= g.height {
		return errSourceSlaveCityUnavailable
	}
	return nil
}
func (g projectedSlaveCityGeometry) distance(a, b slaveCityPoint, squared bool) (int32, error) {
	if err := g.validatePoint(a); err != nil {
		return 0, err
	}
	if err := g.validatePoint(b); err != nil {
		return 0, err
	}
	dx, dy := int64(b.x)-int64(a.x), int64(b.y)-int64(a.y)
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if g.wrapX && 2*dx > int64(g.width) {
		dx = int64(g.width) - dx
	}
	if g.wrapY && 2*dy > int64(g.height) {
		dy = int64(g.height) - dy
	}
	value := max(dx, dy)
	if squared {
		value = dx*dx + dy*dy
	}
	if value > math.MaxInt32 {
		return 0, errSourceSlaveCityUnavailable
	}
	return int32(value), nil
}

// MakePop's compact argument uses 1..32 for the actual source player slots;
// zero is reserved for source -1/free population, never a missing identity.
func nativeVictorySlaveOriginRef(state State, loser string) (int, error) {
	if state.NativeSourcePreflight || state.NativePhysicalOrderError != nil {
		return 0, errSourceSlaveCityUnavailable
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return 0, err
	}
	if runtime == nil {
		return 0, errSourceSlaveCityUnavailable
	}
	identity, err := nativeIdentityFor(state, loser, runtime)
	if err != nil {
		return 0, err
	}
	if identity == nil {
		return 0, errSourceSlaveCityUnavailable
	}
	return identity.NativeIndex + 1, nil
}

// A read-only source-fact adapter. It takes current pinned rules itself, binds
// the actual complete owned city and physical cell arrays, and owns all scalar
// dependencies BEFORE any borrowed ctx.Err callback. The selected ID is data;
// callers still need real source/body/work-CAS/factory admission and a fresh
// world check before enqueueing MakePop and executing immediate victory SLIC.
func nativeProjectedVictorySlaveCity(ctx context.Context, state State, actor, originTile string) (string, error) {
	if ctx == nil || actor == "" || state.NativeSourcePreflight || state.NativePhysicalOrderError != nil || state.Topology == nil || len(state.Tiles) == 0 || len(state.Tiles) > 1<<20 || len(state.Cities) > 1<<20 || len(state.Units) > 1<<20 || len(state.Players) > rules.OriginalMaxPlayers {
		return "", errSourceSlaveCityUnavailable
	}
	grid := *state.Topology
	if err := grid.Validate(); err != nil {
		return "", errSourceSlaveCityUnavailable
	}
	if grid.Width > math.MaxInt16 || grid.Height > math.MaxInt16 || int64(grid.Width)*int64(grid.Height) > 1<<20 {
		return "", errSourceSlaveCityUnavailable
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return "", err
	}
	if runtime == nil || runtime.NativeEconomy == nil || runtime.NativeEconomy.Geometry != rules.NativeEconomyGeometry || runtime.NativeEconomy.VictorySlavery == nil || runtime.NativeEconomy.VictorySlavery.DistanceVersion != rules.NativeVictorySlaveProjectedDistanceVersion {
		return "", errSourceSlaveCityUnavailable
	}
	capacity := runtime.NativeEconomy.VictorySlavery.SlavesPerMilitary
	roster, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return "", err
	}
	physical, err := PrepareSourcePhysicalRosters(state)
	if err != nil {
		return "", err
	}
	geometry := projectedSlaveCityGeometry{int32(grid.Width), int32(grid.Height), grid.WrapX(), grid.WrapY()}
	points := make(map[string]slaveCityPoint, len(state.Tiles))
	for _, tile := range state.Tiles {
		if tile.ID == "" || tile.X < 0 || tile.X >= grid.Width || tile.Y < 0 || tile.Y >= grid.Height {
			return "", errSourceSlaveCityUnavailable
		}
		if _, duplicate := points[tile.ID]; duplicate {
			return "", errSourceSlaveCityUnavailable
		}
		points[tile.ID] = slaveCityPoint{int32(tile.X), int32(tile.Y)}
	}
	origin, known := points[originTile]
	if !known {
		return "", errSourceSlaveCityUnavailable
	}
	cities := make(map[string]City, len(state.Cities))
	for _, city := range state.Cities {
		if _, duplicate := cities[city.ID]; duplicate {
			return "", errSourceSlaveCityUnavailable
		}
		cities[city.ID] = city
	}
	units := make(map[string]Unit, len(state.Units))
	for _, unit := range state.Units {
		if _, duplicate := units[unit.ID]; duplicate {
			return "", errSourceSlaveCityUnavailable
		}
		units[unit.ID] = unit
	}
	candidates := make([]slaveCityCandidate, 0, len(roster))
	for _, id := range roster {
		city, known := cities[id]
		if !known || city.OwnerID != actor || validateNativeCityEconomyIdentity(state, city, runtime) != nil || city.NativeEconomy.Slavery == nil || validateNativeCitySlavery(city) != nil {
			return "", errSourceSlaveCityUnavailable
		}
		slaves := city.Specialists["POP_SLAVE"]
		if city.Population < 0 || city.Population > math.MaxInt32 || slaves < 0 || slaves > math.MaxInt16 || slaves > city.Population {
			return "", errSourceSlaveCityUnavailable
		}
		point, known := points[city.TileID]
		if !known {
			return "", errSourceSlaveCityUnavailable
		}
		cell, err := physical.Cell(city.TileID)
		if err != nil {
			return "", err
		}
		var military int32
		for _, id := range cell {
			unit, known := units[id]
			if !known {
				return "", errSourceSlaveCityUnavailable
			}
			definition, known := runtime.Unit(unit.TypeID)
			if !known || definition.TacticalClass == nil || rules.ValidateUnitTacticalClass(definition.TacticalClass) != nil {
				return "", errSourceSlaveCityUnavailable
			}
			// GetSlaveCity counts raw GetAttack()>0. No HP/friendliness/rounded attack/
			// GetOffense/CanFight threshold or transported-unit world census shortcut.
			if definition.TacticalClass.Attack > 0 {
				military++
			}
		}
		candidates = append(candidates, slaveCityCandidate{id, point, military, int32(slaves)})
	}
	return sourceSlaveCityUsingMetric(ctx, geometry, origin, capacity, candidates)
}
