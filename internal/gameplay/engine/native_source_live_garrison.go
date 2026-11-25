package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSourceArmyRawStrength(ctx context.Context, state State, actor, id string, r *rules.RuntimeRules) (retail.Strength, error) {
	return nativeArmyStrength(ctx, state, actor, id, r, true)
}

// An army bid may represent its cargo. A city garrison counts the actual
// defending units, never the transported passengers or a ship in orbit.
func nativeArmyStrength(ctx context.Context, state State, actor, id string, r *rules.RuntimeRules, includeCargo bool) (retail.Strength, error) {
	var total retail.Strength
	army, known := armyByID(&state, id)
	if !known || army.OwnerID != actor || army.NativeOrders == nil || !army.NativeOrders.Empty || len(army.UnitIDs) == 0 {
		return total, ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, id := range army.UnitIDs {
		if err := ctx.Err(); err != nil {
			return retail.Strength{}, err
		}
		u, known := unitByID(state, id)
		if !known || u.OwnerID != actor || u.ArmyID != army.ID || u.TransportID != "" || u.InSpace && !knownSourceOrbit(state, *u) || !validNativeUnitHealth(u.NativeHealth) {
			return total, ErrNativeSourceTurnCallbacksUnavailable
		}
		contributors := []string{id}
		if includeCargo && u.CargoCapacity > 0 {
			cargo, err := SourceCargoUnitRoster(state, id)
			if err != nil {
				return total, err
			}
			if len(cargo) > 0 {
				contributors = cargo
			}
		}
		// GetArmyStrength substitutes loaded cargo for the carrier. Use each
		// contributor's own HP, as in the observer's corrected cargo arithmetic.
		for _, member := range contributors {
			contributor, ok := unitByID(state, member)
			if !ok || !validNativeUnitHealth(contributor.NativeHealth) {
				return total, ErrNativeSourceTurnCallbacksUnavailable
			}
			d, known := r.Unit(contributor.TypeID)
			if !known || d.TacticalClass == nil {
				return total, ErrNativeSourceTurnCallbacksUnavailable
			}
			strength, err := retail.SourceUnitStrength(*d.TacticalClass, contributor.NativeHealth.Current, d.ProductionCost)
			if err != nil {
				return total, err
			}
			total.Defenders += strength.Defenders
			total.RangedUnits += strength.RangedUnits
			total.Attack += strength.Attack
			total.Defense += strength.Defense
			total.Ranged += strength.Ranged
			total.Value += strength.Value
			for _, v := range []float64{total.Attack, total.Defense, total.Ranged, total.Value} {
				if math.IsNaN(v) || math.IsInf(v, 0) || v > 1<<53-1 {
					return total, ErrNativeSourceFrameUnavailable
				}
			}
		}
	}
	return total, nil
}
func nativeSourceGarrisonUnitTypes(state State, city City, actor string) ([]string, error) {
	ids, err := SourceCellUnitRoster(state, city.TileID)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, id := range ids {
		u, known := unitByID(state, id)
		if !known || u.OwnerID != actor {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		out = append(out, u.TypeID)
	}
	return out, nil
}
func applyNativeSourceCurrentGarrisons(s *nativeSourceResolutionSession) error {
	ids, err := SourceActorArmyRoster(*s.state, s.actor)
	if err != nil {
		return err
	}
	inspector := &Inspector{state: *s.state, runtime: s.runtime, cities: map[string]int{}}
	for n, c := range s.state.Cities {
		inspector.cities[c.ID] = n
	}
	for _, id := range ids {
		army, known := armyByID(s.state, id)
		if !known {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if len(army.UnitIDs) == 0 {
			return ErrNativeSourceFrameUnavailable
		}
		u, known := unitByID(*s.state, army.UnitIDs[0])
		if !known {
			return ErrNativeSourceFrameUnavailable
		}
		if !physicalOnMap(*u) {
			continue
		}
		var city *City
		for n := range s.state.Cities {
			if s.state.Cities[n].TileID == u.TileID {
				city = &s.state.Cities[n]
				break
			}
		}
		if city == nil || city.OwnerID != s.actor {
			continue
		}
		if army.NativeOrders == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if !army.NativeOrders.Empty {
			continue
		}
		strength, err := nativeArmyStrength(s.ctx, *s.state, s.actor, id, s.runtime, false)
		if err != nil {
			return err
		}
		bonus := inspector.CityDefenderBonus(city.ID, s.actor)
		if bonus == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		defense, err := retail.NativeGarrisonDefense(strength.Defenders, int64(strength.Defense), *bonus)
		if err != nil {
			return err
		}
		p := city.NativeEconomy.TurnState
		if int64(p.CurrentGarrison)+strength.Defenders > math.MaxInt8 {
			return ErrNativeSourceFrameUnavailable
		}
		p.CurrentGarrison += int32(strength.Defenders)
		p.CurrentGarrisonStrength += float64(defense)
		if math.IsNaN(p.CurrentGarrisonStrength) || math.IsInf(p.CurrentGarrisonStrength, 0) || math.Abs(p.CurrentGarrisonStrength) > 1<<53-1 {
			return ErrNativeSourceFrameUnavailable
		}
	}
	return nil
}
