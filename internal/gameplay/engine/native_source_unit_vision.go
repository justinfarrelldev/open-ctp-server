package engine

import (
	"context"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Both foreign city and ordinary unit loops enqueue UnitBeginTurnVision in
// Player.cpp2205. Separate subjects retain their actual owned source rosters.
func nativeSourceVisionSubject(state State, event NativeSourceEvent, admitted *rules.RuntimeRules) (*NativeUnitVision, string, error) {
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
		roster, err = sourceActorUnitRoster(state, owner, admitted)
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
	_, typeID, err := nativeSourceVisionSubject(state, event, r)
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
	return s.runPrivateFIFO(privateVision, callbackNeedsAdmission)
}
func (s *nativeSourceResolutionSession) runVisionAfterImprovements(f *physicalEventFork) error {
	if f != nil && f.writes == visionEventWrites {
		trace := s.state.AIObservationTrace
		if trace == nil || trace.physicalRecorder == nil && trace.nativeReplyDate == nil {
			if trial := f.callbackTrial(s); trial != nil {
				if err := trial.runVisionInTrial(); err != nil {
					return err
				}
				*s.state = *trial.state
				return nil
			}
		}
	}
	return s.runUnitVisionEvents()
}
func (trial *nativeSourceResolutionSession) runVisionInTrial() error {
	// Player::BeginTurnEnemyUnits enqueues a contiguous FIFO run. No vision
	// handler yields a policy body or exposes the trial to the caller. Own the
	// world once, but enter, bind and finish each real event in order.
	if err := validateNativeSourceTurn(*trial.state, trial.runtime); err != nil {
		return err
	}
	var history *visionSchedulerFrontier
	if trial.ctx == context.Background() && visionSchedulerWriterEligible(*trial.state) {
		history = &visionSchedulerFrontier{runtime: trial.runtime, world: trial.state, admitted: trial.state.NativeSourceTurn}
	}
	return trial.drainValidatedVisionRun(history)
}

// Only called inside the owned trial, after validation of its first Current.
func (trial *nativeSourceResolutionSession) drainValidatedVisionRun(history *visionSchedulerFrontier) error {
	var publish fifoHeaderPublisher
	if history != nil {
		publish = history.publishAdvance
	}
	for {
		if _, err := callbackReferenceForValidatedTurn(*trial.state, trial.actor, NativeSourceCallbackUnitVision, trial.runtime); err != nil {
			return err
		}
		if err := trial.writeCurrentVision(history); err != nil {
			return err
		}
		if err := trial.finishSourceEventCandidate(trial.state.Phase.Turn, clonePrivateEventFrontier, publish); err != nil {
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
		if err := beginValidatedNativeSourceEvent(trial.state, trial.runtime, clonePrivateEventFrontier, publish, trial); err != nil {
			return err
		}
		if err := trial.normalizeEnteredVisionFrontier(history); err != nil {
			return err
		}
	}
	return nil
}

// The guarded trial owns every branch. Entry and consumption only replace the
// header and FIFO; other histories stay codec-normalized and cannot escape.
func clonePrivateEventFrontier(turn *NativeSourceTurnState) *NativeSourceTurnState {
	header := *turn
	header.Events = cloneNativeSourceEvents(turn.Events)
	return &header
}

// Entry validated the proposed state. Apply the event decoder's size bound
// to its new Current; a codec-changing representation is another new state,
// not the state the entry validator just approved.
func (s *nativeSourceResolutionSession) normalizeEnteredVisionFrontier(history *visionSchedulerFrontier) error {
	h := s.state.NativeSourceTurn
	events, err := ownedSourceTurnCopier.CopyReflect(reflect.ValueOf(h.Events))
	if err != nil {
		return err
	}
	normalized := events.Interface().(*NativeSourceEventFrontier)
	if !reflect.DeepEqual(h.Events, normalized) {
		if history != nil {
			history.disabled = true
		}
		h.Events = normalized
		return validateNativeSourceTurn(*s.state, s.runtime)
	}
	return nil
}

func (trial *nativeSourceResolutionSession) writeCurrentVision(history *visionSchedulerFrontier) error {
	p := trial.state.NativeSourceTurn.Events
	if err := nativeSourceUnitVisionInputs(*trial.state, *p.Current, trial.runtime); err != nil {
		return err
	}
	radar, err := nativeSourceOwnedWonderFlag(trial.ctx, *trial.state, trial.actor, "GlobalRadar", trial.runtime)
	if err != nil {
		return err
	}
	vision, typeID, err := nativeSourceVisionSubject(*trial.state, *p.Current, trial.runtime)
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
	before := *vision
	vision.begin(uint(*player.NativeIndex), seen)
	if history != nil {
		history.observeVision(before, *vision)
	}
	return nil
}
