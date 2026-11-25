package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"slices"
)

const fieldRallyDecision = "observer-field-rally"

func nativeSourceFieldGoal(g NativeSourceGoal) bool {
	return g.TypeID == "GOAL_CHOKEPOINT" && g.TargetCityID == "" && g.Evaluation != nil && g.Evaluation.Unavailable == fieldRallyDecision
}

// Execute_Task returns IN_PROGRESS without issuing orders until a
// nonincremental force is satisfied. This keeps its commitment available to
// the next squad bid, unlike rolling back an actual FAILED path attempt.
func nextNativeSourceFieldTask(ctx context.Context, s *retail.Schedule) (*retail.Schedule, *retail.ExecutionTask, error) {
	for {
		n, t, err := s.Next(ctx)
		if err != nil || t == nil || nativeSourceTaskCanAct(t) {
			return n, t, err
		}
		if t.Complete {
			return nil, nil, ErrNativeSourceFrameUnavailable
		}
		status := retail.TaskInProgress
		if !t.CanExecute {
			status = retail.TaskAlreadyMoved
		}
		s, err = n.Resolve(ctx, retail.ExecutionOutcome{TaskID: t.ID, Status: status})
		if err != nil {
			return nil, nil, err
		}
	}
}

// Final field allocation uses remaining idle detachments only. The observer
// policy assembles up to two singleton land squads for a disclosed chokepoint;
// it does not read enemy strength or manufacture a combat order.
func nativeSourceRallyOffer(ctx context.Context, s State, actor string, w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference, r *rules.RuntimeRules) (*NativeSourceMatchingTask, error) {
	if w == nil || w.Coastal != nil || len(w.Squads) == 0 || w.CommittedAgents != 0 || len(w.Matches) != 0 || w.Matching != nil && (!w.Matching.NoMatch || w.Matching.Callback != ref) || !strategicCargoFrame(ref) {
		return nil, nil
	}
	cycles, err := nativeSourceMatchingCycles(r)
	if err != nil || ref.MatchCycle != cycles-1 {
		return nil, err
	}
	p, ok := playerByIDValue(s, actor)
	if !ok || p.Controller != ControllerAI || p.NativeIndex == nil {
		return nil, nil
	}
	goals := s.NativeSourceTurn.Scheduler.Slots[*p.NativeIndex].Goals
	if !slices.ContainsFunc(goals, nativeSourceFieldGoal) {
		return nil, nil
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return nil, err
	}
	policies, err := goalpolicy.CompileOriginalGoalPolicies(ctx, program, goalpolicy.OrderPin{ContentHash: s.Rules.ContentHash, OrderSchemaVersion: r.OrderSchemaVersion, OrderSourceSHA256: r.OrderSourceSHA256, Orders: r.Orders})
	if err != nil {
		return nil, err
	}
	policy, ok := policies.Goal("GOAL_CHOKEPOINT")
	if !ok || !policy.RallyFirst || policy.Order.ID != "ORDER_MOVE" {
		return nil, ErrNativeSourceFrameUnavailable
	}
	cursor, err := nativeParticipantCursorFor(s, actor, r)
	if err != nil {
		return nil, err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return nil, err
	}
	budgets, err := strategy.Goals()
	if err != nil {
		return nil, err
	}
	cities, err := SourceActorCityRoster(s, actor)
	if err != nil {
		return nil, err
	}
	in := retail.AllocationInput{Cities: len(cities), Budgets: budgets, Squads: w.Squads}
	visible := MovementSight(s, actor, false)
	targets := map[string]Tile{}
	agents := map[string]Unit{}
	fresh := map[string]bool{}
	for _, g := range goals {
		if !nativeSourceFieldGoal(g) {
			continue
		}
		dest, ok := nativeSourceSettlementPosition(s, g)
		if !ok || !visible[dest.ID] || dest.OwnerID != actor {
			continue
		}
		id := nativeSourceGoalAllocationID(g)
		offers := 0
		var first, second float64
		for _, sq := range w.Squads {
			if !nativeSourceSettlementAgentCanBid(sq, policy.RequiredClass) {
				continue
			}
			a, ok := armyByID(&s, sq.ID)
			if !ok || len(a.UnitIDs) != 1 || !nativeArmyOrdersKnownEmpty(*a) {
				continue
			}
			u, ok := unitByID(s, a.UnitIDs[0])
			if !ok || u.OwnerID != actor || u.Domain != DomainLand || u.CargoCapacity != 0 || u.MaxFuel != 0 || u.InSpace || u.TransportID != "" || u.NativeMovement == nil || u.NativeMovement.Current <= 0 {
				continue
			}
			origin, ok := tileByID(s, u.TileID)
			if !ok {
				continue
			}
			if origin.ID != dest.ID {
				_, ready, err := nativeSourceObservedArmyApproach(ctx, s, *a, *u, dest, r)
				if err != nil {
					return nil, err
				}
				if !ready {
					continue
				}
			}
			if !fresh[a.ID] {
				strength, err := nativeSourceArmyRawStrength(ctx, s, actor, a.ID, r)
				if err != nil {
					return nil, err
				}
				strength.Agents = 1
				in.FreshStrengths = append(in.FreshStrengths, retail.AllocationStrength{AgentID: a.ID, Strength: strength})
				fresh[a.ID] = true
			}
			for _, entry := range in.FreshStrengths {
				if entry.AgentID != a.ID {
					continue
				}
				d := entry.Strength.Defense
				if d > first {
					second, first = first, d
				} else if d > second {
					second = d
				}
				break
			}
			agents[a.ID] = *u
			offers++
			in.Bids = append(in.Bids, retail.AllocationBid{GoalID: id, AgentID: a.ID, Value: retail.Utility(1000 - s.TileDistance(origin, dest))})
		}
		if offers > 0 {
			for _, b := range budgets {
				if b.GoalID == g.TypeID {
					in.Goals = append(in.Goals, retail.AllocationGoal{ID: id, TypeID: g.TypeID, Sequence: g.Sequence, TypeOrder: policy.Ordinal, Priority: retail.Utility(b.Priority), RequiredClass: policy.RequiredClass, Needed: retail.Strength{Agents: int64(min(offers, 2)), Defense: first + second}})
					targets[id] = dest
					break
				}
			}
		}
	}
	if len(in.Goals) == 0 {
		return nil, nil
	}
	sched, err := retail.NewSchedule(ctx, nativeSourceMatchingIdentity(s, actor, ref), in)
	if err != nil {
		return nil, err
	}
	for {
		next, t, err := nextNativeSourceFieldTask(ctx, sched)
		if err != nil || t == nil {
			return nil, err
		}
		action, err := nativeSourceRallyStep(ctx, s, r, agents, t.AgentIDs, targets[t.GoalID])
		if err != nil {
			return nil, err
		}
		if action != nil {
			return &NativeSourceMatchingTask{TaskID: t.ID, GoalID: t.GoalID, GoalTypeID: policy.ID, OrderID: "ORDER_MOVE", UnitID: action.UnitID, NextTileID: action.TileID, SupportAction: action}, nil
		}
		sched, err = next.Resolve(ctx, retail.ExecutionOutcome{TaskID: t.ID, Status: retail.TaskFailed})
		if err != nil {
			return nil, err
		}
	}
}
func nativeSourceRallyStep(ctx context.Context, s State, r *rules.RuntimeRules, units map[string]Unit, committed []string, dest Tile) (*NativeStrategicOpportunity, error) {
	if s.Topology == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	grid := retail.AnalysisGridConfig{Width: s.Topology.Width, Height: s.Topology.Height, Resolution: 1, WrapX: s.Topology.WrapX(), WrapY: s.Topology.WrapY()}
	var agents []retail.RallyAgent
	for _, id := range committed {
		u := units[id]
		pos, ok := tileByID(s, u.TileID)
		if !ok {
			return nil, ErrNativeSourceFrameUnavailable
		}
		agents = append(agents, retail.RallyAgent{ID: id, Units: 1, Position: retail.RallyPosition{Known: true, X: pos.X, Y: pos.Y}, PositionFilled: retail.RallyDecision{Known: true, Value: false, Estimated: true}})
	}
	assessment, err := retail.AssessRallyCompletion(ctx, grid, agents)
	if err != nil {
		return nil, err
	}
	for _, a := range agents {
		u := units[a.ID]
		army, exists := armyByID(&s, a.ID)
		if !exists {
			return nil, ErrNativeSourceFrameUnavailable
		}
		target := dest
		partnerID := ""
		if !assessment.Complete.Value {
			partner, err := retail.SelectRallyPartner(ctx, grid, agents, a.ID)
			if err != nil {
				return nil, err
			}
			if partner.Known && partner.AgentID != "" {
				other := units[partner.AgentID]
				if other.TileID != u.TileID {
					target, _ = tileByID(s, other.TileID)
					partnerID = other.ID
				}
			}
		}
		if target.ID == u.TileID {
			continue
		}
		step, ready, err := nativeSourceObservedArmyApproach(ctx, s, *army, u, target, r)
		if err != nil {
			return nil, err
		}
		if ready {
			return &NativeStrategicOpportunity{CommandMoveUnit, u.ID, partnerID, step.ID}, nil
		}
	}
	return nil, nil
}
