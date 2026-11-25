package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type nativeOwnPeaceTerms struct{ overseas, war float64 }

// PlayHap.cpp75/105 enumerates actual ARMIES and their members, not all units.
// Native freight/cargo do not join a fabricated on-map peace cohort. Positions
// come from the first actual member (Army::GetPos), never a hidden foreign scan.
func (i *NativeEconomicInspector) sourcePeaceArmyUnits(ctx context.Context, actor string) ([]Unit, error) {
	if i.runtime.NativeArmyRosterVersion != rules.NativeArmyRosterVersion {
		return nil, ErrNativeArmyRosterUnknown
	}
	ids, err := SourceActorArmyRoster(i.state, actor)
	if err != nil {
		return nil, err
	}
	owned := make(map[string]Unit)
	for _, unit := range i.state.Units {
		if unit.OwnerID == actor {
			owned[unit.ID] = unit
		}
	}
	armies := make(map[string]Army)
	for _, army := range i.state.Armies {
		if army.OwnerID == actor {
			armies[army.ID] = army
		}
	}
	result := []Unit{}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		army, known := armies[id]
		if !known || len(army.UnitIDs) == 0 {
			return nil, ErrNativeArmyRosterUnknown
		}
		first, known := owned[army.UnitIDs[0]]
		if !known {
			return nil, ErrNativeEconomyUnavailable
		}
		position, err := sourceArmyPosition(i.state, first, &army)
		if err != nil {
			return nil, err
		}
		for _, member := range army.UnitIDs {
			unit, known := owned[member]
			if !known || unit.TileID != first.TileID {
				return nil, ErrNativeArmyRosterUnknown
			}
			unit.TileID = position // Local arithmetic input; never canonical placement.
			result = append(result, unit)
		}
	}
	return result, nil
}

func (i *NativeEconomicInspector) ownPeaceTerms(ctx context.Context, actor string, g map[string]float64) (float64, float64, error) {
	if g["OverseasCoef"] == 0 && g["WarDiscontentPerUnit"] == 0 {
		return 0, 0, nil
	}
	i.effectsMu.Lock()
	cached, known := i.peace[actor]
	i.effectsMu.Unlock()
	if known {
		return cached.overseas, cached.war, nil
	}
	var centers []Tile
	ownCityTiles := map[string]bool{}
	for _, city := range i.state.Cities {
		if city.OwnerID == actor {
			center, ok := i.centers[city.ID]
			if !ok {
				return 0, 0, ErrNativeEconomyUnavailable
			}
			centers = append(centers, center)
			ownCityTiles[city.TileID] = true
		}
	}
	if len(centers) == 0 {
		return 0, 0, nil
	}
	// Source military count skips any actual city, not only own-city cells.
	cityTiles := map[string]bool{}
	for _, city := range i.state.Cities {
		cityTiles[city.TileID] = true
	}
	militaryOutside := 0
	units := i.ownUnits[actor]
	if i.runtime.NativeEconomy.PlayerHappiness != nil {
		var err error
		units, err = i.sourcePeaceArmyUnits(ctx, actor)
		if err != nil {
			return 0, 0, err
		}
	}
	for _, unit := range units {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
		position, ok := i.unitPositions[unit.TileID]
		if !ok {
			return 0, 0, ErrNativeEconomyUnavailable
		}
		if g["OverseasCoef"] != 0 && !ownCityTiles[unit.TileID] {
			nearest := math.Inf(1)
			for _, center := range centers {
				dx, dy := i.state.TileDelta(position, center)
				distance := math.Hypot(float64(dx), float64(dy))
				if distance < nearest {
					nearest = distance
				}
			}
			// Unit::IsContentOverseas is source-constant FALSE, not a guessed DB bit.
			if nearest > g["AtHomeRadius"] {
				cached.overseas += nearest - g["AtHomeRadius"]
			}
		}
		if unit.Attack > 0 && !cityTiles[unit.TileID] && !tileHasOwnedFortification(i.state, unit.TileID, actor) {
			militaryOutside++
		}
	}
	cached.overseas *= g["OverseasCoef"]
	// Exclude PlayHap.cpp's robot-only zeroing under the neutral profile. This
	// ordinary shared rule is identical for human and AI; no hidden rank query.
	if float64(militaryOutside) > g["WarDiscontentMaxUnits"] {
		cached.war = (float64(militaryOutside) - g["WarDiscontentMaxUnits"]) * g["WarDiscontentPerUnit"] / float64(len(centers))
	}
	cached.overseas /= float64(len(centers))
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	i.effectsMu.Lock()
	i.peace[actor] = cached
	i.effectsMu.Unlock()
	return cached.overseas, cached.war, nil
}
