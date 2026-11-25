package engine

import (
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeSourceRevoltVersion = "ctp2-source-empty-revolt-v1"

// Actual Player::m_num_revolted assignment, not a recomputed city count or
// permission. Unknown old state stays absent until its real callback writes.
type NativeSourceRevoltState struct {
	Version     string                        `json:"version"`
	NumRevolted int32                         `json:"num_revolted"`
	Callback    NativeSourceCallbackReference `json:"callback"`
}

func (p *NativeSourceRevoltState) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceRevoltState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != nativeSourceRevoltVersion || next.NumRevolted != 0 {
		return fmt.Errorf("unsupported source revolt history")
	}
	*p = NativeSourceRevoltState(next)
	return nil
}
func validateNativeSourceRevolt(state State, n Nation, r *rules.RuntimeRules) error {
	if n.NativeEconomy == nil || n.NativeEconomy.SourceRevolt == nil {
		return nil
	}
	p := n.NativeEconomy.SourceRevolt
	ref := p.Callback
	cursor, err := nativeParticipantCursorFor(state, n.NativeEconomy.OwnerID, r)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p.Version != nativeSourceRevoltVersion || p.NumRevolted != 0 || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.Actor != n.NativeEconomy.OwnerID || ref.EventActor != ref.Actor || ref.EventKind != NativeSourceEventAttemptRevolt || ref.Callback != NativeSourceCallbackAttemptRevolt || ref.FrameStage != NativeSourceStageCallback || ref.FrameTurn < n.NativeEconomy.CreatedTurn || ref.FrameTurn > state.Phase.Turn || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.ParticipantInvocation == 0 {
		return fmt.Errorf("unbound source revolt history")
	}
	return validateNativeAllCitiesReferenceHistory(state.NativeSourceTurn, r, cursor, &ref)
}
func nativeSourcePlayerScriptsExclude(r *rules.RuntimeRules, event string) bool {
	if r == nil || r.CombatModifierAbsence == nil || rules.ValidateCombatModifierAbsence(r.CombatModifierAbsence) != nil {
		return false
	}
	for _, f := range r.CombatModifierAbsence.Files {
		live, known := nativeSourceScriptLiveText(f.Source)
		if !known || strings.Contains(strings.ToLower(live), strings.ToLower(event)) {
			return false
		}
	}
	return true
}
func nativeSourceNonrevoltingInputs(s State, actor string, r *rules.RuntimeRules) error {
	if !nativeSourcePlayerScriptsExclude(r, "AttemptRevolt") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ids, err := nativePipelineCityOrder(s, actor)
	if err != nil {
		return err
	}
	if len(ids) != 0 {
		if r == nil || r.NativeEconomy == nil || r.NativeEconomy.Revolt == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		cursor, err := nativeParticipantCursorFor(s, actor, r)
		if err != nil {
			return err
		}
		if cursor == nil || cursor.SourceRound == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		for _, id := range ids {
			city, ok := cityByID(s, id)
			if !ok || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil || city.NativeEconomy.TurnState.UprisingPending || city.NativeEconomy.TurnState.LastBegin == nil || city.NativeEconomy.TurnState.LastBegin.PlayerRound != *cursor.SourceRound || city.Specialists["POP_SLAVE"] != 0 || city.NativeEconomy.Happiness < float64(r.NativeEconomy.Revolt.RevolutionLevel) {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			if err := validateNativeCityEconomy(s, *city, r); err != nil {
				return err
			}
		}
		// Every ShouldRevolt(0) is actually false, so no neighbor pass, RNG,
		// source owner change or goal broadcast occurs. No pending uprising.
	}
	n := nationForID(&s, nationForPlayer(s, actor))
	if n == nil || n.NativeEconomy == nil {
		return ErrNativeEconomyUnavailable
	}
	return nil
}
func (s *nativeSourceResolutionSession) runRevoltEvent() error {
	trial, checkOwned, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	if err := nativeSourceNonrevoltingInputs(*trial.state, trial.actor, trial.runtime); err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackAttemptRevolt)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*trial.state, ref, NativeSourceCallbackAttemptRevolt, trial.actor); err != nil {
		return err
	}
	n := nationForID(trial.state, nationForPlayer(*trial.state, s.actor))
	// Player.cpp4299: reset before the actual empty-roster early return. The
	// active neighbor/revolt/uprising/goal branches remain unavailable.
	n.NativeEconomy.SourceRevolt = &NativeSourceRevoltState{Version: nativeSourceRevoltVersion, Callback: ref}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := validateNativeSourceRevolt(*trial.state, *n, trial.runtime); err != nil {
		return err
	}
	if err := checkOwned(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

// PlayerEvent.cpp264–272 is literally an empty primary callback. Do not run
// Gaia::CanStartCountdown/ProcessMatches, a legacy science victory, or a year
// from here. Scripts are a separate real source branch and cannot be skipped.
func (s *nativeSourceResolutionSession) runLiteralBeginEndGameEvent() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	if !nativeSourcePlayerScriptsExclude(s.runtime, "BeginTurnEndGame") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackBeginEndGame)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackBeginEndGame, s.actor); err != nil {
		return err
	}
	return s.finishCurrentSourceEvent()
}
