package ai

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

const OwnedRefuelMissionVersion = "ctp2-observed-refuel-mission-v1"

type OwnedRefuelMission struct {
	Schema          string                     `json:"schema"`
	Identity        ControllerIdentity         `json:"identity"`
	TaskID          string                     `json:"task_id"`
	CreatedRevision int64                      `json:"created_revision"`
	CreatedTurn     int                        `json:"created_turn"`
	AgentID         string                     `json:"agent_id"`
	PassengerArmyID string                     `json:"passenger_army_id,omitempty"`
	UnitIDs         []string                   `json:"unit_ids"`
	TargetKind      RefuelTargetKind           `json:"target_kind"`
	TargetID        string                     `json:"target_id"`
	TargetTileID    string                     `json:"target_tile_id"`
	Transport       *OwnedTransportReservation `json:"transport,omitempty"`
}
type OwnedRefuelBegin struct {
	Mission *OwnedRefuelMission
	Known   bool
}
type OwnedRefuelStep struct {
	Command *Candidate
	Status  retail.TaskStatus
	Known   bool
}

func validateOwnedRefuelMission(ctx context.Context, input ControllerInput, mission OwnedRefuelMission) error {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return err
	}
	if mission.Schema != OwnedRefuelMissionVersion || mission.Identity != input.Identity() || !ownObservationID(mission.TaskID) || len(mission.TaskID) > 192 || mission.CreatedRevision < 0 || mission.CreatedRevision > input.Projection.Revision || mission.CreatedTurn < 0 || mission.CreatedTurn > input.Projection.Turn || !ownObservationID(mission.TargetID) || !ownObservationID(mission.TargetTileID) || len(mission.UnitIDs) < 1 || len(mission.UnitIDs) > 12 {
		return fmt.Errorf("invalid/foreign/unbounded refuel mission")
	}
	seen := make(map[string]bool, len(mission.UnitIDs))
	for _, id := range mission.UnitIDs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !ownObservationID(id) || seen[id] {
			return fmt.Errorf("invalid/duplicate refuel mission unit")
		}
		seen[id] = true
	}
	if mission.PassengerArmyID != "" {
		if mission.AgentID != "army:"+mission.PassengerArmyID {
			return fmt.Errorf("refuel mission group binding changed")
		}
	} else if len(mission.UnitIDs) != 1 || mission.AgentID != "unit:"+mission.UnitIDs[0] {
		return fmt.Errorf("refuel mission unit binding changed")
	}
	switch mission.TargetKind {
	case RefuelCity, RefuelAirfield:
		if mission.Transport != nil {
			return fmt.Errorf("facility mission has unrelated cargo reservation")
		}
	case RefuelCarrier:
		plan := mission.Transport
		if plan == nil {
			return fmt.Errorf("carrier mission lacks native reservation")
		}
		if err := validateOwnedTransportReservation(ctx, input, *plan); err != nil {
			return err
		}
		if plan.RequestAgentID != mission.AgentID || plan.PassengerArmyID != mission.PassengerArmyID || plan.TaskID != mission.TaskID+"-load" || plan.CreatedRevision != mission.CreatedRevision || plan.CreatedTurn != mission.CreatedTurn || plan.TargetAgentID != mission.TargetID || plan.TargetTileID != mission.TargetTileID || len(plan.Assignments) != len(mission.UnitIDs) {
			return fmt.Errorf("refuel/transport task graph binding changed")
		}
		for index, id := range mission.UnitIDs {
			if plan.Assignments[index].UnitID != id {
				return fmt.Errorf("refuel reservation membership/order changed")
			}
		}
	default:
		return fmt.Errorf("unsupported refuel destination family")
	}
	return nil
}

// BeginOwnedRefuelMission selects the released city/carrier/airfield phases for
// idle actual fuel-limited OWN agents. It never takes over existing commands,
// guesses missing fuel, chooses foreign facilities or reserves a fake capacity.
func BeginOwnedRefuelMission(ctx context.Context, input ControllerInput, taskID, agentID string) (result OwnedRefuelBegin, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = OwnedRefuelBegin{}
				err = cancelled
			}
		}
	}()
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return OwnedRefuelBegin{}, err
	}
	frame, err := prepareOwnedResourceFrame(ctx, input.Projection)
	if err != nil {
		return OwnedRefuelBegin{}, err
	}
	var agent *OwnedArmyAgent
	for index := range frame.roster.Agents {
		if frame.roster.Agents[index].Agent.ID == agentID {
			agent = &frame.roster.Agents[index]
			break
		}
	}
	if agent == nil {
		return OwnedRefuelBegin{}, fmt.Errorf("refuel requester is not an owned schedulable agent")
	}
	if agent.InSpace {
		return OwnedRefuelBegin{Known: true}, nil
	}
	memberIDs := make(map[string]bool, len(agent.UnitIDs))
	for _, id := range agent.UnitIDs {
		memberIDs[id] = true
	}
	for _, order := range input.Projection.MovementOrders {
		if err := ctx.Err(); err != nil {
			return OwnedRefuelBegin{}, err
		}
		if order.PlayerID != input.Projection.ViewerPlayerID {
			continue
		}
		if memberIDs[order.UnitID] {
			return OwnedRefuelBegin{Known: true}, nil
		}
		for _, id := range order.UnitIDs {
			if memberIDs[id] {
				return OwnedRefuelBegin{Known: true}, nil
			}
		}
	}
	for _, city := range input.Projection.Cities {
		if !city.Stale && city.OwnerID == input.Projection.ViewerPlayerID && city.TileID == agent.TileID {
			return OwnedRefuelBegin{Known: true}, nil
		}
	}
	for _, site := range input.Projection.Installations {
		if site.TileID == agent.TileID && site.Airport && site.Remaining <= 0 {
			return OwnedRefuelBegin{Known: true}, nil
		}
	}
	fuel, err := observeOwnedArmyFuel(ctx, frame)
	if err != nil {
		return OwnedRefuelBegin{}, err
	}
	var actual *OwnedArmyFuel
	for index := range fuel.Armies {
		if fuel.Armies[index].AgentID == agentID {
			actual = &fuel.Armies[index]
			break
		}
	}
	if actual == nil {
		return OwnedRefuelBegin{}, fmt.Errorf("refuel agent has no admitted fuel facts")
	}
	if !actual.Limited.Known || actual.Limited.Value && actual.Remaining == nil {
		return OwnedRefuelBegin{}, nil
	}
	if !actual.Limited.Value {
		return OwnedRefuelBegin{Known: true}, nil
	}
	planner, err := newObservedRefuelPlannerWithFuel(ctx, input.Projection, frame, fuel)
	if err != nil {
		return OwnedRefuelBegin{}, err
	}
	observed := planner.agents[planner.byID[agentID]]
	if !observed.point.known {
		return OwnedRefuelBegin{}, nil
	}
	selected, err := planner.Find(ctx, agentID, observed.point.x, observed.point.y)
	if err != nil {
		return OwnedRefuelBegin{}, err
	}
	if !selected.Known {
		return OwnedRefuelBegin{}, nil
	}
	if selected.Destination == nil {
		return OwnedRefuelBegin{Known: true}, nil
	}
	target := selected.Destination
	mission := OwnedRefuelMission{Schema: OwnedRefuelMissionVersion, Identity: input.Identity(), TaskID: taskID, CreatedRevision: input.Projection.Revision, CreatedTurn: input.Projection.Turn, AgentID: agentID, PassengerArmyID: frame.own[agent.UnitIDs[0]].ArmyID, UnitIDs: append([]string(nil), agent.UnitIDs...), TargetKind: target.Kind, TargetID: target.ID, TargetTileID: target.TileID}
	if target.Kind == RefuelCarrier {
		reservation, err := reserveOwnedTransport(ctx, input, frame, taskID+"-load", agentID, target.ID)
		if err != nil {
			return OwnedRefuelBegin{}, err
		}
		if !reservation.Known {
			return OwnedRefuelBegin{}, nil
		}
		if reservation.Reservation == nil {
			return OwnedRefuelBegin{Known: true}, nil
		}
		mission.Transport = reservation.Reservation
	}
	if err := validateOwnedRefuelMission(ctx, input, mission); err != nil {
		return OwnedRefuelBegin{}, err
	}
	return OwnedRefuelBegin{Known: true, Mission: &mission}, nil
}

// NextOwnedRefuelCommand combines actual loading with whole-route fuel checks
// and affordable ordinary movement prefixes. Accepted canonical position/cargo
// membership alone advances the immutable task; it never refills fuel itself.
func NextOwnedRefuelCommand(ctx context.Context, input ControllerInput, mission OwnedRefuelMission) (result OwnedRefuelStep, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = OwnedRefuelStep{}
				err = cancelled
			}
		}
	}()
	if err := validateOwnedRefuelMission(ctx, input, mission); err != nil {
		return OwnedRefuelStep{}, err
	}
	frame, err := prepareOwnedResourceFrame(ctx, input.Projection)
	if err != nil {
		return OwnedRefuelStep{}, err
	}
	failed := OwnedRefuelStep{Known: true, Status: retail.TaskFailed}
	if mission.Transport != nil {
		step, err := nextOwnedTransportCommand(ctx, input, frame, *mission.Transport)
		if err != nil {
			return OwnedRefuelStep{}, err
		}
		if !step.Known || step.Status != retail.TaskInProgress || step.Command != nil {
			return OwnedRefuelStep{Command: step.Command, Status: step.Status, Known: step.Known}, nil
		}
	} else {
		targetCurrent := false
		switch mission.TargetKind {
		case RefuelCity:
			for _, city := range input.Projection.Cities {
				if !city.Stale && city.OwnerID == input.Projection.ViewerPlayerID && city.ID == mission.TargetID && city.TileID == mission.TargetTileID {
					targetCurrent = true
					break
				}
			}
		case RefuelAirfield:
			for _, site := range input.Projection.Installations {
				if site.ID == mission.TargetID && site.TileID == mission.TargetTileID && site.Airport && site.Remaining <= 0 {
					targetCurrent = true
					break
				}
			}
		}
		if !targetCurrent {
			return failed, nil
		}
		arrived := true
		for _, id := range mission.UnitIDs {
			unit, present := frame.own[id]
			if !present || unit.TransportID != "" || unit.InSpace {
				return failed, nil
			}
			arrived = arrived && unit.TileID == mission.TargetTileID
		}
		if arrived {
			return OwnedRefuelStep{Known: true, Status: retail.TaskComplete}, nil
		}
	}
	var agent *OwnedArmyAgent
	for index := range frame.roster.Agents {
		if frame.roster.Agents[index].Agent.ID == mission.AgentID {
			agent = &frame.roster.Agents[index]
			break
		}
	}
	if agent == nil || len(agent.UnitIDs) != len(mission.UnitIDs) {
		return failed, nil
	}
	members := make(map[string]bool, len(agent.UnitIDs))
	for _, id := range agent.UnitIDs {
		members[id] = true
	}
	for _, id := range mission.UnitIDs {
		if !members[id] {
			return failed, nil
		}
	}
	planner, err := newOwnedRoutePlanner(ctx, input.Projection, frame)
	if err != nil {
		return OwnedRefuelStep{}, err
	}
	step, err := planner.Plan(ctx, mission.AgentID, mission.TargetTileID)
	if err != nil {
		return OwnedRefuelStep{}, err
	}
	return OwnedRefuelStep{Command: step.Command, Status: step.Status, Known: step.Known}, nil
}
