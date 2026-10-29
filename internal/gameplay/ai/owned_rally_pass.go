package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

const OwnedRallyPassVersion = "ctp2-observed-rally-pass-v1"
const OwnedRallyExecutionVersion = "ctp2-source-rally-execution-v1"

type OwnedRallyPassSlot struct {
	ID       string   `json:"id"`       // immutable logical source slot
	AgentID  string   `json:"agent_id"` // actual physical alias, changed only by proved grouping
	UnitIDs  []string `json:"unit_ids"`
	Absorbed bool     `json:"absorbed,omitempty"`
	Disabled bool     `json:"disabled,omitempty"`
}
type OwnedRallyPassMove struct {
	ActionID     string             `json:"action_id"`
	Revision     int64              `json:"revision"`
	UnitIDs      []string           `json:"unit_ids"`
	TargetTileID string             `json:"target_tile_id"` // affordable ordinary prefix endpoint
	Garrison     *OwnedCityGarrison `json:"garrison,omitempty"`
}
type OwnedRallyPassMerge struct {
	Action retail.RallyAction `json:"action"`
	Group  OwnedRallyGroup    `json:"group"`
}
type OwnedRallyPassAttempt struct {
	Action   retail.RallyAction `json:"action"`
	Revision int64              `json:"revision"`
}
type OwnedRallyPass struct {
	Schema           string                         `json:"schema"`
	Identity         ControllerIdentity             `json:"identity"`
	Generation       uint64                         `json:"generation"`
	TaskID           string                         `json:"task_id"`
	CreatedRevision  int64                          `json:"created_revision"`
	CreatedTurn      int                            `json:"created_turn"`
	TargetTileID     string                         `json:"target_tile_id"`
	Needed           retail.GoalStrengthObservation `json:"needed"`
	OriginalSlots    []OwnedRallyPassSlot           `json:"original_slots"`
	Slots            []OwnedRallyPassSlot           `json:"slots"`
	Protocol         retail.RallyPassCheckpoint     `json:"protocol"`
	Merges           []OwnedRallyPassMerge          `json:"merges,omitempty"`
	ExecutionVersion string                         `json:"execution_version,omitempty"`
	Attempts         []OwnedRallyPassAttempt        `json:"attempts,omitempty"`
	Group            *OwnedRallyGroup               `json:"group,omitempty"`
	Move             *OwnedRallyPassMove            `json:"move,omitempty"`
}
type OwnedRallyPassDecision struct {
	Next                *OwnedRallyPass
	Command             *Candidate
	Known, ReadyForGoal bool
	Status              retail.TaskStatus
	Garrison            retail.GarrisonDeparture
}

func rallyPassScheduleIdentity(input ControllerInput, p OwnedRallyPass) retail.ScheduleIdentity {
	return retail.ScheduleIdentity{GameID: input.GameID, PlayerID: input.Projection.ViewerPlayerID, Turn: int64(p.CreatedTurn), RulesVersion: input.Version, RulesHash: input.RulesHash, AIHash: input.CatalogHash, Pass: p.Generation}
}
func rallyPassProtocolTask(p OwnedRallyPass) string {
	return p.TaskID + "#" + strconv.FormatUint(p.Generation, 10)
}
func ownedRallyProtocol(ctx context.Context, input ControllerInput, p OwnedRallyPass) (*retail.RallyPass, error) {
	raw, err := json.Marshal(p.Protocol)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return retail.DecodeRallyPass(ctx, raw, hex.EncodeToString(sum[:]), rallyPassScheduleIdentity(input, p), rallyPassProtocolTask(p), p.Protocol.Grid)
}
func cloneRallyGarrison(cache *OwnedCityGarrison) *OwnedCityGarrison {
	if cache == nil {
		return nil
	}
	copy := *cache
	if cache.DefenderBonus != nil {
		bonus := *cache.DefenderBonus
		copy.DefenderBonus = &bonus
	}
	return &copy
}
func cloneOwnedRallyPass(p OwnedRallyPass) (OwnedRallyPass, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return OwnedRallyPass{}, err
	}
	var copy OwnedRallyPass
	err = json.Unmarshal(raw, &copy)
	return copy, err
}
func rallyPassSlotIndex(p *OwnedRallyPass, id string) int {
	for i := range p.Slots {
		if p.Slots[i].ID == id {
			return i
		}
	}
	return -1
}

// The complete own roster proves a physical alias disappeared. It does NOT
// permit rebinding that slot to a new army containing some of its old members.
func ownedRallyPassFrame(ctx context.Context, input ControllerInput, p OwnedRallyPass, byID map[string]OwnedArmyAgent, planner *OwnedRallyPlanner) (retail.RallyPassFrame, error) {
	var ids []string
	seen := make(map[string]bool)
	for _, slot := range p.Slots {
		if err := ctx.Err(); err != nil {
			return retail.RallyPassFrame{}, err
		}
		if slot.Absorbed {
			continue
		}
		agent, alive := byID[slot.AgentID]
		if !alive {
			continue
		}
		if seen[slot.AgentID] {
			return retail.RallyPassFrame{}, fmt.Errorf("rally logical slots alias one physical army")
		}
		seen[slot.AgentID] = true
		partialGroup := p.Group != nil && (slot.AgentID == p.Group.TargetAgentID || slot.AgentID == p.Group.SourceAgentID || slot.AgentID == "army:"+p.Group.TargetArmyID)
		if !partialGroup {
			allowed := make(map[string]bool, len(slot.UnitIDs))
			for _, id := range slot.UnitIDs {
				allowed[id] = true
			}
			for _, id := range agent.UnitIDs {
				if !allowed[id] {
					return retail.RallyPassFrame{}, fmt.Errorf("rally slot acquired unreserved membership")
				}
			}
		}
		ids = append(ids, slot.AgentID)
	}
	eligible, err := planner.Assess(ctx, ids, p.TargetTileID, p.Needed)
	if err != nil {
		return retail.RallyPassFrame{}, err
	}
	observed := make(map[string]retail.RallyAgent, len(eligible.Observation.Agents))
	for _, agent := range eligible.Observation.Agents {
		observed[agent.ID] = agent
	}
	frame := retail.RallyPassFrame{Identity: rallyPassScheduleIdentity(input, p), Revision: input.Projection.Revision, Permission: eligible.Allowed, TooExpensive: eligible.TooExpensive}
	for _, slot := range p.Slots {
		agent, alive := observed[slot.AgentID]
		if slot.Absorbed || !alive {
			agent = retail.RallyAgent{Dead: true}
		}
		agent.ID = slot.ID
		frame.Agents = append(frame.Agents, agent)
	}
	return frame, ctx.Err()
}

// BeginOwnedRallyPass is the source RESET-execution boundary convenience API.
// Within an existing scheduler pass use explicit inherited execution facts.
func BeginOwnedRallyPass(ctx context.Context, input ControllerInput, taskID string, ids []string, targetTileID string, needed retail.GoalStrengthObservation) (*OwnedRallyPass, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	if len(ids) < 1 || len(ids) > retail.MaxRallyPassAgents {
		return nil, fmt.Errorf("source rally commitment bound")
	}
	flags := make(map[string]bool, len(ids))
	for _, id := range ids {
		flags[id] = true
	}
	return BeginOwnedRallyPassWithExecution(ctx, input, taskID, ids, targetTileID, needed, flags)
}
func BeginOwnedRallyPassWithExecution(ctx context.Context, input ControllerInput, taskID string, ids []string, targetTileID string, needed retail.GoalStrengthObservation, executable map[string]bool) (*OwnedRallyPass, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	if !ownObservationID(taskID) || len(taskID) > 192 || !ownObservationID(targetTileID) || len(ids) < 1 || len(ids) > retail.MaxRallyPassAgents {
		return nil, fmt.Errorf("invalid owned rally task/target/roster")
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	work, err := readOwnedRallyPassWork(ctx, input, root)
	if err != nil {
		return nil, err
	}
	if work.Pass != nil || work.Generation == ^uint64(0) {
		return nil, fmt.Errorf("owned rally pass already active/exhausted")
	}
	if len(executable) != len(ids) {
		return nil, fmt.Errorf("source rally execution facts omit/add commitments")
	}
	own, err := ObserveOwnedArmies(ctx, input.Projection)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]OwnedArmyAgent, len(own.Agents))
	for _, agent := range own.Agents {
		byID[agent.Agent.ID] = agent
	}
	p := OwnedRallyPass{Schema: OwnedRallyPassVersion, Identity: input.Identity(), Generation: work.Generation + 1, TaskID: taskID, CreatedRevision: input.Projection.Revision, CreatedTurn: input.Projection.Turn, TargetTileID: targetTileID, Needed: needed}
	p.ExecutionVersion = OwnedRallyExecutionVersion
	seen := make(map[string]bool)
	for _, id := range ids {
		agent, present := byID[id]
		if !present || seen[id] {
			return nil, fmt.Errorf("rally source agent is foreign/missing/duplicate")
		}
		canExecute, known := executable[id]
		if !known {
			return nil, fmt.Errorf("source execution fact is unavailable for commitment")
		}
		seen[id] = true
		slot := OwnedRallyPassSlot{ID: id, AgentID: id, UnitIDs: append([]string(nil), agent.UnitIDs...), Disabled: !canExecute}
		p.OriginalSlots = append(p.OriginalSlots, slot)
		slot.UnitIDs = append([]string(nil), slot.UnitIDs...)
		p.Slots = append(p.Slots, slot)
	}
	planner, err := NewOwnedRallyPlanner(ctx, input.Projection)
	if err != nil {
		return nil, err
	}
	frame, err := ownedRallyPassFrame(ctx, input, p, byID, planner)
	if err != nil {
		return nil, err
	}
	eligible, err := planner.Assess(ctx, ids, targetTileID, needed)
	if err != nil {
		return nil, err
	}
	protocol, err := retail.NewRallyPass(ctx, rallyPassScheduleIdentity(input, p), rallyPassProtocolTask(p), eligible.Observation.Grid, frame)
	if err != nil {
		return nil, err
	}
	p.Protocol = protocol.Checkpoint()
	if err := validateOwnedRallyPass(ctx, input, p); err != nil {
		return nil, err
	}
	return &p, nil
}

func recordRallyAttempt(p *OwnedRallyPass, action retail.RallyAction, revision int64) {
	if p.ExecutionVersion != OwnedRallyExecutionVersion {
		return
	}
	p.Attempts = append(p.Attempts, OwnedRallyPassAttempt{Action: action, Revision: revision})
	p.Slots[rallyPassSlotIndex(p, action.ActorID)].Disabled = true
}

// Terminal task receipts do not require the old unmodified physical roster:
// earlier accepted partial transfers remain real even if a later body fails.
func ownedRallyPassTerminal(next *OwnedRallyPass) (OwnedRallyPassDecision, bool) {
	if !next.Protocol.Done {
		return OwnedRallyPassDecision{}, false
	}
	step := OwnedRallyPassDecision{Next: next, Known: true, ReadyForGoal: next.Protocol.ReadyForGoal, Status: retail.TaskInProgress}
	if next.Protocol.Failed {
		step.Status = retail.TaskFailed
	} else if next.Protocol.ReadyForGoal {
		step.Status = retail.TaskComplete
	}
	return step, true
}

// NextOwnedRallyPassCommand yields source body progress only from canonical
// observations. Original physical refs remain reserved across partial bodies;
// issuance, alias guesses and zero-MP waits never prove actual arrival/merging.
func NextOwnedRallyPassCommand(ctx context.Context, input ControllerInput, saved OwnedRallyPass, garrison *OwnedCityGarrison) (result OwnedRallyPassDecision, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if canceled := ctx.Err(); canceled != nil {
				result = OwnedRallyPassDecision{}
				err = canceled
			}
		}
	}()
	if err = validateOwnedRallyPass(ctx, input, saved); err != nil {
		return
	}
	next, err := cloneOwnedRallyPass(saved)
	if err != nil {
		return result, err
	}
	result.Next = &next
	result.Status = retail.TaskInProgress
	if terminal, done := ownedRallyPassTerminal(&next); done {
		return terminal, nil
	}
	if input.Projection.PlanningStatus == visibility.PlanningStatusQueued || input.Projection.PlanningStatus == visibility.PlanningStatusClosed {
		result.Known = true
		result.Status = retail.TaskAlreadyMoved
		return result, nil
	}
	protocol, err := ownedRallyProtocol(ctx, input, next)
	if err != nil {
		return result, err
	}
	own, err := ObserveOwnedArmies(ctx, input.Projection)
	if err != nil {
		return result, err
	}
	byID := make(map[string]OwnedArmyAgent, len(own.Agents))
	for _, agent := range own.Agents {
		byID[agent.Agent.ID] = agent
	}
	rallyPlanner, err := NewOwnedRallyPlanner(ctx, input.Projection)
	if err != nil {
		return result, err
	}
	var movementPlanner *OwnedGoalMovementPlanner
	for budget := 0; budget < 4*len(next.Slots)+4; budget++ {
		if terminal, done := ownedRallyPassTerminal(&next); done {
			return terminal, nil
		}
		if err := ctx.Err(); err != nil {
			return OwnedRallyPassDecision{}, err
		}
		frame, err := ownedRallyPassFrame(ctx, input, next, byID, rallyPlanner)
		if err != nil {
			return result, err
		}
		if next.Move != nil {
			if input.Projection.Revision <= next.Move.Revision {
				return result, nil
			}
			ownUnits := make(map[string]visibility.UnitProjection)
			for _, u := range input.Projection.Units {
				if u.OwnerID == input.Projection.ViewerPlayerID {
					ownUnits[u.ID] = u
				}
			}
			arrived := true
			actorIndex := rallyPassSlotIndex(&next, next.Protocol.Pending.ActorID)
			expectedAlias := next.Slots[actorIndex].AgentID
			for _, id := range next.Move.UnitIDs {
				u, present := ownUnits[id]
				physical, _, _ := ownAgentKey(u)
				arrived = arrived && present && !u.InSpace && u.TransportID == "" && u.TileID == next.Move.TargetTileID && physical == expectedAlias
			}
			if arrived {
				recordRallyAttempt(&next, *next.Protocol.Pending, input.Projection.Revision)
			}
			protocol, err = protocol.Resolve(ctx, frame, retail.RallyActionOutcome{ActionID: next.Move.ActionID, Success: arrived})
			if err != nil {
				return result, err
			}
			next.Move = nil
			next.Protocol = protocol.Checkpoint()
			continue
		}
		if next.Group != nil {
			body, err := NextOwnedRallyGroupCommand(ctx, input, *next.Group)
			if err != nil {
				return result, err
			}
			result.Known = body.Known
			if !body.Known {
				return result, nil
			}
			if body.Command != nil {
				result.Command = body.Command
				return result, nil
			}
			if body.Status != retail.TaskComplete && body.Status != retail.TaskFailed {
				result.Status = body.Status
				return result, nil
			}
			action := next.Protocol.Pending
			if action == nil {
				return result, fmt.Errorf("nested rally group lost source action")
			}
			if body.Status == retail.TaskComplete {
				target := rallyPassSlotIndex(&next, action.ActorID)
				source := rallyPassSlotIndex(&next, action.OtherID)
				next.Slots[target].AgentID = "army:" + next.Group.TargetArmyID
				next.Slots[target].UnitIDs = append(append([]string(nil), next.Group.TargetUnits...), next.Group.Transfers...)
				if len(next.Group.SourceRemainder) == 0 {
					next.Slots[source].Absorbed = true
				} else {
					next.Slots[source].UnitIDs = append([]string(nil), next.Group.SourceRemainder...)
				}
				if next.ExecutionVersion == OwnedRallyExecutionVersion {
					next.Slots[source].Disabled = true
				}
				next.Merges = append(next.Merges, OwnedRallyPassMerge{Action: *action, Group: *next.Group})
				frame, err = ownedRallyPassFrame(ctx, input, next, byID, rallyPlanner)
				if err != nil {
					return result, err
				}
			}
			protocol, err = protocol.Resolve(ctx, frame, retail.RallyActionOutcome{ActionID: action.ID, Success: body.Status == retail.TaskComplete})
			if err != nil {
				return result, err
			}
			next.Group = nil
			next.Protocol = protocol.Checkpoint()
			continue
		}
		var step retail.RallyPassStep
		protocol, step, err = protocol.Next(ctx, frame)
		if err != nil {
			return result, err
		}
		next.Protocol = protocol.Checkpoint()
		result.Known = step.Known
		result.ReadyForGoal = step.ReadyForGoal
		result.Status = step.Status
		if !step.Known || step.Done || step.Action == nil {
			return result, nil
		}
		action := *step.Action
		actorIndex, otherIndex := rallyPassSlotIndex(&next, action.ActorID), rallyPassSlotIndex(&next, action.OtherID)
		actor, other := next.Slots[actorIndex], next.Slots[otherIndex]
		if action.Kind == retail.RallyGroup {
			begin, err := BeginOwnedRallyGroup(ctx, input, action.ID, actor.AgentID, other.AgentID)
			if err != nil {
				return result, err
			}
			if !begin.Known {
				result.Known = false
				return result, nil
			}
			if begin.Group == nil {
				protocol, err = protocol.Resolve(ctx, frame, retail.RallyActionOutcome{ActionID: action.ID, Success: false})
				if err != nil {
					return result, err
				}
				next.Protocol = protocol.Checkpoint()
				continue
			}
			next.Group = begin.Group
			continue
		}
		// The source request's position is immutable. Unknown/moved geometry cannot
		// silently replace it with a different destination after a restart.
		var destination string
		for _, tile := range input.Projection.Tiles {
			x, okx := observerCoordinate(tile.X, input.Projection.World.MinX, input.Projection.World.Width)
			y, oky := observerCoordinate(tile.Y, input.Projection.World.MinY, input.Projection.World.Height)
			if okx && oky && x == action.Destination.X && y == action.Destination.Y {
				destination = tile.ID
				break
			}
		}
		if destination == "" {
			result.Known = false
			return result, nil
		}
		if movementPlanner == nil {
			movementPlanner, err = NewOwnedGoalMovementPlanner(ctx, input)
			if err != nil {
				return result, err
			}
		}
		movement, err := movementPlanner.Plan(ctx, actor.AgentID, destination, garrison)
		if err != nil {
			return result, err
		}
		if actor.Disabled && next.ExecutionVersion == OwnedRallyExecutionVersion && movement.Command != nil {
			movement.Command = nil
			movement.Status = retail.TaskAlreadyMoved
			movement.Garrison.Update = nil
		}
		result.Known = movement.Known
		result.Garrison = movement.Garrison
		if !movement.Known {
			return result, nil
		}
		if movement.Command == nil {
			success := movement.Status != retail.TaskFailed
			if success {
				recordRallyAttempt(&next, action, input.Projection.Revision)
			}
			protocol, err = protocol.Resolve(ctx, frame, retail.RallyActionOutcome{ActionID: action.ID, Success: success})
			if err != nil {
				return result, err
			}
			next.Protocol = protocol.Checkpoint()
			continue
		}
		members := append([]string(nil), byID[actor.AgentID].UnitIDs...)
		if len(movement.Path) == 0 || len(members) == 0 {
			return result, fmt.Errorf("rally movement lost affordable prefix/members")
		}
		var payload struct {
			Path []string `json:"path"`
		}
		if err := json.Unmarshal(movement.Command.Payload, &payload); err != nil || len(payload.Path) == 0 {
			return result, fmt.Errorf("rally ordinary movement has no prefix")
		}
		next.Move = &OwnedRallyPassMove{ActionID: action.ID, Revision: input.Projection.Revision, UnitIDs: members, TargetTileID: payload.Path[len(payload.Path)-1], Garrison: cloneRallyGarrison(garrison)}
		result.Command = movement.Command
		return result, nil
	}
	return result, fmt.Errorf("rally source-pure action budget exhausted")
}
