package ai

import (
	"context"
	"encoding/json"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func planNativeSourceRefuelOpportunity(ctx context.Context, in ControllerInput, offer *engine.NativeSourceRefuelOpportunity) (NativeParticipantStep, error) {
	step := NativeParticipantStep{SourceDisposition: engine.NativeParticipantPolicyUnavailable}
	ref := in.SourceCallback
	if offer == nil || ref == nil || in.NativeMatchingTask != nil || ref.EventKind != engine.NativeSourceEventProcessMatches || ref.Callback != engine.NativeSourceCallbackMatchResources {
		return step, nil
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return step, err
	}
	if err := validateControllerTaskResources(ctx, in, root); err != nil {
		return step, err
	}
	// No concurrent private physical task is joined to this final callback.
	// The one-step opportunity itself has no cross-command reservation.
	for _, key := range []string{schedulerRuntimeWorkKey, ownedTransportWorkKey, ownedRefuelWorkKey, ownedRallyGroupWorkKey, ownedRallyPassWorkKey} {
		if _, present := root[key]; present {
			return step, nil
		}
	}
	begin, err := BeginOwnedRefuelMission(ctx, in, "native-refuel-opportunity", "army:"+offer.ArmyID)
	if err != nil {
		return step, err
	}
	mission := begin.Mission
	if !begin.Known || mission == nil || mission.PassengerArmyID != offer.ArmyID || len(mission.UnitIDs) != 1 || mission.UnitIDs[0] != offer.UnitID {
		return step, nil
	}
	if offer.CityID == "" {
		if mission.TargetKind != RefuelAirfield {
			return step, nil
		}
	} else if mission.TargetKind != RefuelCity || mission.TargetID != offer.CityID {
		return step, nil
	}
	move, err := NextOwnedRefuelCommand(ctx, in, *mission)
	if err != nil {
		return step, err
	}
	if !move.Known || move.Command == nil || move.Command.Type != engine.CommandMoveUnit {
		return step, nil
	}
	var body struct {
		UnitID string   `json:"unit_id"`
		Path   []string `json:"path"`
	}
	if err := json.Unmarshal(move.Command.Payload, &body); err != nil {
		return step, err
	}
	if body.UnitID != offer.UnitID || len(body.Path) != 1 || body.Path[0] != mission.TargetTileID {
		return step, nil
	}
	// FIRST_MOVE permits an overrun in the ordinary kernel. The joined refuel
	// case requires the actual observed step to be fully affordable without it.
	affordable := false
	for _, tile := range in.Projection.Tiles {
		if tile.ID != mission.TargetTileID || tile.Stale || tile.Planning == nil {
			continue
		}
		for _, unit := range in.Projection.Units {
			if unit.ID == offer.UnitID && unit.OwnerID == in.Projection.ViewerPlayerID && unit.Domain == engine.DomainAir && unit.Movement >= engine.UnitStepCost(1, unit.Domain, tile.Planning.Cost) {
				affordable = true
				break
			}
		}
		break
	}
	if !affordable {
		return step, nil
	}
	payload, err := engine.NormalizeNativeSourceBodyPayload(move.Command.Type, move.Command.Payload)
	if err != nil {
		return step, err
	}
	work, err := prepareControllerRootWork(in, root)
	if err != nil {
		return step, err
	}
	return NativeParticipantStep{Command: &Candidate{Type: move.Command.Type, Payload: payload}, CommandID: engine.NativeSourceRefuelCommandID(*ref), Work: work, SourceDisposition: engine.NativeParticipantPolicyProposeBody}, nil
}
