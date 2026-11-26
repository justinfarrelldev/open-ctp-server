package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Both foreign city and ordinary unit loops enqueue UnitBeginTurnVision in
// Player.cpp2205. Separate subjects retain their actual owned source rosters.
func nativeSourceVisionSubject(state State, event NativeSourceEvent) (*NativeUnitVision, string, error) {
	var vision *NativeUnitVision
	var owner, typeID string
	var roster []string
	var err error
	switch event.Kind {
	case NativeSourceEventUnitVision:
		u, ok := unitByID(state, event.SubjectID)
		if !ok {
			return nil, "", ErrNativeSourceFrameUnavailable
		}
		owner, typeID, vision = u.OwnerID, u.TypeID, u.NativeVision
		roster, err = SourceActorUnitRoster(state, owner)
	case NativeSourceEventCityVision:
		c, ok := cityByID(state, event.SubjectID)
		if !ok || c.NativeEconomy == nil {
			return nil, "", ErrNativeSourceFrameUnavailable
		}
		owner, typeID, vision = c.OwnerID, c.TypeID, c.NativeEconomy.Vision
		roster, err = SourceActorCityRoster(state, owner)
	default:
		return nil, "", ErrNativeSourceFrameUnavailable
	}
	if err != nil {
		return nil, "", err
	}
	if owner == event.Actor || !containsString(roster, event.SubjectID) {
		return nil, "", ErrNativeSourceFrameUnavailable
	}
	if vision == nil || vision.Version != nativeUnitVisionVersion {
		return nil, "", fmt.Errorf("source foreign UnitBeginTurnVision history unavailable")
	}
	return vision, typeID, nil
}
func nativeSourceUnitVisionInputs(state State, event NativeSourceEvent, r *rules.RuntimeRules) error {
	if !nativeSourceScriptsExcludeEvent(r, "UnitBeginTurnVision") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	_, typeID, err := nativeSourceVisionSubject(state, event)
	if err != nil {
		return err
	}
	p, ok := playerByIDValue(state, event.Actor)
	if !ok || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= rules.OriginalMaxPlayers {
		return ErrNativeSourceFrameUnavailable
	}
	definition, ok := r.Unit(typeID)
	if !ok || definition.OriginalClass == nil {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
func (s *nativeSourceResolutionSession) runUnitVisionEvents() error {
	trial, checkOwned, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	// Player::BeginTurnEnemyUnits enqueues a contiguous FIFO run. No vision
	// handler yields a policy body or exposes the trial to the caller. Own and
	// guard the world once, but enter, bind and finish each real event in order.
	for {
		if err := trial.applyCurrentVisionEvent(); err != nil {
			return err
		}
		p := trial.state.NativeSourceTurn.Events
		if len(p.Queue) == 0 || (p.Queue[0].Kind != NativeSourceEventUnitVision && p.Queue[0].Kind != NativeSourceEventCityVision) {
			break
		}
		if err := trial.check(); err != nil {
			return err
		}
		if trial.purpose == nativeParticipantConstructCity || p.SelectedActor != trial.actor || p.Pause != "" || NativeSourceProposalWaiting(*trial.state, trial.actor) {
			break // Return control to the dispatcher at its normal stop boundary.
		}
		if err := beginNativeSourceEvent(trial.state, trial); err != nil {
			return err
		}
		// Entry and completion replace the header, including its custom-codec
		// frontier. Preserve the next callback's typed normalization and bounds
		// for that changed branch. Vision's only other writes are uint32 bits
		// on an already admitted unit/city vision record.
		header, err := copyOwnedSourceTurnFields(trial.state.NativeSourceTurn)
		if err != nil {
			return err
		}
		trial.state.NativeSourceTurn = header
	}
	if err = checkOwned(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func (trial *nativeSourceResolutionSession) applyCurrentVisionEvent() error {
	p := trial.state.NativeSourceTurn.Events
	if p.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, trial.actor, NativeSourceCallbackUnitVision)
	if err != nil {
		return err
	}
	if err = ValidateNativeSourceCallbackReference(*trial.state, ref, ref.Callback, trial.actor); err != nil {
		return err
	}
	if err = nativeSourceUnitVisionInputs(*trial.state, *p.Current, trial.runtime); err != nil {
		return err
	}
	radar, err := nativeSourceOwnedWonderFlag(trial.ctx, *trial.state, trial.actor, "GlobalRadar", trial.runtime)
	if err != nil {
		return err
	}
	vision, typeID, err := nativeSourceVisionSubject(*trial.state, *p.Current)
	if err != nil {
		return err
	}
	player, _ := playerByIDValue(*trial.state, trial.actor)
	definition, _ := trial.runtime.Unit(typeID)
	seen := radar && definition.OriginalClass.VisionStandard
	if p.Current.Kind == NativeSourceEventUnitVision {
		u, _ := unitByID(*trial.state, p.Current.SubjectID)
		seen = seen && physicalOnMap(*u) && !hasEffect(u.Effects, EffectInvisibleForGlobeSat)
		if row, ok := trial.runtime.NativeUnitVision.Unit(typeID); ok && physicalOnMap(*u) {
			if tile, ok := tileByID(*trial.state, u.TileID); ok {
				seen = seen || installationDetectsUnit(*trial.state, player.ID, tile, row.VisionClass)
			}
		}
	}
	vision.begin(uint(*player.NativeIndex), seen)
	return trial.finishCurrentSourceEvent()
}
