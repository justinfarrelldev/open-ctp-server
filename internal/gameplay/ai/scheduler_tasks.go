package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type schedulerTaskFrame struct {
	own    map[string]visibility.UnitProjection
	agents map[string]OwnedArmyAgent
	route  *OwnedGoalMovementPlanner
	tester *OwnedOrderTester
}

func prepareSchedulerTaskFrame(ctx context.Context, in ControllerInput) (*schedulerTaskFrame, error) {
	observed, err := ObserveOwnedArmies(ctx, in.Projection)
	if err != nil {
		return nil, err
	}
	frame := &schedulerTaskFrame{own: make(map[string]visibility.UnitProjection), agents: make(map[string]OwnedArmyAgent, len(observed.Agents))}
	for _, u := range in.Projection.Units {
		if u.OwnerID == in.Projection.ViewerPlayerID {
			frame.own[u.ID] = u
		}
	}
	for _, a := range observed.Agents {
		frame.agents[a.Agent.ID] = a
	}
	frame.route, err = NewOwnedGoalMovementPlanner(ctx, in)
	if err != nil {
		return nil, err
	}
	frame.tester, err = NewOwnedOrderTester(ctx, in)
	if err != nil {
		return nil, err
	}
	return frame, nil
}

type SchedulerTaskMove struct {
	Revision     int64    `json:"revision"`
	AgentID      string   `json:"agent_id"`
	PrefixTileID string   `json:"prefix_tile_id"`
	UnitIDs      []string `json:"unit_ids"`
}
type SchedulerTaskBody struct {
	Rejections     *SchedulerFoundingRejections `json:"rejections,omitempty"`
	CommandID      string                       `json:"command_id,omitempty"`
	IssuedSequence int64                        `json:"issued_sequence,omitempty"`
	TaskID         string                       `json:"task_id"`
	GoalID         string                       `json:"goal_id"`
	TargetTileID   string                       `json:"target_tile_id"`
	CityID         string                       `json:"city_id"`
	AgentIDs       []string                     `json:"agent_ids"`
	Attempted      []string                     `json:"attempted,omitempty"`
	Index          int                          `json:"index"`
	SettlerID      string                       `json:"settler_id,omitempty"`
	IssuedRevision int64                        `json:"issued_revision"`
	Move           *SchedulerTaskMove           `json:"move,omitempty"`
	Rally          *OwnedRallyPass              `json:"rally,omitempty"`
}

func validateSchedulerTaskBody(ctx context.Context, in ControllerInput, r SchedulerRuntime, b SchedulerTaskBody) error {
	task := r.Schedule.Pending
	if task == nil || b.TaskID != task.ID || b.GoalID != task.GoalID || !reflect.DeepEqual(task.AgentIDs, b.AgentIDs) || !ownObservationID(b.TargetTileID) || !ownObservationID(b.CityID) || b.Index < 0 || b.Index > len(b.AgentIDs) || b.IssuedRevision < 0 || b.IssuedRevision > in.Projection.Revision {
		return fmt.Errorf("scheduler body lost native task/target/cohort")
	}
	if b.CityID != schedulerTaskCityID(task.ID) {
		return fmt.Errorf("scheduler city body identity rebound")
	}
	attempted := map[string]bool{}
	for _, id := range b.Attempted {
		found := false
		for _, agent := range b.AgentIDs {
			found = found || agent == id
		}
		if !found || attempted[id] {
			return fmt.Errorf("scheduler execution attempt lost source actor")
		}
		attempted[id] = true
	}
	targetFound := false
	for _, t := range r.Targets {
		if t.GoalID == b.GoalID && t.TileID == b.TargetTileID {
			targetFound = true
		}
	}
	if !targetFound {
		return fmt.Errorf("scheduler body target rebound")
	}
	if b.SettlerID != "" {
		if err := validateSchedulerFoundingRejections(in, b); err != nil {
			return err
		}
		if b.CommandID != schedulerFoundingCommandID(b.TaskID) || b.IssuedSequence < 0 || b.IssuedSequence > in.EventSequence || b.Index >= len(b.AgentIDs) || !attempted[b.AgentIDs[b.Index]] {
			return fmt.Errorf("founding issued body token/cohort rebound")
		}
		found := false
		for _, cohort := range r.Cohorts {
			if cohort.ID == b.AgentIDs[b.Index] && len(cohort.UnitIDs) == 1 && cohort.UnitIDs[0] == b.SettlerID {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("founding consumed member lost immutable source cohort")
		}
	} else if b.CommandID != "" || b.IssuedSequence != 0 || b.Rejections != nil {
		return fmt.Errorf("unissued founding body gained command evidence")
	}
	if b.Move != nil {
		m := b.Move
		if b.Index == len(b.AgentIDs) || !attempted[m.AgentID] || m.AgentID != b.AgentIDs[b.Index] || m.Revision < r.CreatedRevision || m.Revision > in.Projection.Revision || !ownObservationID(m.PrefixTileID) || len(m.UnitIDs) == 0 || len(m.UnitIDs) > 12 {
			return fmt.Errorf("invalid scheduler physical movement proof")
		}
		for _, c := range r.Cohorts {
			if c.ID == m.AgentID && !reflect.DeepEqual(c.UnitIDs, m.UnitIDs) {
				return fmt.Errorf("scheduler movement cohort rebound")
			}
		}
	}
	if b.Rally != nil {
		if b.Rally.TaskID != b.TaskID {
			return fmt.Errorf("scheduler rally lost task identity")
		}
		if err := validateOwnedRallyPass(ctx, in, *b.Rally); err != nil {
			return err
		}
	}
	return ctx.Err()
}
func beginSchedulerTask(ctx context.Context, in ControllerInput, p *SettlementRuntimePolicy, r SchedulerRuntime, task retail.ExecutionTask) (SchedulerTaskBody, error) {
	b := SchedulerTaskBody{TaskID: task.ID, GoalID: task.GoalID, AgentIDs: append([]string(nil), task.AgentIDs...), CityID: schedulerTaskCityID(task.ID)}
	for _, target := range r.Targets {
		if target.GoalID == task.GoalID {
			b.TargetTileID = target.TileID
		}
	}
	return b, validateSchedulerTaskBody(ctx, in, r, b)
}
func rGrid(in ControllerInput) retail.AnalysisGridConfig {
	w := in.Projection.World
	return retail.AnalysisGridConfig{Width: w.Width, Height: w.Height, Resolution: 1, WrapX: w.WrapX, WrapY: w.WrapY}
}
func schedulerCohort(r *SchedulerRuntime, id string) (OwnedRallyPassSlot, bool) {
	for _, c := range r.Cohorts {
		if c.ID == id {
			return c, true
		}
	}
	return OwnedRallyPassSlot{}, false
}
func schedulerTargetGoal(p *SettlementRuntimePolicy, r *SchedulerRuntime, id string) (OriginalGoalPolicy, bool) {
	for _, g := range r.Goals.Live {
		if g.ID == id {
			return p.goals.Goal(g.DefinitionID)
		}
	}
	return OriginalGoalPolicy{}, false
}

// advanceSchedulerTask never accepts caller statuses. Current physical OWN
// membership/position and exact advertised ordinary body are the proof boundary.
func advanceSchedulerTask(ctx context.Context, in ControllerInput, p *SettlementRuntimePolicy, r *SchedulerRuntime, frame *schedulerTaskFrame) (*Candidate, *retail.ExecutionOutcome, bool, error) {
	b := r.Body
	task := r.Schedule.Pending
	g, found := schedulerTargetGoal(p, r, b.GoalID)
	if !found {
		return nil, nil, false, fmt.Errorf("scheduler body definition disappeared")
	}
	outcome := func(status retail.TaskStatus) *retail.ExecutionOutcome {
		out := &retail.ExecutionOutcome{TaskID: task.ID, Status: status, RemoveGoal: status == retail.TaskComplete && g.RemoveWhenComplete}
		for _, id := range b.AgentIDs {
			executable := false
			for _, squad := range r.Schedule.Input.Squads {
				for _, agent := range squad.Agents {
					if agent.ID == id {
						executable = agent.Executable
					}
				}
			}
			if _, alive := frame.agents[id]; !alive {
				executable = false
			}
			for _, attempted := range b.Attempted {
				if attempted == id {
					executable = false
				}
			}
			if status == retail.TaskAlreadyMoved {
				executable = false
			}
			if b.Rally != nil {
				for _, slot := range b.Rally.Slots {
					if slot.ID == id && slot.Disabled {
						executable = false
					}
				}
			}
			out.Agents = append(out.Agents, retail.AgentExecution{AgentID: id, Executable: executable})
		}
		return out
	}
	if schedulerTransportPending(*r) && (r.TransportAction != nil || task.CanExecute && task.Satisfied) {
		spent := r.TransportAction != nil
		command, status, waiting, err := advanceSchedulerCoastalTransport(ctx, in, r, frame)
		if err != nil || waiting {
			return nil, nil, false, err
		}
		if spent || command != nil {
			for _, id := range b.AgentIDs {
				b.Attempted = appendSchedulerAttempt(b.Attempted, id)
			}
		}
		if command != nil {
			return command, nil, true, nil
		}
		return nil, outcome(status), true, nil
	}
	own := frame.own
	if b.SettlerID != "" {
		if in.Projection.Revision <= b.IssuedRevision {
			return nil, nil, false, nil
		}
		proved, err := provedSchedulerFounding(ctx, in, *r)
		if err != nil {
			return nil, nil, false, err
		}
		if b.Rejections.Failure != nil && proved {
			return nil, nil, false, fmt.Errorf("contradictory actual founding success/rejection")
		}
		if !proved {
			h := b.Rejections
			if h.Failure != nil && !h.Draining && h.Cursor == (RejectionHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}) {
				return nil, outcome(retail.TaskFailed), true, nil
			}
			return nil, nil, false, nil
		}
		if _, alive := own[b.SettlerID]; alive {
			return nil, nil, false, fmt.Errorf("consumed founding member is still owned")
		}

		for _, city := range in.Projection.Cities {
			if city.ID == b.CityID && city.OwnerID == in.Projection.ViewerPlayerID && !city.Stale && city.Observed == in.Projection.Turn && city.TileID == b.TargetTileID {
				if _, alive := own[b.SettlerID]; !alive {
					return nil, outcome(retail.TaskComplete), true, nil
				}
			}
		}
		// Exact successful body followed by current owner loss is a real invalidated
		// objective, not a queued-success guess or permission to resurrect its unit.
		return nil, outcome(retail.TaskFailed), true, nil
	}
	if !task.CanExecute {
		return nil, outcome(retail.TaskAlreadyMoved), true, nil
	}
	if !task.Satisfied && !task.Incremental {
		return nil, outcome(retail.TaskInProgress), true, nil
	}
	if g.RallyFirst {
		if b.Rally == nil {
			needed := retail.GoalStrengthObservation{Strength: task.Needed, Known: true}
			flags := make(map[string]bool)
			for _, s := range r.Schedule.Input.Squads {
				for _, a := range s.Agents {
					flags[a.ID] = a.Executable
				}
			}
			selected := make(map[string]bool)
			for _, id := range task.AgentIDs {
				selected[id] = flags[id]
			}
			pass, err := BeginOwnedRallyPassWithExecution(ctx, in, task.ID, task.AgentIDs, b.TargetTileID, needed, selected)
			if err != nil {
				return nil, nil, false, err
			}
			b.Rally = pass
		}
		rally, err := NextOwnedRallyPassCommand(ctx, in, *b.Rally, nil)
		if err != nil {
			return nil, nil, false, err
		}
		if !rally.Known {
			return nil, nil, false, nil
		}
		b.Rally = rally.Next
		if rally.Command != nil {
			return rally.Command, nil, true, nil
		}
		if !rally.ReadyForGoal {
			return nil, outcome(rally.Status), true, nil
		}
	}
	if b.Move != nil {
		m := b.Move
		if in.Projection.Revision <= m.Revision {
			return nil, nil, false, nil
		}
		for _, id := range m.UnitIDs {
			u, alive := own[id]
			if !alive {
				return nil, outcome(retail.TaskFailed), true, nil
			}
			if u.TileID != m.PrefixTileID || u.TransportID != "" {
				return nil, nil, false, nil
			}
			if "unit:"+u.ID != m.AgentID && "army:"+u.ArmyID != m.AgentID {
				return nil, outcome(retail.TaskFailed), true, nil
			}
		}
		b.Move = nil
		if m.PrefixTileID != b.TargetTileID {
			b.Index++
			if b.Index == len(b.AgentIDs) {
				return nil, outcome(retail.TaskInProgress), true, nil
			}
		}
	}
	if b.Index == len(b.AgentIDs) {
		return nil, outcome(retail.TaskInProgress), true, nil
	}
	agentID := b.AgentIDs[b.Index]
	cohort, known := schedulerCohort(r, agentID)
	if !known {
		return nil, nil, false, fmt.Errorf("scheduler lost original actor slot")
	}
	value, alive := frame.agents[agentID]
	var agent *OwnedArmyAgent
	if alive {
		agent = &value
	}
	if agent == nil {
		return nil, outcome(retail.TaskFailed), true, nil
	}
	if !reflect.DeepEqual(agent.UnitIDs, cohort.UnitIDs) {
		return nil, outcome(retail.TaskFailed), true, nil
	}
	if agent.TileID == b.TargetTileID {
		quotes, err := visibility.QuoteSettlementSites(ctx, in.Projection, []string{b.TargetTileID})
		if err != nil {
			return nil, nil, false, err
		}
		if !quotes[0].Known {
			return nil, nil, false, nil
		}
		if !quotes[0].Available {
			return nil, outcome(retail.TaskComplete), true, nil
		}
		if agent.Kind != "unit" || len(agent.UnitIDs) != 1 {
			return nil, nil, false, nil
		}
		result, err := frame.tester.TestObserved(ctx, agentID, g.Order.ID, retail.OrderArmy, b.TargetTileID)
		if err != nil {
			return nil, nil, false, err
		}
		if !result.AllTopLevelReady.Known {
			return nil, nil, false, nil
		}
		if !result.AllTopLevelReady.Value {
			return nil, outcome(retail.TaskAlreadyMoved), true, nil
		}
		for _, ad := range in.Projection.LegalActions {
			if ad.Command != engine.CommandFoundCity || ad.EntityID != agent.EntityID || ad.TargetID != b.TargetTileID {
				continue
			}
			var payload engine.FoundCityPayload
			if err := decodeStrictControllerJSON(ad.Payload, &payload); err != nil {
				return nil, nil, false, err
			}
			if payload.UnitID != agent.EntityID || payload.CityID == "" {
				return nil, nil, false, fmt.Errorf("ordinary found-city advertisement substituted")
			}
			payload.CityID = b.CityID
			raw, err := json.Marshal(payload)
			if err != nil {
				return nil, nil, false, err
			}
			if in.Projection.Rules.FoundingHistoryVersion != rules.OriginalFoundingHistoryVersion {
				return nil, nil, false, nil
			}
			memory, err := SettlementHistoryFromWork(ctx, in)
			if err != nil {
				return nil, nil, false, err
			}
			if memory == nil || memory.FoundingVersion != rules.OriginalFoundingHistoryVersion {
				return nil, nil, false, nil
			}
			b.Attempted = appendSchedulerAttempt(b.Attempted, agentID)
			b.CommandID = schedulerFoundingCommandID(b.TaskID)
			b.IssuedSequence = in.EventSequence
			b.SettlerID = agent.EntityID
			b.IssuedRevision = in.Projection.Revision
			b.Rejections = &SchedulerFoundingRejections{Version: SchedulerFoundingRejectionVersion, Baseline: in.EventSequence, Cursor: RejectionHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}, ThroughSequence: in.EventSequence, LastRevision: in.Projection.Revision, LastTurn: in.Projection.Turn}
			return &Candidate{Type: engine.CommandFoundCity, EntityID: agent.EntityID, TargetID: b.TargetTileID, Payload: raw}, nil, true, nil
		}
		return nil, nil, false, nil
	}
	move, err := frame.route.Plan(ctx, agentID, b.TargetTileID, nil)
	if err != nil {
		return nil, nil, false, err
	}
	if !move.Known {
		return nil, nil, false, nil
	}
	if move.Command == nil {
		resolved := outcome(move.Status)
		if err := recruitSchedulerCoastalTransport(ctx, in, r, frame, g, agentID, move, resolved); err != nil {
			return nil, nil, false, err
		}
		return nil, resolved, true, nil
	}
	b.Attempted = appendSchedulerAttempt(b.Attempted, agentID)
	b.Move = &SchedulerTaskMove{Revision: in.Projection.Revision, AgentID: agentID, PrefixTileID: move.Command.TargetID, UnitIDs: append([]string(nil), cohort.UnitIDs...)}
	return move.Command, nil, true, nil
}

func appendSchedulerAttempt(attempts []string, id string) []string {
	for _, old := range attempts {
		if old == id {
			return attempts
		}
	}
	return append(attempts, id)
}

func schedulerTaskCityID(taskID string) string {
	return "source-city-" + strings.TrimPrefix(taskID, "retail-task-")
}
