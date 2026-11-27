package engine

import (
	"context"
	"reflect"
)

// A dispatch result lives only until the next dispatcher action. In particular
// a pending task is data, not an admission: the normal factory still runs.
type nativeMatchingDispatch struct {
	positive bool
	ref      NativeSourceCallbackReference
	task     *NativeSourceMatchingTask
	mission  *NativeSourceCoastalMission
}

func (s *nativeSourceResolutionSession) matchingDispatch(positive bool) (*nativeMatchingDispatch, error) {
	return s.matchingDecisionWithAdmission(positive, nil)
}
func (s *nativeSourceResolutionSession) matchingDecisionWithAdmission(positive bool, b *matchingPrefixAdmission) (*nativeMatchingDispatch, error) {
	d := &nativeMatchingDispatch{positive: positive}
	if positive {
		return d, nil
	}
	ref, err := b.reference(s, NativeSourceCallbackMatchResources)
	if err != nil {
		return nil, err
	}
	d.ref = ref
	player, _ := playerByIDValue(*s.state, s.actor)
	w := s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	d.task, d.mission, err = nativeSourceCoastalOffer(s.ctx, *s.state, s.actor, w, ref, s.runtime)
	if err == nil && d.task == nil {
		d.task, err = nativeSourceRallyOffer(s.ctx, *s.state, s.actor, w, ref, s.runtime)
	}
	return d, err
}

func (s *nativeSourceResolutionSession) matchedMoveAt(serial uint64) bool {
	return s.matchedMove != nil && s.matchedMove.ref.EventSerial == serial
}
func (s *nativeSourceResolutionSession) matchedFoundingAt(serial uint64) bool {
	return s.matchedBody != nil && s.matchedBody.ref.EventSerial == serial
}

// Process_Squad_Changes -> Match_Resources -> next actual FIFO head. Only
// non-final, non-yielding cycles execute inside the same guarded world. No
// factory or accepted physical body may see the speculative session.
func (s *nativeSourceResolutionSession) runMatchingPrefix() (*nativeMatchingDispatch, error) {
	trial, unchanged, err := s.closedRecordHandlerTrial(actorDiplomacy|actorNations, nil, writeActorSlot)
	if err != nil {
		return nil, err
	}
	decision, err := trial.runMatchingPrefixInTrial()
	if err != nil {
		return nil, err
	}
	if err := unchanged(); err != nil {
		return nil, err
	}
	*s.state = *trial.state
	s.clearOnlyPrepared = trial.clearOnlyPrepared
	return decision, nil
}

func (trial *nativeSourceResolutionSession) runMatchingPrefixInTrial() (*nativeMatchingDispatch, error) {
	return trial.runMatchingPrefixAfterProducer(nil)
}

func (trial *nativeSourceResolutionSession) runMatchingPrefixAfterProducer(producer *schedulerProducerFrontier) (*nativeMatchingDispatch, error) {
	var decision *nativeMatchingDispatch
	var branches *matchingCycleBranches
	b := newMatchingPrefixAdmission(trial)
	if b != nil {
		b.producer = producer
	}
	for {
		if err := trial.processMatchingSquads(b); err != nil {
			return nil, err
		}
		if err := trial.check(); err != nil {
			return nil, err
		}
		serial := trial.state.NativeSourceTurn.Events.Current.Serial
		if !trial.canContinueCallbackRun() || trial.matchedMoveAt(serial) || trial.matchedFoundingAt(serial) {
			break
		}
		if err := trial.renewProcessedSquads(); err != nil {
			return nil, err
		}
		var retainedPass bool
		positive, err := trial.prepareNativeSourceMatchingPassInTrial(&retainedPass, b)
		if err != nil {
			return nil, err
		}
		next, err := trial.matchingDecisionWithAdmission(positive, b)
		if err != nil {
			return nil, err
		}
		cycles, err := nativeSourceMatchingCycles(trial.runtime)
		if err != nil {
			return nil, err
		}
		if next.positive || next.task != nil || next.ref.MatchCycle+1 >= cycles {
			decision = next
			break
		}
		if !retainedPass {
			if err := trial.renewMatchingWrites(); err != nil {
				return nil, err
			}
		}
		if branches == nil {
			player, ok := playerByIDValue(*trial.state, trial.actor)
			if ok && player.NativeIndex != nil {
				branches = &matchingCycleBranches{selected: *player.NativeIndex}
				if b != nil {
					b.branches = branches
				}
			}
		}
		offer, err := trial.runMatchingCycleWithBranches(branches, b)
		if err != nil {
			return nil, err
		}
		if offer {
			return nil, ErrNativeSourceFrameUnavailable
		}
		if err := trial.check(); err != nil {
			return nil, err
		}
		p := trial.state.NativeSourceTurn.Events
		if !trial.canContinueCallbackRun() || len(p.Queue) == 0 || p.Queue[0].Kind != NativeSourceEventProcessMatches {
			break
		}
		// Nothing between private FIFO consumption and entry can publish
		// its idle slot images or expose this trial to a factory.
		if err := trial.beginJustFinishedPrivateEvent(); err != nil {
			return nil, err
		}
		turn, err := branches.renewTurn(trial.state.NativeSourceTurn)
		if err != nil {
			return nil, err
		}
		trial.state.NativeSourceTurn = turn
	}
	return decision, nil
}

// Squad processing and pass preparation write the selected scheduler slot and
// the callback frontier, never other players' history. Other branches came
// from ownedCallbackTrial and are still private and codec-normalized. The
// writer→codec transition at the end of each cycle is handled separately.
func (s *nativeSourceResolutionSession) renewMatchingWrites() error {
	h := s.state.NativeSourceTurn
	player, ok := playerByIDValue(*s.state, s.actor)
	if !ok || player.NativeIndex == nil || h.Scheduler == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(h.Scheduler.Slots) {
		return ErrNativeSourceFrameUnavailable
	}
	i := *player.NativeIndex
	// Preserve full envelope codec rejection when a required slice is nil.
	if !copyableSchedulerEnvelope(h) {
		return s.renewOwnedSourceTurn()
	}
	slot, err := ownedSourceTurnCopier.CopyReflect(reflect.ValueOf(h.Scheduler.Slots[i]))
	if err != nil {
		return err
	}
	events, err := ownedSourceTurnCopier.CopyReflect(reflect.ValueOf(h.Events))
	if err != nil {
		return err
	}
	// The whole session is speculative. Publish both privately only after both
	// codecs succeeded; all surviving slot pointers stay inside this run.
	h.Scheduler.Slots[i] = slot.Interface().(NativeSourceSchedulerSlot)
	h.Events = events.Interface().(*NativeSourceEventFrontier)
	return nil
}

// Process_Squad_Changes ran on a private normalized slot. Without deaths its
// writes are precisely the agent class/flags in normalized squads, their move
// from NewSquads to Squads, scalar TotalAgents, and the new Classes record.
// No goal, bid, sort checkpoint or history needs another ownership copy. The
// work size limit still applies to the entire changed row, not a projection.
func (s *nativeSourceResolutionSession) renewProcessedSquads() error {
	if s.ctx != context.Background() || s.state.AIObservationTrace != nil {
		return s.renewMatchingWrites()
	}
	h := s.state.NativeSourceTurn
	p, ok := playerByIDValue(*s.state, s.actor)
	if !ok || p.NativeIndex == nil || h.Scheduler == nil || *p.NativeIndex < 0 || *p.NativeIndex >= len(h.Scheduler.Slots) || !copyableSchedulerEnvelope(h) {
		return s.renewMatchingWrites()
	}
	w := h.Scheduler.Slots[*p.NativeIndex].Work
	if w == nil || len(w.AgentDeaths) != 0 || w.Squads == nil || w.NewSquads == nil {
		return s.renewMatchingWrites()
	}
	if fits, err := schedulerWorkFitsWireBound(w, maxNativeSchedulerWorkBytes); err != nil || !fits {
		return s.renewMatchingWrites()
	}
	classes, err := ownedSchedulerWorkCopier.CopyReflect(reflect.ValueOf(w.Classes))
	if err != nil {
		return s.renewMatchingWrites()
	}
	events, err := ownedSourceTurnCopier.CopyReflect(reflect.ValueOf(h.Events))
	if err != nil {
		return s.renewMatchingWrites()
	}
	w.Classes = classes.Interface().(*NativeSourceSquadClassPass)
	h.Events = events.Interface().(*NativeSourceEventFrontier)
	return nil
}
