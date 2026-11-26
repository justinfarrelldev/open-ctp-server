package engine

import (
	"fmt"
	"reflect"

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
	if err := validateNativeSourceTurn(*trial.state, trial.runtime); err != nil {
		return err
	}
	for {
		if _, err := callbackReferenceForValidatedTurn(*trial.state, trial.actor, NativeSourceCallbackUnitVision, trial.runtime); err != nil {
			return err
		}
		if err := trial.writeCurrentVision(); err != nil {
			return err
		}
		if err := trial.finishSourceEventCandidate(trial.state.Phase.Turn, clonePrivateVisionFrontier); err != nil {
			return err
		}
		p := trial.state.NativeSourceTurn.Events
		if len(p.Queue) == 0 || (p.Queue[0].Kind != NativeSourceEventUnitVision && p.Queue[0].Kind != NativeSourceEventCityVision) {
			break
		}
		if err := trial.check(); err != nil {
			return err
		}
		if !trial.canContinueCallbackRun() {
			break // Return control to the dispatcher at its normal stop boundary.
		}
		if err := beginValidatedNativeSourceEvent(trial.state, trial.runtime, clonePrivateVisionFrontier, trial); err != nil {
			return err
		}
		if err := trial.normalizeEnteredVisionFrontier(); err != nil {
			return err
		}
	}
	if err = checkOwned(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

// The guarded trial owns every branch. Entry and consumption only replace the
// header and FIFO; other histories stay codec-normalized and cannot escape.
func clonePrivateVisionFrontier(turn *NativeSourceTurnState) *NativeSourceTurnState {
	header := *turn
	header.Events = cloneNativeSourceEvents(turn.Events)
	return &header
}

// Entry validated the proposed state. Apply the event decoder's size bound
// to its new Current; a codec-changing representation is another new state,
// not the state the entry validator just approved.
func (s *nativeSourceResolutionSession) normalizeEnteredVisionFrontier() error {
	h := s.state.NativeSourceTurn
	events, err := ownedSourceTurnCopier.CopyReflect(reflect.ValueOf(h.Events))
	if err != nil {
		return err
	}
	normalized := events.Interface().(*NativeSourceEventFrontier)
	if !reflect.DeepEqual(h.Events, normalized) {
		h.Events = normalized
		return validateNativeSourceTurn(*s.state, s.runtime)
	}
	return nil
}

func (trial *nativeSourceResolutionSession) writeCurrentVision() error {
	p := trial.state.NativeSourceTurn.Events
	if err := nativeSourceUnitVisionInputs(*trial.state, *p.Current, trial.runtime); err != nil {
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
	return nil
}
