package engine

import (
	"context"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Recheck the next selected agent and observed route after each preceding
// physical movement. A genuinely unreachable or visited exploration target is
// a failed offer, not a PASS and not success of any other army.
func nativeSourceBatchTask(ctx context.Context, s State, actor string, goals []NativeSourceGoal, t *retail.ExecutionTask, r *rules.RuntimeRules) (NativeSourceMoveOffer, *NativeSourceMatchingTask, error) {
	var o NativeSourceMoveOffer
	if err := ctx.Err(); err != nil {
		return o, nil, err
	}
	if r == nil || !nativeSourceTaskCanAct(t) || len(t.AgentIDs) != 1 {
		return o, nil, ErrNativeSourceFrameUnavailable
	}
	army, ok := armyByID(&s, t.AgentIDs[0])
	if !ok || army.OwnerID != actor || len(army.UnitIDs) != 1 {
		return o, nil, ErrNativeSourceFrameUnavailable
	}
	u, ok := unitByID(s, army.UnitIDs[0])
	if !ok || u.OwnerID != actor {
		return o, nil, ErrNativeSourceFrameUnavailable
	}
	o = NativeSourceMoveOffer{TaskID: t.ID, ArmyID: army.ID, UnitID: u.ID, From: u.TileID}
	for _, g := range goals {
		if nativeSourceGoalAllocationID(g) != t.GoalID {
			continue
		}
		if g.Evaluation == nil || !nativeArmyOrdersKnownEmpty(*army) || u.ArmyID != army.ID || u.TransportID != "" || u.InSpace || !validNativeUnitMovement(u.NativeMovement) {
			return o, nil, ErrNativeSourceFrameUnavailable
		}
		var step Tile
		var ready bool
		var err error
		switch {
		case g.Evaluation.Settlement != nil:
			task, err := nativeSourceSettlementOffer(ctx, s, actor, g, *army, t.ID, r)
			if err != nil || task == nil {
				return o, nil, err
			}
			if task.OrderID != "ORDER_MOVE" {
				return o, nil, errNativeBatchChildOrder
			}
			step, ready = tileByID(s, task.NextTileID)
			if !ready {
				return o, nil, ErrNativeSourceFrameUnavailable
			}
			if step.Ruin != nil {
				return o, nil, errNativeBatchChildOrder
			}
			return o, task, nil
		case g.Evaluation.City != nil:
			city, exists := cityByID(s, g.TargetCityID)
			if !exists || city.OwnerID != actor {
				// A retained reinforcement target can cease to be our city.
				// Release this offer; never move to its replacement by position.
				return o, nil, nil
			}
			if city.TileID == u.TileID {
				return o, nil, errNativeBatchChildOrder
			}
			target, exists := tileByID(s, city.TileID)
			if !exists {
				return o, nil, ErrNativeSourceFrameUnavailable
			}
			step, ready, err = nativeSourceObservedArmyApproach(ctx, s, *army, *u, target, r)
		case g.Evaluation.Hut != nil:
			step, ready, err = nativeSourceHutStep(ctx, s, actor, g, army.ID, r)
		case g.Evaluation.Explore != nil:
			target, exists := nativeSourceSettlementPosition(s, g)
			if !exists {
				return o, nil, ErrNativeSourceFrameUnavailable
			}
			if slices.ContainsFunc(s.Fog, func(row FogObservation) bool { return row.PlayerID == actor && row.TileID == target.ID }) {
				return o, nil, nil
			}
			if s.Topology == nil {
				return o, nil, ErrNativeSourceFrameUnavailable
			}
			step, ready, err = nativeSourceExploreStep(ctx, s, actor, g, army.ID, r)
		default:
			return o, nil, ErrNativeSourceFrameUnavailable
		}
		if err != nil || !ready {
			return o, nil, err
		}
		if !MovementSight(s, actor, true)[step.ID] {
			return o, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		if step.Ruin != nil {
			return o, nil, errNativeBatchChildOrder
		}
		return o, &NativeSourceMatchingTask{TaskID: t.ID, GoalID: t.GoalID, GoalTypeID: g.TypeID, OrderID: "ORDER_MOVE", UnitID: u.ID, NextTileID: step.ID}, nil
	}
	return o, nil, ErrNativeSourceFrameUnavailable
}

func nativeSourceBatchProposalMatches(cmd *Command, task *NativeSourceMatchingTask, ref *NativeSourceCallbackReference) bool {
	if cmd == nil || ref == nil || task == nil || cmd.ActorPlayerID != ref.Actor || cmd.Type != CommandMoveUnit || task.OrderID != "ORDER_MOVE" || cmd.ID != NativeSourceMatchingCommandID(task.TaskID, *ref) {
		return false
	}
	var p moveUnitPayload
	return decodePhysicalOrderObject(cmd.Payload, map[string]any{"unit_id": &p.UnitID, "path": &p.Path}) == nil && p.UnitID == task.UnitID && slices.Equal(p.Path, []string{task.NextTileID})
}
