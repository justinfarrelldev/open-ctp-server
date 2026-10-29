package visibility

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func projectedPartyPayment(projection Projection) (rules.OriginalOrderPayment, bool, error) {
	return projectedOriginalPayment(projection, engine.CommandThrowParty)
}
func projectedOriginalPayment(projection Projection, command string) (rules.OriginalOrderPayment, bool, error) {
	if projection.Rules == nil {
		return rules.OriginalOrderPayment{}, false, nil
	}
	return rules.OriginalOrderPaymentForCommand(rules.RuntimeRules{OrderBindingsVersion: projection.Rules.OrderBindingsVersion, OrderBindings: projection.Rules.OrderBindings, Orders: projection.Rules.Orders}, command)
}
func projectedPartyUnitAllowed(projection Projection, unit UnitProjection) bool {
	return projectedOriginalUnitAllowed(projection, unit, engine.CommandThrowParty)
}
func projectedOriginalUnitAllowed(projection Projection, unit UnitProjection, command string) bool {
	_, bound, err := projectedOriginalPayment(projection, command)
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

func projectedOriginalTargetAllowed(projection Projection, targetPlayerID, command string) bool {
	payment, bound, err := projectedOriginalPayment(projection, command)
	if err != nil {
		return false
	}
	if !bound {
		return true
	}
	if projection.Diplomacy == nil || projection.Diplomacy.Gold < payment.Gold {
		return false
	}
	for _, relation := range projection.Diplomacy.Relations {
		if relation.TargetPlayerID == targetPlayerID && relation.Regard == "hotwar" {
			return false
		}
	}
	return true
}

// Only explicitly bound ordinary bodies get the source FIRST_MOVE allowance;
// unrelated legacy special commands do not acquire zero-MP permission.
func zeroMoveNativeSpecialActions(projection Projection, tiles map[string]TileProjection, cities map[string]CityProjection, unit UnitProjection, playerID string) []ActionProjection {
	origin, ok := tiles[unit.TileID]
	if !ok {
		return nil
	}
	var actions []ActionProjection
	for _, body := range []struct{ command, effect, route string }{{engine.CommandThrowParty, engine.EffectThrowParty, "throw-party"}, {engine.CommandEstablishEmbassy, engine.EffectSpecialEmbassy, "establish-embassy"}} {
		if !hasEffect(unit.Effects, body.effect) {
			continue
		}
		_, bound, err := projectedOriginalPayment(projection, body.command)
		if err != nil || !bound || !projectedOriginalUnitAllowed(projection, unit, body.command) {
			continue
		}
		for _, city := range cities {
			target, ok := tiles[city.TileID]
			if !ok || city.OwnerID == playerID || !projection.adjacent(origin, target) || !projectedOriginalTargetAllowed(projection, city.OwnerID, body.command) {
				continue
			}
			if body.command == engine.CommandThrowParty && !partyActionAllowed(projection, city.OwnerID) {
				continue
			}
			if body.command == engine.CommandEstablishEmbassy && containsString(projection.EmbassyPlayerIDs, city.OwnerID) {
				continue
			}
			actions = append(actions, action(body.command, body.route, unit.ID, city.ID, map[string]string{"unit_id": unit.ID, "city_id": city.ID}, []string{"unit_id", "city_id"}))
		}
	}
	return actions
}
