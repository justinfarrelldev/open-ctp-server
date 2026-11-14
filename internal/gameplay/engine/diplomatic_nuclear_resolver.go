package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Server-minted only in an ordinary policy queue. Apply rejects caller-carried
// references; replay binds them to the exact canonical pending source attempt.
// This reference grants no movement, resources, hostile phase or source scope.
type NativeDiplomaticNuclearQueueReference struct {
	PhaseGeneration uint64                          `json:"phase_generation"`
	TargetPlayerID  string                          `json:"target_player_id"`
	Threat          NativeDiplomaticThreatReference `json:"threat"`
}

func (r *NativeDiplomaticNuclearQueueReference) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticNuclearQueueReference
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*r = NativeDiplomaticNuclearQueueReference(next)
	return nil
}
func nativeNuclearQueueReference(a NativeDiplomaticNuclearAttempt) NativeDiplomaticNuclearQueueReference {
	return NativeDiplomaticNuclearQueueReference{PhaseGeneration: a.PhaseGeneration, TargetPlayerID: a.TargetPlayerID, Threat: a.Threat}
}
func nativeNuclearCommandID(a NativeDiplomaticNuclearAttempt) string {
	return a.Threat.ID + ":nuclear:" + strconv.FormatUint(a.PhaseGeneration, 10)
}
func currentQueuedNuclearAttempt(s State, c Command) (NativeDiplomaticNuclearAttempt, error) {
	if c.Type != CommandNuclearAttack || c.NativeDiplomaticIntent == nil {
		return NativeDiplomaticNuclearAttempt{}, ErrNativeNuclearAttackUnavailable
	}
	p := nativeParticipantPolicy(&s, c.ActorPlayerID)
	if p == nil {
		return NativeDiplomaticNuclearAttempt{}, ErrNativeNuclearAttackUnavailable
	}
	n := nativeNuclearAttemptSlot(p, c.NativeDiplomaticIntent.TargetPlayerID)
	if n < 0 {
		return NativeDiplomaticNuclearAttempt{}, ErrNativeNuclearAttackUnavailable
	}
	a := p.NuclearAttempts[n]
	var request NativeNuclearAttackRequest
	if decodePayload(c.Payload, &request) != nil || a.Status != "pending" || a.Intent == nil || nativeNuclearQueueReference(a) != *c.NativeDiplomaticIntent || c.ID != nativeNuclearCommandID(a) || request != a.Intent.Request || !nativeNuclearIntentReferencesCurrent(s, a) || !playersAtWar(s, a.PlayerID, a.TargetPlayerID) || p.PolicyPhase == nil || p.PolicyPhase.Generation != a.PhaseGeneration || p.PolicyPhase.Turn != s.Phase.Turn || a.Intent.GameID != s.DiplomaticProtocol.GameID || a.Intent.RulesHash != s.Rules.ContentHash || a.Intent.CatalogHash != s.DiplomaticProtocol.CatalogHash {
		return NativeDiplomaticNuclearAttempt{}, ErrNativeNuclearAttackUnavailable
	}
	eligible, consumed := false, false
	for _, ref := range p.PolicyPhase.Eligible {
		if ref == a.Threat {
			eligible = true
		}
	}
	for _, target := range p.PolicyPhase.ConsumedTargets {
		if target == a.TargetPlayerID {
			consumed = true
		}
	}
	if !eligible || !consumed {
		return NativeDiplomaticNuclearAttempt{}, ErrNativeNuclearAttackUnavailable
	}
	return cloneNativeNuclearAttempt(a), nil
}

type nativeNuclearExecution struct {
	attempt   NativeDiplomaticNuclearAttempt
	frame     NativeSourceExecutionFrame
	outcome   string
	protected bool
}

func executingNativeNuclearAttempt(s State, a NativeDiplomaticNuclearAttempt) bool {
	if s.NativeSourcePreflight || s.AIObservationTrace == nil || s.AIObservationTrace.nuclearExecution == nil {
		return false
	}
	e := s.AIObservationTrace.nuclearExecution
	return e.outcome == "" && reflect.DeepEqual(e.attempt, a) && ValidateNativeSourceExecutionFrame(s, e.frame, NativeSourceStagePhysicalResolution, a.PlayerID) == nil
}

// Resolve runs only INSIDE a real ordinary queued/after-current body trial whose
// private binding was installed by dispatch. A current frame alone cannot start
// a hostile command, and physical-outcomes cannot inject another flight.
func ResolveNativeDiplomaticNuclearIntents(ctx context.Context, s *State, frame NativeSourceExecutionFrame) error {
	if ctx == nil || s == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.AIObservationTrace == nil || s.AIObservationTrace.nuclearExecution == nil {
		return ErrNativeSourceFrameUnavailable
	}
	e := s.AIObservationTrace.nuclearExecution
	if frame != e.frame || !executingNativeNuclearAttempt(*s, e.attempt) {
		return ErrNativeSourceFrameUnavailable
	}
	runtime, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	event, err := executeNativeNuclearAttackContext(ctx, s, e.attempt.PlayerID, e.attempt.Intent.Request, runtime)
	if err != nil {
		return err
	}
	status := "crashed"
	if event == EventNuclearAttack {
		status = "launched"
	} else if e.protected {
		status = "fizzle"
	}
	// Expected consumption/blast callbacks were suppressed only for this exact
	// executing source ref. The actual accepted body, not a snapshot, retires it.
	p := nativeParticipantPolicy(s, e.attempt.PlayerID)
	n := nativeNuclearAttemptSlot(p, e.attempt.TargetPlayerID)
	if n < 0 || !reflect.DeepEqual(p.NuclearAttempts[n], e.attempt) {
		return ErrNativeNuclearAttackUnavailable
	}
	round := s.Phase.Turn
	p.NuclearAttempts[n].Status = status
	p.NuclearAttempts[n].EndedTurn = &round
	e.outcome = event
	if err := enterNativeSourceFrameContext(ctx, s, NativeSourceStagePhysicalOutcomes, e.attempt.PlayerID, runtime); err != nil {
		return err
	}
	recordNativeNuclearOutcome(s, p.NuclearAttempts[n])
	return ctx.Err()
}
func executeQueuedNativeDiplomaticNuclear(ctx context.Context, s *State, c Command, sources Sources) (string, error) {
	if sources.nativePreflight || sources.nativeNuclearQueue == nil || c.NativeDiplomaticIntent == nil || *sources.nativeNuclearQueue != *c.NativeDiplomaticIntent {
		return "", ErrNativeSourceFrameUnavailable
	}
	a, err := currentQueuedNuclearAttempt(*s, c)
	if err != nil {
		return "", err
	}
	frame, err := CurrentNativeSourceExecutionFrame(*s)
	if err != nil {
		return "", err
	}
	if err := ValidateNativeSourceExecutionFrame(*s, frame, NativeSourceStagePhysicalResolution, c.ActorPlayerID); err != nil {
		return "", err
	}
	if s.AIObservationTrace == nil {
		s.AIObservationTrace = &aiObservationTrace{}
	}
	if s.AIObservationTrace.nuclearExecution != nil {
		return "", ErrNativeSourceFrameUnavailable
	}
	execution := &nativeNuclearExecution{attempt: a, frame: frame}
	s.AIObservationTrace.nuclearExecution = execution
	defer func() { s.AIObservationTrace.nuclearExecution = nil }()
	if err := ResolveNativeDiplomaticNuclearIntents(ctx, s, frame); err != nil {
		return "", err
	}
	return execution.outcome, nil
}
func rejectNativeQueuedNuclear(s *State, c Command) error {
	p := nativeParticipantPolicy(s, c.ActorPlayerID)
	if p == nil || c.NativeDiplomaticIntent == nil {
		return ErrNativeNuclearAttackUnavailable
	}
	n := nativeNuclearAttemptSlot(p, c.NativeDiplomaticIntent.TargetPlayerID)
	if n < 0 {
		return ErrNativeNuclearAttackUnavailable
	}
	a := &p.NuclearAttempts[n]
	if a.Status != "pending" {
		return nil
	} // actual prior lifetime cancellation wins once.
	if nativeNuclearQueueReference(*a) != *c.NativeDiplomaticIntent || c.ID != nativeNuclearCommandID(*a) {
		return ErrNativeNuclearAttackUnavailable
	}
	round := s.Phase.Turn
	a.Status = "rejected"
	a.EndedTurn = &round
	recordNativeNuclearOutcome(s, *a)
	return recordRejectedOrderNotification(s, c)
}

func scheduleNativeDiplomaticNuclearIntents(s *State, actor string, runtime *rules.RuntimeRules, sources Sources) error {
	if !nativeSourceTurnSelected(runtime) || sources.nativePreflight || sources.nativeNuclearQueue != nil || s.NativeSourcePreflight || s.Terminal.Ended {
		return nil
	}
	p := nativeParticipantPolicy(s, actor)
	if p == nil {
		return nil
	}
	// Native player order, not canonical ID sort. Bounded by actual participant slots.
	for index := 1; index < rules.OriginalMaxPlayers; index++ {
		for n := range p.NuclearAttempts {
			a := cloneNativeNuclearAttempt(p.NuclearAttempts[n])
			if a.Status != "pending" {
				continue
			}
			target, ok := playerByIDValue(*s, a.TargetPlayerID)
			if !ok || target.NativeIndex == nil || *target.NativeIndex != index {
				continue
			}
			// Hybrid future intent waits until the actual owner conflict. No forced pass,
			// policy entry, phase consumption, resource probe or chance draw while waiting.
			if s.Phase.Mode == turns.ModeHybrid && (s.Policy.Stage != turns.StageConflict || activeActor(*s, actor) != nil) {
				continue
			}
			if s.Phase.Mode != turns.ModeSimultaneous && activeActor(*s, actor) != nil {
				continue
			}
			id := nativeNuclearCommandID(a)
			queued := false
			for _, q := range s.Policy.Queue {
				if q.CommandID == id {
					original, err := decodeQueuedCommand(turns.Command{CommandID: q.CommandID, ActorID: q.ActorID, Payload: q.Payload})
					if err != nil || original.NativeDiplomaticIntent == nil || *original.NativeDiplomaticIntent != nativeNuclearQueueReference(a) {
						return ErrNativeNuclearAttackUnavailable
					}
					queued = true
					break
				}
			}
			if queued {
				continue
			}
			ref := nativeNuclearQueueReference(a)
			body, _ := json.Marshal(a.Intent.Request)
			c := Command{SchemaVersion: CommandSchemaV1, ID: id, ActorPlayerID: actor, IdempotencyKey: id, Type: CommandNuclearAttack, Payload: body, NativeDiplomaticIntent: &ref}
			policy, err := turns.New(s.Phase.Mode, time.Second)
			if err != nil {
				return err
			}
			envelope := policyEnvelope(c, s.EventSequence+1)
			envelope.Hostile = true
			envelope.ActionClass = "hostile"
			envelope.TargetPlayerID = a.TargetPlayerID
			result, outcome, err := policy.Apply(s.AsTurnPolicyState(), envelope, time.Time{})
			if err != nil {
				if turns.Status(err) == 422 || turns.Status(err) == 409 {
					continue
				}
				return err
			} // ordinary current eligibility WAIT, not a mechanics grant.
			if outcome.Resolved {
				return fmt.Errorf("native nuclear action unexpectedly advanced ordinary round")
			}
			if err := PreflightNativeNuclearAttack(sources.context, *s, actor, a.Intent.Request); err != nil {
				if sources.context != nil && sources.context.Err() != nil {
					return sources.context.Err()
				}
				if err := rejectNativeQueuedNuclear(s, c); err != nil {
					return err
				}
				continue
			}
			if !outcome.Immediate {
				*s = s.WithTurnPolicyState(result)
				continue
			}
			// Same ordinary policy-authorized after-current physical trial. Failed body
			// effects are discarded; only a real resolver rejection is retained.
			executionSources := sources
			executionSources.nativeNuclearQueue = &ref
			trial, _, _, err := planningCommandTrial(*s, c, runtime, executionSources)
			if err != nil {
				if sources.context != nil && sources.context.Err() != nil {
					return sources.context.Err()
				}
				if err := rejectNativeQueuedNuclear(s, c); err != nil {
					return err
				}
			} else {
				*s = trial
			}
			p = nativeParticipantPolicy(s, actor)
		}
	}
	return nil
}
