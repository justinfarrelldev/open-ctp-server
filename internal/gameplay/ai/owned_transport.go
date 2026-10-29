package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

const OwnedTransportReservationVersion = "ctp2-observed-transport-reservation-v1"

type OwnedTransportAssignment struct {
	UnitID      string `json:"unit_id"`
	TransportID string `json:"transport_id"`
}
type OwnedTransportReservation struct {
	Schema          string                     `json:"schema"`
	Identity        ControllerIdentity         `json:"identity"`
	TaskID          string                     `json:"task_id"`
	CreatedRevision int64                      `json:"created_revision"`
	CreatedTurn     int                        `json:"created_turn"`
	RequestAgentID  string                     `json:"request_agent_id"`
	PassengerArmyID string                     `json:"passenger_army_id,omitempty"`
	TargetAgentID   string                     `json:"target_agent_id"`
	TargetTileID    string                     `json:"target_tile_id"`
	Assignments     []OwnedTransportAssignment `json:"assignments"`
}
type OwnedTransportReservationDecision struct {
	Reservation *OwnedTransportReservation
	Known       bool
}
type OwnedTransportStep struct {
	Command *Candidate
	Status  retail.TaskStatus
	Known   bool
}

func validateOwnedTransportInput(ctx context.Context, input ControllerInput) error {
	if ctx == nil {
		return fmt.Errorf("owned transport requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateControllerIdentity(input.Identity()); err != nil {
		return err
	}
	if input.Version != engine.AIControllerVersion || input.Projection.Rules == nil || input.Projection.Rules.ContentHash != input.RulesHash {
		return fmt.Errorf("owned transport lacks current actor/rule binding")
	}
	return nil
}
func validateOwnedTransportReservation(ctx context.Context, input ControllerInput, plan OwnedTransportReservation) error {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return err
	}
	if plan.Schema != OwnedTransportReservationVersion || plan.Identity != input.Identity() || !ownObservationID(plan.TaskID) || len(plan.TaskID) > 256 || plan.CreatedRevision < 0 || plan.CreatedRevision > input.Projection.Revision || plan.CreatedTurn < 0 || plan.CreatedTurn > input.Projection.Turn || !ownObservationID(plan.TargetTileID) || plan.RequestAgentID == plan.TargetAgentID || len(plan.Assignments) < 1 || len(plan.Assignments) > 12 {
		return fmt.Errorf("invalid/foreign/unbounded owned transport reservation")
	}
	if plan.PassengerArmyID != "" {
		if plan.RequestAgentID != "army:"+plan.PassengerArmyID {
			return fmt.Errorf("reservation passenger group binding changed")
		}
	} else if len(plan.Assignments) != 1 || plan.RequestAgentID != "unit:"+plan.Assignments[0].UnitID {
		return fmt.Errorf("reservation passenger unit binding changed")
	}
	targetUnit := ""
	if strings.HasPrefix(plan.TargetAgentID, "army:") {
		if !ownObservationID(strings.TrimPrefix(plan.TargetAgentID, "army:")) {
			return fmt.Errorf("empty reserved carrier group")
		}
	} else if strings.HasPrefix(plan.TargetAgentID, "unit:") {
		targetUnit = strings.TrimPrefix(plan.TargetAgentID, "unit:")
		if !ownObservationID(targetUnit) {
			return fmt.Errorf("empty reserved carrier unit")
		}
	} else {
		return fmt.Errorf("invalid reserved target resource")
	}
	seen := make(map[string]bool, len(plan.Assignments))
	for _, assignment := range plan.Assignments {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !ownObservationID(assignment.UnitID) || !ownObservationID(assignment.TransportID) || assignment.UnitID == assignment.TransportID || seen[assignment.UnitID] || targetUnit != "" && assignment.TransportID != targetUnit {
			return fmt.Errorf("invalid/duplicate reserved passenger")
		}
		seen[assignment.UnitID] = true
	}
	return nil
}
func ownedTransportCargoCounts(frame ownedResourceFrame) map[string]int64 {
	loaded := make(map[string]int64)
	for _, unit := range frame.own {
		if unit.TransportID != "" {
			loaded[unit.TransportID]++
		}
	}
	return loaded
}

// ReserveOwnedTransport records NumUnitsCanMoveIntoThisTransport's native
// FORWARD first-fit identities once. AI-038 loading consumes these same pairs,
// not a reversed retry/optimal re-packing or an unconditional success result.
func ReserveOwnedTransport(ctx context.Context, input ControllerInput, taskID, requestID, targetID string) (decision OwnedTransportReservationDecision, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				decision = OwnedTransportReservationDecision{}
				err = cancelled
			}
		}
	}()
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return OwnedTransportReservationDecision{}, err
	}
	frame, err := prepareOwnedResourceFrame(ctx, input.Projection)
	if err != nil {
		return OwnedTransportReservationDecision{}, err
	}
	return reserveOwnedTransport(ctx, input, frame, taskID, requestID, targetID)
}
func reserveOwnedTransport(ctx context.Context, input ControllerInput, frame ownedResourceFrame, taskID, requestID, targetID string) (OwnedTransportReservationDecision, error) {
	var request, target *OwnedArmyAgent
	for index := range frame.roster.Agents {
		agent := &frame.roster.Agents[index]
		if agent.Agent.ID == requestID {
			request = agent
		}
		if agent.Agent.ID == targetID {
			target = agent
		}
	}
	if request == nil || target == nil || requestID == targetID {
		return OwnedTransportReservationDecision{}, fmt.Errorf("transport requester/target is not a distinct owned resource")
	}
	if request.InSpace || target.InSpace {
		return OwnedTransportReservationDecision{Known: true}, nil
	}
	if target.TileID == "" {
		return OwnedTransportReservationDecision{}, nil
	}
	if len(request.UnitIDs) > 12 {
		return OwnedTransportReservationDecision{}, fmt.Errorf("unsupported passenger group size")
	}
	loaded := ownedTransportCargoCounts(frame)
	passengers := make([]ownedTransportMember, 0, len(request.UnitIDs))
	carriers := make([]ownedTransportMember, 0, len(target.UnitIDs))
	for _, id := range request.UnitIDs {
		if err := ctx.Err(); err != nil {
			return OwnedTransportReservationDecision{}, err
		}
		passengers = append(passengers, ownedTransportMember{id: id, typeID: frame.own[id].TypeID})
	}
	for _, id := range target.UnitIDs {
		if err := ctx.Err(); err != nil {
			return OwnedTransportReservationDecision{}, err
		}
		unit := frame.own[id]
		carriers = append(carriers, ownedTransportMember{id: id, typeID: unit.TypeID, free: int64(frame.definitions[unit.TypeID].TransportCapacity) - loaded[id]})
	}
	work := &observerDecisionWork{ctx: ctx}
	assignments, known, err := reserveNativeCargo(passengers, carriers, frame.definitions, work.step)
	if err != nil {
		return OwnedTransportReservationDecision{}, err
	}
	if !known {
		return OwnedTransportReservationDecision{}, nil
	}
	if len(assignments) == 0 {
		return OwnedTransportReservationDecision{Known: true}, nil
	}
	plan := OwnedTransportReservation{Schema: OwnedTransportReservationVersion, Identity: input.Identity(), TaskID: taskID, CreatedRevision: input.Projection.Revision, CreatedTurn: input.Projection.Turn, RequestAgentID: requestID, PassengerArmyID: frame.own[request.UnitIDs[0]].ArmyID, TargetAgentID: targetID, TargetTileID: target.TileID, Assignments: assignments}
	if err := validateOwnedTransportReservation(ctx, input, plan); err != nil {
		return OwnedTransportReservationDecision{}, err
	}
	return OwnedTransportReservationDecision{Reservation: &plan, Known: true}, nil
}

// NextOwnedTransportCommand is a real loading task body. Canonical current
// membership is the only progress authority. It revalidates ALL pending slots
// before ordinary leave/embark, and completes only after actual accepted loads.
// A nil command/InProgress means movement to the reserved tile is still needed.
func NextOwnedTransportCommand(ctx context.Context, input ControllerInput, plan OwnedTransportReservation) (result OwnedTransportStep, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = OwnedTransportStep{}
				err = cancelled
			}
		}
	}()
	if err := validateOwnedTransportReservation(ctx, input, plan); err != nil {
		return OwnedTransportStep{}, err
	}
	frame, err := prepareOwnedResourceFrame(ctx, input.Projection)
	if err != nil {
		return OwnedTransportStep{}, err
	}
	return nextOwnedTransportCommand(ctx, input, frame, plan)
}
func nextOwnedTransportCommand(ctx context.Context, input ControllerInput, frame ownedResourceFrame, plan OwnedTransportReservation) (OwnedTransportStep, error) {
	failed := OwnedTransportStep{Known: true, Status: retail.TaskFailed}
	loaded := ownedTransportCargoCounts(frame)
	pending := make([]OwnedTransportAssignment, 0, len(plan.Assignments))
	demand := make(map[string]int64)
	moving, unknown := false, false
	for _, assignment := range plan.Assignments {
		if err := ctx.Err(); err != nil {
			return OwnedTransportStep{}, err
		}
		unit, exists := frame.own[assignment.UnitID]
		carrier, carrierExists := frame.own[assignment.TransportID]
		if !exists || !carrierExists || carrier.TransportID != "" || carrier.InSpace {
			return failed, nil
		}
		if unit.TransportID == carrier.ID {
			continue
		}
		if strings.HasPrefix(plan.TargetAgentID, "army:") {
			if carrier.ArmyID != strings.TrimPrefix(plan.TargetAgentID, "army:") {
				return failed, nil
			}
		} else if carrier.ArmyID != "" {
			return failed, nil
		}
		if unit.TransportID != "" || unit.InSpace || unit.ArmyID != "" && unit.ArmyID != plan.PassengerArmyID || carrier.TileID != plan.TargetTileID {
			return failed, nil
		}
		demand[carrier.ID]++
		moving = moving || unit.TileID != plan.TargetTileID
		pending = append(pending, assignment)
		allowed, known, err := rules.OriginalUnitCanCarry(frame.definitions[carrier.TypeID], frame.definitions[unit.TypeID])
		if err != nil {
			return OwnedTransportStep{}, err
		}
		if known && !allowed {
			return failed, nil
		}
		unknown = unknown || !known
	}
	if len(pending) == 0 {
		return OwnedTransportStep{Known: true, Status: retail.TaskComplete}, nil
	}
	for id, count := range demand {
		carrier := frame.own[id]
		if int64(frame.definitions[carrier.TypeID].TransportCapacity)-loaded[id] < count {
			return failed, nil
		}
	}
	if unknown {
		return OwnedTransportStep{}, nil
	}
	if input.Projection.PlanningStatus == visibility.PlanningStatusQueued || input.Projection.PlanningStatus == visibility.PlanningStatusClosed {
		return OwnedTransportStep{Known: true, Status: retail.TaskAlreadyMoved}, nil
	}
	if moving {
		return OwnedTransportStep{Known: true, Status: retail.TaskInProgress}, nil
	}
	assignment := pending[0]
	unit := frame.own[assignment.UnitID]
	kind := engine.CommandEmbark
	payload := map[string]string{"unit_id": unit.ID, "transport_id": assignment.TransportID}
	if unit.ArmyID != "" {
		kind = engine.CommandArmyLeave
		payload = map[string]string{"unit_id": unit.ID, "army_id": unit.ArmyID}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return OwnedTransportStep{}, err
	}
	return OwnedTransportStep{Known: true, Status: retail.TaskInProgress, Command: &Candidate{Type: kind, EntityID: unit.ID, TargetID: assignment.TransportID, Payload: raw}}, nil
}
