package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSourceArmyRawStrength(ctx context.Context, state State, actor, id string, r *rules.RuntimeRules) (retail.Strength, error) {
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
		if !known || u.OwnerID != actor || u.ArmyID != army.ID || u.TransportID != "" || u.InSpace || !validNativeUnitHealth(u.NativeHealth) {
			return total, ErrNativeSourceTurnCallbacksUnavailable
		}
		// Embarked passengers cannot defend the city until they disembark.
		d, known := r.Unit(u.TypeID)
		if !known || d.TacticalClass == nil {
			return total, ErrNativeSourceTurnCallbacksUnavailable
		}
		strength, err := retail.SourceUnitStrength(*d.TacticalClass, u.NativeHealth.Current, d.ProductionCost)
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
		if !known || army.NativeOrders == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if !army.NativeOrders.Empty {
			continue
		}
		if len(army.UnitIDs) == 0 {
			return ErrNativeSourceFrameUnavailable
		}
		u, known := unitByID(*s.state, army.UnitIDs[0])
		if !known {
			return ErrNativeSourceFrameUnavailable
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
		strength, err := nativeSourceArmyRawStrength(s.ctx, *s.state, s.actor, id, s.runtime)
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
