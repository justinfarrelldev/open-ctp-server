package engine

import (
	"context"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A garrison already at the selected city clears its orders. A field
// detachment can reinforce it only along a complete observed friendly route.
func nativeSourceCityBid(ctx context.Context, state State, actor string, goal NativeSourceGoal, squad retail.AllocationSquad, d goalpolicy.OriginalGoalPolicy, strategy *rules.OriginalAIEffectiveRecord, r *rules.RuntimeRules) (retail.AllocationBid, retail.AllocationStrength, error) {
	bid := retail.AllocationBid{GoalID: nativeSourceGoalAllocationID(goal), AgentID: squad.ID, Value: retail.BadUtility}
	var fresh retail.AllocationStrength
	priority, priorityKnown := nativeSourcePriorityFloor(goal)
	if len(squad.Agents) != 1 || goal.Evaluation == nil || goal.Evaluation.City == nil || !priorityKnown || goal.Evaluation.Needed == nil {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	if squad.Agents[0].Dead || !squad.Agents[0].Executable || d.RequiredClass&squad.Agents[0].Class != d.RequiredClass {
		return bid, fresh, nil
	}
	if !nativeSourceZeroStepMoveOrder(d.Order) || d.RallyFirst || d.RequiredClass&retail.ClassBombard != 0 {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	army, known := armyByID(&state, squad.ID)
	if !known || army.OwnerID != actor || len(army.UnitIDs) != 1 || !nativeArmyOrdersKnownEmpty(*army) {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	unit, known := unitByID(state, army.UnitIDs[0])
	city, exists := cityByID(state, goal.TargetCityID)
	if !known || !exists || city.OwnerID != actor || unit.OwnerID != actor || unit.TransportID != "" || unit.InSpace || !validNativeUnitMovement(unit.NativeMovement) {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	if unit.NativeMovement.Current <= 0 {
		return bid, fresh, nil
	}
	var distance float64
	if unit.TileID != city.TileID {
		for _, other := range state.Cities {
			if other.TileID == unit.TileID && other.OwnerID == actor {
				return bid, fresh, nil
			}
		} // do not strip an existing garrison
		target, ok := tileByID(state, city.TileID)
		if !ok {
			return bid, fresh, ErrNativeSourceFrameUnavailable
		}
		_, ready, err := nativeSourceObservedArmyApproach(ctx, state, *army, *unit, target, r)
		if err != nil || !ready {
			return bid, fresh, err
		}
		origin, ok := tileByID(state, unit.TileID)
		if !ok {
			return bid, fresh, ErrNativeSourceFrameUnavailable
		}
		dx, dy := state.TileDelta(origin, target)
		distance = float64(dx)*float64(dx) + float64(dy)*float64(dy)
	}
	definition, known := r.Unit(unit.TypeID)
	if !known || definition.NativeMovement == nil || definition.OriginalClass == nil || definition.TacticalClass == nil {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	if definition.MaxFuel != 0 || definition.TransportCapacity != 0 || definition.OriginalClass.Nuclear || definition.OriginalClass.CanBombard || definition.Domain != DomainLand {
		return bid, fresh, nil
	}
	// UnitPretest_None passes UnitValidForOrder. Readiness may distinguish
	// OK from NO_MOVEMENT, but Pretest_Bid accepts both and FollowPathToTask
	// explicitly accepts BOTH. Missing SPECIAL_ACTION_MOVE_COST cannot change
	// this zero-step outcome; no special action or movement debit is emitted.
	n := nationForID(&state, nationForPlayer(state, actor))
	if n == nil || n.Gold < d.Order.Gold {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	self, known := playerByIDValue(state, actor)
	if !known || self.NativeIndex == nil {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	row := nativeDiplomaticParticipantFor(&state, actor)
	if row == nil || row.Incursion == nil {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	// The actual self-incursion bit must be retained; ownership alone is not
	// a replacement for the already-executed diplomat callback.
	allowed := row.Incursion.Mask&(uint32(1)<<uint(*self.NativeIndex)) != 0
	obsolete := false
	for _, advance := range definition.ObsoleteBy {
		obsolete = obsolete || containsString(n.Advances, advance)
	}
	raw, present := strategy.Scalar("DistanceModifierFactor")
	if !present {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	modifier, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return bid, fresh, err
	}
	value, err := retail.MatchingValue(retail.Utility(priority), retail.BidWeights{DistanceModifier: retail.Utility(modifier), Obsolete: d.ObsoleteArmyBonus, Trespassing: d.TrespassingArmyBonus}, retail.BidFacts{PretestPassed: true, IncursionAllowed: allowed, TargetOwner: *self.NativeIndex, Special: squad.Agents[0].Class&retail.ClassSpecial != 0, ZOC: definition.ZOC, Attack: definition.Attack, Obsolete: obsolete, SquaredDistance: distance, MinimumMovement: unit.NativeMovement.Current})
	if err != nil {
		return bid, fresh, err
	}
	strength, err := nativeSourceArmyRawStrength(ctx, state, actor, army.ID, r)
	if err != nil {
		return bid, fresh, err
	}
	strength.Agents = int64(len(army.UnitIDs))
	bid.Value = value
	return bid, retail.AllocationStrength{AgentID: army.ID, Strength: strength}, nil
}

func nativeSourceZeroStepMoveOrder(o rules.RuntimeOrderDefinition) bool {
	return o.ID == "ORDER_MOVE" && o.EventName == "" && !o.IsTeleport && !o.IsTarget && o.Gold == 0 && (o.Range == nil || *o.Range == 0) && len(o.UnitPretest) == 1 && o.UnitPretest[0] == "None" && len(o.TargetPretest) == 1 && o.TargetPretest[0] == "MovePosition"
}

func nativeSourceObservedArmyApproach(ctx context.Context, state State, army Army, unit Unit, target Tile, r *rules.RuntimeRules) (Tile, bool, error) {
	order := MovementOrder{PlayerID: unit.OwnerID, UnitID: unit.ID, ArmyID: army.ID, UnitIDs: []string{unit.ID}, TileID: unit.TileID, TargetX: target.X, TargetY: target.Y}
	route, ok := prepareMovementRoute(state, order, r, nil)
	if !ok {
		return Tile{}, false, nil
	}
	return nativeSourceObservedGoalRoute(ctx, route, target)
}
