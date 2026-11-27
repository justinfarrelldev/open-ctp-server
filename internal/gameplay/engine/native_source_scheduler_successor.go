package engine

import (
	"context"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Only the immediate successor of a successfully published owned callback can
// fork these branches. Its predecessor detached and codec-normalized the whole
// world. Nothing outside the dispatcher may run between them. This is not an ingress path for restored state.
type schedulerWrites uint8

const (
	matchingTaskWrites schedulerWrites = iota + 1
	finalMatchingWrites
	moveOrderWrites
	beginSchedulerWrites
)

func (s *nativeSourceResolutionSession) forkSchedulerSuccessor(writes schedulerWrites) *nativeSourceResolutionSession {
	return s.forkSchedulerSuccessorWithMoveCodec(writes, nil)
}

func (s *nativeSourceResolutionSession) forkSchedulerSuccessorWithMoveCodec(writes schedulerWrites, moveCodec *NativeSourceSchedulerState) *nativeSourceResolutionSession {
	if s.checkRoots() != nil || s.ctx != context.Background() || !s.processing || s.state.NativePhysicalOrderError != nil || s.state.AIObservationTrace != nil {
		return nil
	}
	next := *s.state
	trial := *s
	trial.state = &next
	switch writes {
	case beginSchedulerWrites:
		// PRE writes nuclear consideration; POST stamps negotiations traversal.
		// Primary/sort and the non-final match prefix write the turn.
		if err := trial.renewOwnedDiplomacy(); err != nil {
			return nil
		}
	case finalMatchingWrites:
		// Accepted physical continuations have additional private execution roots.
		if s.combat != nil || s.strategicComplete || s.refuelMove.ref.Callback != "" || s.bombardOrder.ref.Callback != "" {
			return nil
		}
		player, ok := playerByIDValue(next, s.actor)
		if !ok {
			return nil
		}
		if player.Controller == ControllerAI {
			// Entrench changes NativeBegin on active armies. Rush and Gaia replace
			// the economy pointer on a city/nation after cloning its contents.
			next.Armies = slices.Clone(next.Armies)
			for i := range next.Armies {
				if next.Armies[i].OwnerID == s.actor {
					next.Armies[i].NativeBegin = copyMapValue(next.Armies[i].NativeBegin)
				}
			}
			next.Cities = slices.Clone(next.Cities)
			next.Nations = slices.Clone(next.Nations)
		}
	case moveOrderWrites:
		cur := next.NativeSourceTurn.Events.Current
		if cur == nil || cur.Callback != NativeSourceCallbackMoveOrder || s.refuelMove.ref.Callback != "" {
			return nil
		}
		next.Armies = slices.Clone(next.Armies)
		a, ok := armyByID(&next, cur.SubjectID)
		if !ok {
			return nil
		}
		a.NativeBegin = copyMapValue(a.NativeBegin)
	case matchingTaskWrites: // Clear-only probe writes only the matching slot and FIFO.
	default:
		return nil
	}
	// Scheduler slots can include writer-form empty slices and bounded custom
	// codecs. Never transfer the turn as if it too were a normalized input.
	if writes == moveOrderWrites && moveCodec != nil {
		player, ok := playerByIDValue(next, s.actor)
		if !ok || player.NativeIndex == nil {
			return nil
		}
		if err := trial.renewSelectedSchedulerSlot(moveCodec, *player.NativeIndex); err != nil {
			return nil
		}
	} else if err := trial.renewOwnedSourceTurn(); err != nil {
		return nil
	}

	// Director detached the state, not the runtime. Use exactly the compiled
	// private graph the guarded callback would use, not a content-hash check.
	actual, err := runtimeRulesForState(next)
	if err != nil || actual == nil || !rules.EqualRuntimeRules(actual, s.runtime) {
		return nil
	}
	trial.runtime = actual
	return &trial
}

// Policy may call arbitrary code. Discard an offering speculative branch and
// enter the original whole-world guard BEFORE invoking that factory.
func (s *nativeSourceResolutionSession) finishOwnedMatchingDecision() (*NativeParticipantProgressAdmission, error) {
	if trial := s.forkSchedulerSuccessor(finalMatchingWrites); trial != nil {
		return s.finishMatchingProbe(trial)
	}
	return s.runUnrankedMatchingCycle()
}

func (s *nativeSourceResolutionSession) finishMatchingProbe(trial *nativeSourceResolutionSession) (*NativeParticipantProgressAdmission, error) {
	offer, err := trial.runUnrankedMatchingCycleInTrial()
	if err != nil {
		return nil, err
	}
	if !offer {
		*s.state = *trial.state
		return nil, nil
	}
	_, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return nil, err
	}
	return s.requestGuardedMatchingOffer(unchanged)
}

func (s *nativeSourceResolutionSession) clearOwnedMatchingDecision() (bool, error) {
	if trial := s.forkSchedulerSuccessor(matchingTaskWrites); trial != nil {
		handled, err := trial.runNativeSourceClearOnlyTaskInTrial()
		if err == nil && handled {
			*s.state = *trial.state
			s.clearOnlyTask, s.clearOnlyPrepared = trial.clearOnlyTask, trial.clearOnlyPrepared
		}
		return handled, err
	}
	return s.runNativeSourceClearOnlyTask()
}

// One dispatcher iteration only. These two entry kinds validate the head and
// replace the turn, but leave all other normalized producer branches alone.
type ownedSchedulerHead struct {
	turn      *NativeSourceTurnState
	kind      NativeSourceEventKind
	moveCodec *NativeSourceSchedulerState // detached task trial; valid only for the immediate MoveOrder head
}

func (p ownedSchedulerHead) matches(turn *NativeSourceTurnState, uninterrupted bool) bool {
	return uninterrupted && p.turn != nil && p.turn == turn && turn.Events.Current == nil && len(turn.Events.Queue) > 0 && turn.Events.Queue[0].Kind == p.kind
}
