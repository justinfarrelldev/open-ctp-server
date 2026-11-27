package engine

import (
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeLegacyAgreementRosterVersion = "ctp2-source-legacy-agreement-array-v1"

// Player::m_agreed is NOT ai::AgreementMatrix. Player.cpp364/663 constructs
// an empty legacy array; the native proposal protocol writes the modern matrix.
// This version supports only that genuine empty legacy array. Legacy request
// objects, owner violation checks and expiration SLIC remain unimplemented.
type NativeLegacyAgreementRoster struct {
	Version   string   `json:"version"`
	OwnerID   string   `json:"owner_id"`
	RulesHash string   `json:"rules_hash"`
	IDs       []string `json:"ids"`
}

func (p *NativeLegacyAgreementRoster) UnmarshalJSON(raw []byte) error {
	type plain NativeLegacyAgreementRoster
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != nativeLegacyAgreementRosterVersion || next.OwnerID == "" || next.RulesHash == "" || next.IDs == nil || len(next.IDs) != 0 {
		return fmt.Errorf("unsupported legacy agreement array")
	}
	*p = NativeLegacyAgreementRoster(next)
	return nil
}
func cloneNativeLegacyAgreementRoster(p *NativeLegacyAgreementRoster) *NativeLegacyAgreementRoster {
	if p == nil {
		return nil
	}
	next := *p
	if p.IDs != nil {
		next.IDs = append([]string{}, p.IDs...)
	}
	return &next
}
func nativeModernAgreementProtocol(r *rules.RuntimeRules) bool {
	return r != nil && r.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && r.DiplomaticCommandsVersion == rules.OriginalDiplomaticCommandsVersion && r.NativeDiplomaticTermsVersion == rules.NativeDiplomaticTermsVersion && nativeDiplomaticParticipantSelected(r)
}
func validateNativeLegacyAgreements(s State, n Nation) error {
	return validateNativeLegacyAgreementsPrepared(s, n, nil)
}

func validateNativeLegacyAgreementsPrepared(s State, n Nation, prepared *stateValidationRules) error {
	if n.NativeEconomy == nil || n.NativeEconomy.LegacyAgreements == nil {
		return nil
	}
	r, err := validationRuntime(s, prepared, false)
	if err != nil {
		return err
	}
	p := n.NativeEconomy.LegacyAgreements
	if !nativeModernAgreementProtocol(r) || p.Version != nativeLegacyAgreementRosterVersion || p.OwnerID != n.NativeEconomy.OwnerID || p.RulesHash != s.Rules.ContentHash || p.IDs == nil || len(p.IDs) != 0 {
		return fmt.Errorf("unbound/unsupported legacy agreement array")
	}
	return nil
}
func nativeSourceEmptyLegacyAgreementInputs(s State, actor string, r *rules.RuntimeRules) error {
	if !nativeModernAgreementProtocol(r) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	n := nationForID(&s, nationForPlayer(s, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.LegacyAgreements == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeLegacyAgreements(s, *n); err != nil {
		return err
	}
	if r.CombatModifierAbsence == nil || rules.ValidateCombatModifierAbsence(r.CombatModifierAbsence) != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, f := range r.CombatModifierAbsence.Files {
		if strings.Contains(strings.ToLower(f.Source), "beginturnagreements") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return nil
}
func (s *nativeSourceResolutionSession) runEmptyLegacyAgreementsEvent(read callbackInputRead) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	before, err := captureGuardedWorld(*s.state, s.runtime)
	if err != nil {
		return err
	}
	trial, err := s.cloneActorTrial(0)
	if err != nil {
		return err
	}
	if err := nativeSourceEmptyLegacyAgreementInputs(*trial.state, s.actor, s.runtime); err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackBeginAgreements)
	if err != nil {
		return err
	}
	if err := read.compareOriginal(s, ref, NativeSourceCallbackBeginAgreements, s.actor); err != nil {
		return err
	}
	// Player.cpp5529: reverse iteration has no entries. In particular do NOT
	// tick, expire, violate or announce modern matrix treaties in this callback.
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	same, err := before.matches(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if !same {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = *trial.state
	return nil
}
