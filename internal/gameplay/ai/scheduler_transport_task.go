package ai

import (
	"context"
	"fmt"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// SchedulerTransportAction is the single unconfirmed ordinary body, tied to the
// pending transport-tail task. The next viewer frame must prove its effect;
// queued acceptance is not Board/Move/Unload success.
type SchedulerTransportAction struct {
	TaskID   string `json:"task_id"`
	Command  string `json:"command"`
	TileID   string `json:"tile_id"`
	Revision int64  `json:"revision"`
	Turn     int    `json:"turn"`
}

func recruitSchedulerCoastalTransport(ctx context.Context, in ControllerInput, r *SchedulerRuntime, frame *schedulerTaskFrame, g OriginalGoalPolicy, agentID string, move OwnedGoalMovementDecision, outcome *retail.ExecutionOutcome) error {
	if r.Transport != nil || g.NoTransport || g.RallyFirst || len(r.Body.AgentIDs) != 1 || r.Schedule.Pending.Needed.Transport != 0 || move.Status != retail.TaskFailed || len(move.Path) != 0 {
		return nil
	}
	used := make(map[string]bool)
	for _, c := range r.Schedule.Allocation.Committed {
		used[c.AgentID] = true
	}
	// recruitScheduleTransport reprices all transport squads for this goal.
	// Keep the bounded slice disjoint from existing ordinary transport matches.
	available := make(map[string]bool)
	for _, squad := range r.Schedule.Input.Squads {
		for _, a := range squad.Agents {
			if a.Class&retail.ClassTransport == 0 {
				continue
			}
			for _, bid := range r.Schedule.Input.Bids {
				if bid.GoalID == r.Body.GoalID && bid.AgentID == a.ID && bid.Value != retail.BadUtility {
					return nil
				}
			}
			available[a.ID] = len(squad.Agents) == 1 && a.Executable && !a.Dead && !used[a.ID]
		}
	}
	planner, err := prepareSchedulerTransportPlanner(ctx, in, frame.route)
	if err != nil {
		return err
	}
	plan, err := planner.choose(ctx, r.Body.TaskID, r.Body.GoalID, agentID, r.Body.TargetTileID, func(id string) bool { return available[id] })
	if err != nil || plan == nil {
		return err
	}
	r.Transport = plan
	needed := r.Schedule.Pending.Needed
	needed.Transport = 1
	outcome.Status = retail.TaskNeedsTransport
	outcome.Needed = &needed
	outcome.TransportBids = []retail.AllocationBid{{GoalID: plan.GoalID, AgentID: plan.Reservation.TargetAgentID, Value: plan.CarrierBid}}
	return nil
}

func schedulerTransportPending(r SchedulerRuntime) bool {
	if r.Transport == nil || r.Schedule.Pending == nil {
		return false
	}
	p, task := r.Transport, r.Schedule.Pending
	return task.GoalID == p.GoalID && task.SquadID == "squad:"+p.Reservation.TargetAgentID && slices.Equal(task.AgentIDs, []string{p.Reservation.RequestAgentID, p.Reservation.TargetAgentID})
}

func advanceSchedulerCoastalTransport(ctx context.Context, in ControllerInput, r *SchedulerRuntime, frame *schedulerTaskFrame) (*Candidate, retail.TaskStatus, bool, error) {
	if !schedulerTransportPending(*r) {
		return nil, retail.TaskFailed, false, fmt.Errorf("transport has no retained pending commitments")
	}
	if in.Projection.PlanningStatus == visibility.PlanningStatusQueued || in.Projection.PlanningStatus == visibility.PlanningStatusClosed {
		return nil, retail.TaskInProgress, true, nil
	}
	plan, issued := r.Transport, r.TransportAction
	if issued != nil && in.Projection.Revision <= issued.Revision {
		return nil, retail.TaskInProgress, true, nil
	}
	assignment := plan.Reservation.Assignments[0]
	u, ship := frame.own[assignment.UnitID], frame.own[assignment.TransportID]
	deckID := plan.Reservation.TargetAgentID
	deck := frame.agents[deckID]
	cohort, _ := schedulerCohort(r, deckID)
	failed := func() (*Candidate, retail.TaskStatus, bool, error) {
		r.TransportAction = nil
		return nil, retail.TaskFailed, false, nil
	}
	if u.ID == "" || ship.ID == "" || u.InSpace || ship.InSpace || ship.TransportID != "" || u.ArmyID != "" || !slices.Equal(deck.UnitIDs, cohort.UnitIDs) {
		return failed()
	}
	issue := func(command *Candidate, physicalEndpoint string) (*Candidate, retail.TaskStatus, bool, error) {
		r.TransportAction = &SchedulerTransportAction{TaskID: r.Body.TaskID, Command: command.Type, TileID: physicalEndpoint, Revision: in.Projection.Revision, Turn: in.Projection.Turn}
		return command, retail.TaskInProgress, false, nil
	}
	if issued == nil {
		if u.TileID != plan.OriginTileID || u.TransportID != "" || ship.TileID != plan.Reservation.TargetTileID || len(deck.CargoIDs) != 0 {
			return failed()
		}
		for _, ad := range in.Projection.LegalActions {
			if ad.Command != engine.CommandEmbark || ad.EntityID != u.ID || ad.TargetID != ship.ID {
				continue
			}
			req, exact := schedulerBoardManifest(ad)
			if exact && req.UnitID == u.ID && req.ArmyID == "" {
				return issue(&Candidate{Type: ad.Command, EntityID: ad.EntityID, TargetID: ad.TargetID, Payload: slices.Clone(ad.Payload)}, ship.TileID)
			}
		}
		return failed()
	}
	if issued.Command == engine.CommandDisembark {
		if u.TileID != plan.ShoreTileID || u.TransportID != "" || ship.TileID != plan.ApproachTileID || len(deck.CargoIDs) != 0 {
			return failed()
		}
		r.TransportAction = nil
		// Landing is progress, not becoming a city. Both participants have
		// spent their source execution slot; ordinary matching can now resume.
		return nil, retail.TaskInProgress, false, nil
	}
	if ship.TileID != issued.TileID || u.TransportID != ship.ID || !slices.Equal(deck.CargoIDs, []string{u.ID}) {
		return failed()
	}
	planner, err := prepareSchedulerTransportPlanner(ctx, in, frame.route)
	if err != nil {
		return nil, retail.TaskFailed, false, err
	}
	water, atSea := planner.coast(ship.TileID, false)
	approach, shoreWater := planner.coast(plan.ApproachTileID, false)
	_, onLand := planner.coast(plan.ShoreTileID, true)
	if !atSea || !shoreWater || !onLand || water.ID != approach.ID {
		return failed()
	}
	awaitRefresh := func() (*Candidate, retail.TaskStatus, bool, error) {
		if in.Projection.Turn == issued.Turn {
			return nil, retail.TaskInProgress, true, nil
		}
		return failed()
	}
	if ship.TileID != plan.ApproachTileID {
		move, err := frame.route.Plan(ctx, deckID, plan.ApproachTileID, nil)
		if err != nil {
			return nil, retail.TaskFailed, false, err
		}
		if move.Known && move.Status == retail.TaskAlreadyMoved && len(move.Path) > 0 {
			return awaitRefresh()
		}
		if move.Command == nil {
			return failed()
		}
		for _, step := range move.Path {
			if c, known := planner.coast(step, false); !known || c.ID != water.ID {
				return failed()
			}
		}
		return issue(move.Command, move.Command.TargetID)
	}
	for _, ad := range in.Projection.LegalActions {
		if ad.Command != engine.CommandDisembark || ad.EntityID != u.ID || ad.TargetID != plan.ShoreTileID {
			continue
		}
		var req struct {
			UnitID string `json:"unit_id"`
			TileID string `json:"tile_id"`
		}
		if err := decodeStrictControllerJSON(ad.Payload, &req); err != nil || req.UnitID != u.ID || req.TileID != plan.ShoreTileID {
			return nil, retail.TaskFailed, false, fmt.Errorf("ordinary unload advertisement substituted")
		}
		return issue(&Candidate{Type: ad.Command, EntityID: ad.EntityID, TargetID: ad.TargetID, Payload: slices.Clone(ad.Payload)}, plan.ShoreTileID)
	}
	return awaitRefresh()
}
