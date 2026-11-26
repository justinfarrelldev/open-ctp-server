package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Canonical Player scheduling fields, separate from Nation.GovernmentID (the
// actual current government). Nil old schedules are unknown, never inferred
// from the current government. Only real selected birth establishes change_round=-1.
type NativeGovernmentTransitionState struct {
	Version              string                         `json:"version"`
	OwnerID              string                         `json:"owner_id"`
	RulesHash            string                         `json:"rules_hash"`
	TargetGovernmentID   string                         `json:"target_government_id"`
	ChangeRound          int32                          `json:"change_round"`
	ChangedThisTurn      bool                           `json:"changed_this_turn"`
	LastBegin            *NativeSourceCallbackReference `json:"last_begin,omitempty"`
	ScienceBeforeAnarchy *int                           `json:"science_before_anarchy,omitempty"`
}

func (p *NativeGovernmentTransitionState) UnmarshalJSON(raw []byte) error {
	type plain NativeGovernmentTransitionState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != rules.NativeGovernmentTransitionsVersion || next.ChangeRound < -1 || next.OwnerID == "" || next.RulesHash == "" || next.TargetGovernmentID == "" || next.ScienceBeforeAnarchy != nil && (*next.ScienceBeforeAnarchy < 0 || *next.ScienceBeforeAnarchy > 100) {
		return fmt.Errorf("invalid source government schedule")
	}
	*p = NativeGovernmentTransitionState(next)
	return nil
}
func cloneNativeGovernmentTransition(p *NativeGovernmentTransitionState) *NativeGovernmentTransitionState {
	if p == nil {
		return nil
	}
	next := *p
	next.LastBegin = copyMapValue(p.LastBegin)
	next.ScienceBeforeAnarchy = copyMapValue(p.ScienceBeforeAnarchy)
	return &next
}
func nativeGovernmentTransitionsEnabled(r *rules.RuntimeRules) bool {
	return r != nil && r.NativeGovernmentTransitions != nil && r.NativeGovernmentTransitions.Version == rules.NativeGovernmentTransitionsVersion
}

// Player.cpp8257–8262: while already in anarchy and still waiting, changing
// the selected target updates no current government, effect, clock or RNG.
// Other branches need real ActuallySetGovernment/SLIC and remain unavailable;
// an instant legacy n.GovernmentID assignment is never a source substitute.
func applyNativeGovernmentRequest(ctx context.Context, s *State, actor string, g rules.RuntimeGovernmentDefinition, payload setGovernmentPayload, r *rules.RuntimeRules) (string, json.RawMessage, error) {
	if ctx == nil || s == nil || !nativeGovernmentTransitionsEnabled(r) {
		return "", nil, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	n := nationForID(s, nationForPlayer(*s, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.GovernmentTransition == nil {
		return "", nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeGovernmentTransition(*s, *n); err != nil {
		return "", nil, err
	}
	if g.ID == n.GovernmentID {
		return "", nil, fmt.Errorf("source government is already current")
	}
	cursor, err := nativeParticipantCursorFor(*s, actor, r)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return "", nil, ErrNativeSourceFrameUnavailable
	}
	p := n.NativeEconomy.GovernmentTransition
	if n.GovernmentID != r.NativeController.GovernmentOrder[0] {
		return applyNativeAnarchyEntry(ctx, s, actor, g, payload, r, *cursor.SourceRound)
	}
	if p.ChangeRound <= int32(*cursor.SourceRound) {
		if err := applyNativeGovernmentEnactment(ctx, s, actor, g, r); err != nil {
			return "", nil, err
		}
		encoded, _ := json.Marshal(payload)
		return EventGovernmentChanged, encoded, nil
	}
	next := cloneNativeNationEconomy(n.NativeEconomy)
	next.GovernmentTransition.TargetGovernmentID = g.ID
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	n.NativeEconomy = next
	encoded, _ := json.Marshal(payload)
	return EventGovernmentChanged, encoded, nil
}

var sourceLegacyTriggerKeyword = regexp.MustCompile(`(?i)\btrigger\b`)

// RunPlayerTriggers walks legacy PLAYER trigger segments, not just modern
// HandleEvent callbacks. Conservatively deny any legacy Trigger token anywhere
// in the complete closure (including comments/strings) until execution exists.
func nativeGovernmentPlayerTriggersAbsent(r *rules.RuntimeRules) bool {
	if !nativeSourcePlayerScriptsExclude(r, "BeginTurnGovernment") {
		return false
	}
	for _, f := range r.CombatModifierAbsence.Files {
		if sourceLegacyTriggerKeyword.MatchString(f.Source) {
			return false
		}
	}
	return true
}
func nativeSourceGovernmentInputs(s State, actor string, r *rules.RuntimeRules, round int32) error {
	if !nativeGovernmentTransitionsEnabled(r) || !nativeGovernmentPlayerTriggersAbsent(r) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	n := nationForID(&s, nationForPlayer(s, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.GovernmentTransition == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeGovernmentTransition(s, *n); err != nil {
		return err
	}
	p := n.NativeEconomy.GovernmentTransition
	if p.ChangeRound == round && p.TargetGovernmentID != n.GovernmentID {
		target, known := r.Government(p.TargetGovernmentID)
		if !known {
			return ErrNativeSourceFrameUnavailable
		}
		_, err := nativeGovernmentEnactmentInputs(&s, actor, target, r)
		return err
	}
	return nil
}
func (s *nativeSourceResolutionSession) runGovernmentBeginEvent() error {
	trial, checkOwned, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !s.processing || (trial.state.AIObservationTrace != nil && trial.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackBeginGovernment)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*trial.state, ref, NativeSourceCallbackBeginGovernment, s.actor); err != nil {
		return err
	}
	if err := nativeSourceGovernmentInputs(*trial.state, s.actor, s.runtime, ref.PlayerRound); err != nil {
		return err
	}
	n := nationForID(trial.state, nationForPlayer(*trial.state, s.actor))
	p := n.NativeEconomy.GovernmentTransition
	if p.ChangeRound == ref.PlayerRound && p.TargetGovernmentID != n.GovernmentID {
		target, known := trial.runtime.Government(p.TargetGovernmentID)
		if !known {
			return ErrNativeSourceFrameUnavailable
		}
		if err := applyNativeGovernmentEnactment(trial.ctx, trial.state, s.actor, target, trial.runtime); err != nil {
			return err
		}
		n = nationForID(trial.state, nationForPlayer(*trial.state, s.actor))
		p = n.NativeEconomy.GovernmentTransition
	}
	// Same-current returns without reenactment; no-due clears the flag.
	p.ChangedThisTurn = p.ChangeRound == ref.PlayerRound
	p.LastBegin = &ref
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := validateNativeGovernmentTransition(*trial.state, *n); err != nil {
		return err
	}
	if err := checkOwned(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func validateNativeGovernmentTransition(s State, n Nation) error {
	return validateNativeGovernmentTransitionPrepared(s, n, nil)
}

func validateNativeGovernmentTransitionPrepared(s State, n Nation, prepared *stateValidationRules) error {
	if n.NativeEconomy == nil || n.NativeEconomy.GovernmentTransition == nil {
		return nil
	}
	p := n.NativeEconomy.GovernmentTransition
	r, err := validationRuntime(s, prepared, false)
	if err != nil {
		return err
	}
	if !nativeGovernmentTransitionsEnabled(r) || p.Version != rules.NativeGovernmentTransitionsVersion || p.OwnerID != n.NativeEconomy.OwnerID || p.RulesHash != s.Rules.ContentHash || p.ChangeRound < -1 || p.ScienceBeforeAnarchy != nil && (*p.ScienceBeforeAnarchy < 0 || *p.ScienceBeforeAnarchy > 100) {
		return fmt.Errorf("unbound source government schedule")
	}
	if _, known := r.Government(p.TargetGovernmentID); !known {
		return fmt.Errorf("source government target unavailable")
	}
	// LastBegin is actual retained callback history, not a completion/admission
	// flag. Scheduling writers may update the target without changing it.
	if p.LastBegin != nil {
		ref := p.LastBegin
		cursor, err := nativeParticipantCursorFor(s, p.OwnerID, r)
		if err != nil || cursor == nil || cursor.SourceRound == nil {
			return ErrNativeSourceFrameUnavailable
		}
		if ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != s.Rules.ContentHash || ref.Actor != p.OwnerID || ref.EventActor != ref.Actor || ref.EventKind != NativeSourceEventBeginGovernment || ref.Callback != NativeSourceCallbackBeginGovernment || ref.FrameStage != NativeSourceStageCallback || ref.FrameTurn < n.NativeEconomy.CreatedTurn || ref.FrameTurn > s.Phase.Turn || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.ParticipantInvocation == 0 {
			return fmt.Errorf("unbound source government begin history")
		}
		return validateNativeAllCitiesReferenceHistory(s.NativeSourceTurn, r, cursor, ref)
	}
	return nil
}
