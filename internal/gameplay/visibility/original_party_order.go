package visibility

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func projectedPartyPayment(projection Projection) (rules.OriginalOrderPayment, bool, error) {
	if projection.Rules == nil {
		return rules.OriginalOrderPayment{}, false, nil
	}
	return rules.OriginalOrderPaymentForCommand(rules.RuntimeRules{OrderBindingsVersion: projection.Rules.OrderBindingsVersion, OrderBindings: projection.Rules.OrderBindings, Orders: projection.Rules.Orders}, engine.CommandThrowParty)
}
func projectedPartyUnitAllowed(projection Projection, unit UnitProjection) bool {
	_, bound, err := projectedPartyPayment(projection)
	if err != nil {
		return false
	}
	if !bound {
		return true
	}
	if projection.Rules.UnitActions == nil || projection.Rules.UnitActions.Version != rules.OriginalUnitActionStateVersion || hasEffect(unit.Effects, engine.EffectNoFuelThenCrash) || unit.TransportID != "" {
		return false
	}
	if unit.ArmyID == "" {
		return projectedNativeUnitReady(unit, projection.Rules.UnitActions.SpecialActionMoveCost)
	}
	found := false
	for _, member := range projection.Units {
		if member.OwnerID != unit.OwnerID || member.ArmyID != unit.ArmyID {
			continue
		}
		if member.TransportID != "" || !projectedNativeUnitReady(member, projection.Rules.UnitActions.SpecialActionMoveCost) {
			return false
		}
		found = found || member.ID == unit.ID
	}
	return found
}
func projectedNativeUnitReady(unit UnitProjection, cost int) bool {
	var used, fought *bool
	if unit.ActionState != nil {
		if unit.ActionState.Version != rules.OriginalUnitActionStateVersion {
			return false
		}
		used, fought = unit.ActionState.UsedSpecial, unit.ActionState.Fought
	}
	ready, known, err := rules.OriginalSpecialReadiness(context.Background(), unit.FirstMove, unit.Movement, cost, used, fought)
	return err == nil && known && ready
}

// Only the bound native party command can use the source FIRST_MOVE allowance;
// do not accidentally grant zero-MP permission to unrelated legacy actions.
func zeroMoveNativePartyActions(projection Projection, tiles map[string]TileProjection, cities map[string]CityProjection, unit UnitProjection, playerID string) []ActionProjection {
	_, bound, err := projectedPartyPayment(projection)
	if err != nil || !bound || !projectedPartyUnitAllowed(projection, unit) || !hasEffect(unit.Effects, engine.EffectThrowParty) {
		return nil
	}
	origin, ok := tiles[unit.TileID]
	if !ok {
		return nil
	}
	var actions []ActionProjection
	for _, city := range cities {
		target, ok := tiles[city.TileID]
		if !ok || city.OwnerID == playerID || !projection.adjacent(origin, target) || !partyActionAllowed(projection, city.OwnerID) {
			continue
		}
		actions = append(actions, action(engine.CommandThrowParty, "throw-party", unit.ID, city.ID, map[string]string{"unit_id": unit.ID, "city_id": city.ID}, []string{"unit_id", "city_id"}))
	}
	return actions
}
