package ai

import (
	"context"
	"fmt"
	"reflect"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func validateSchedulerCoastalTransport(ctx context.Context, in ControllerInput, r SchedulerRuntime) error {
	p, issued := r.Transport, r.TransportAction
	if p == nil {
		if issued != nil {
			return fmt.Errorf("scheduler transport action has no tender")
		}
		return nil
	}
	reservation := p.Reservation
	if err := validateOwnedTransportReservation(ctx, in, reservation); err != nil {
		return err
	}
	if reservation.PassengerArmyID != "" || len(reservation.Assignments) != 1 || reservation.CreatedTurn < r.CreatedTurn || reservation.CreatedRevision < r.CreatedRevision || !ownObservationID(p.OriginTileID) || !ownObservationID(p.ApproachTileID) || !ownObservationID(p.ShoreTileID) || p.OriginTileID == p.ShoreTileID || p.OriginTileID == reservation.TargetTileID || p.ShoreTileID == p.ApproachTileID || p.CarrierBid <= retail.BadUtility || p.CarrierBid > retail.MaxUtility {
		return fmt.Errorf("invalid scheduler coastal transport tender")
	}
	assignment := reservation.Assignments[0]
	passenger, passengerKnown := schedulerCohort(&r, reservation.RequestAgentID)
	carrier, carrierKnown := schedulerCohort(&r, reservation.TargetAgentID)
	if !passengerKnown || !carrierKnown || !slices.Equal(passenger.UnitIDs, []string{assignment.UnitID}) || !slices.Contains(carrier.UnitIDs, assignment.TransportID) {
		return fmt.Errorf("scheduler transport lost original passenger or carrier")
	}
	if !slices.ContainsFunc(r.Targets, func(t SchedulerRuntimeTarget) bool { return t.GoalID == p.GoalID && t.TileID == p.DestinationTileID }) || !slices.ContainsFunc(r.Schedule.Input.Goals, func(g retail.AllocationGoal) bool { return g.ID == p.GoalID && g.Needed.Transport == 1 }) || !slices.Contains(r.Schedule.Input.Bids, schedulerCoastalTransportBid(*p)) {
		return fmt.Errorf("scheduler transport lost matching tail bid or objective")
	}
	if issued == nil {
		return nil
	}
	if r.Body == nil || issued.TaskID == reservation.TaskID || issued.TaskID != r.Body.TaskID || !schedulerTransportPending(r) || r.Body.Move != nil || r.Body.Rally != nil || r.Body.SettlerID != "" || !slices.Equal(r.Body.Attempted, r.Body.AgentIDs) || issued.Revision < reservation.CreatedRevision || issued.Revision > in.Projection.Revision || issued.Turn < reservation.CreatedTurn || issued.Turn > in.Projection.Turn || !ownObservationID(issued.TileID) {
		return fmt.Errorf("scheduler transport body lost its committed task/update")
	}
	switch issued.Command {
	case engine.CommandEmbark:
		if issued.TileID == reservation.TargetTileID {
			return nil
		}
	case engine.CommandMoveUnit:
		if issued.TileID != p.OriginTileID && issued.TileID != p.ShoreTileID {
			return nil
		}
	case engine.CommandDisembark:
		if issued.TileID == p.ShoreTileID {
			return nil
		}
	}
	return fmt.Errorf("invalid scheduler transport command/endpoint")
}

func schedulerCoastalTransportBid(p SchedulerTransportCrossing) retail.AllocationBid {
	return retail.AllocationBid{GoalID: p.GoalID, AgentID: p.Reservation.TargetAgentID, Value: p.CarrierBid}
}

// Match_Resources may revise exactly one goal's transport need and one formerly
// BAD carrier bid. Strip only this known delta for the generic birth comparison;
// semantic authorization still comes from PrepareSettlementSchedulerCheckpoint.
func normalizeSchedulerCoastalTransportBirth(before, after *SchedulerRuntime, in ControllerInput) error {
	var previousPlan *SchedulerTransportCrossing
	var previousAction *SchedulerTransportAction
	if before != nil && before.Generation == after.Generation {
		previousPlan, previousAction = before.Transport, before.TransportAction
	}
	if previousPlan != nil && !reflect.DeepEqual(previousPlan, after.Transport) {
		return fmt.Errorf("scheduler transport tender rebound")
	}
	if previousPlan == nil && after.Transport != nil {
		p := after.Transport
		if p.Reservation.CreatedRevision != in.Projection.Revision || p.Reservation.CreatedTurn != in.Projection.Turn {
			return fmt.Errorf("scheduler transport tender was backdated")
		}
		if before != nil && before.Generation == after.Generation {
			for i := range after.Schedule.Input.Goals {
				if after.Schedule.Input.Goals[i].ID == p.GoalID {
					after.Schedule.Input.Goals[i].Needed.Transport = 0
				}
			}
			for i := range after.Schedule.Input.Bids {
				if after.Schedule.Input.Bids[i] == schedulerCoastalTransportBid(*p) {
					after.Schedule.Input.Bids[i].Value = retail.BadUtility
				}
			}
		}
	}
	next := after.TransportAction
	if reflect.DeepEqual(previousAction, next) {
		return nil
	}
	if next == nil {
		if after.Schedule.Pending != nil && after.Schedule.Pending.ID == previousAction.TaskID {
			return fmt.Errorf("pending scheduler transport action disappeared")
		}
		return nil
	}
	if next.Revision != in.Projection.Revision || next.Turn != in.Projection.Turn {
		return fmt.Errorf("scheduler transport action was backdated")
	}
	if previousAction == nil {
		if next.Command != engine.CommandEmbark {
			return fmt.Errorf("scheduler transport did not start with Board")
		}
	} else if previousAction.TaskID != next.TaskID || previousAction.Revision >= next.Revision || previousAction.Command == engine.CommandDisembark || next.Command == engine.CommandEmbark {
		return fmt.Errorf("scheduler transport body rewound")
	}
	return nil
}
