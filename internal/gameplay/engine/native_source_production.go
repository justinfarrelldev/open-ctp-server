package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeSourceProductionVersion = "ctp2-source-player-production-v1"

// Retained actual Player::m_total_production assignment, never a permission or
// a forecast. Written by the genuine source production body.
// Old/missing history stays unknown; a later city birth does not rewrite it.
type NativeSourceProductionState struct {
	Version         string                        `json:"version"`
	TotalProduction int32                         `json:"total_production"`
	Callback        NativeSourceCallbackReference `json:"callback"`
}

func (p *NativeSourceProductionState) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceProductionState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != NativeSourceProductionVersion {
		return fmt.Errorf("unsupported source production writer")
	}
	*p = NativeSourceProductionState(next)
	return nil
}
func validateNativeSourceProduction(state State, nation Nation, r *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: r}
	return read.validateNativeSourceProduction(nation)
}

func (read *participantValidationRead) validateNativeSourceProduction(nation Nation) error {
	state, r := *read.state, read.runtime
	if nation.NativeEconomy == nil || nation.NativeEconomy.SourceProduction == nil {
		return nil
	}
	p := nation.NativeEconomy.SourceProduction
	ref := p.Callback
	cursor, err := read.cursor(nation.NativeEconomy.OwnerID)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion ||
		p.Version != NativeSourceProductionVersion ||
		ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash ||
		ref.Actor != nation.NativeEconomy.OwnerID || ref.EventActor != ref.Actor ||
		ref.EventKind != NativeSourceEventBeginProduction || ref.Callback != NativeSourceCallbackBeginProduction ||
		ref.FrameStage != NativeSourceStageCallback || ref.FrameTurn < nation.NativeEconomy.CreatedTurn || ref.FrameTurn > state.Phase.Turn ||
		ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound ||
		ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.ParticipantInvocation == 0 {
		return fmt.Errorf("unbound source production history")
	}
	return validateNativeAllCitiesReferenceHistory(state.NativeSourceTurn, r, cursor, &ref)
}
func nativeProductionScriptsKnownAbsent(r *rules.RuntimeRules) bool {
	return nativeSourceScriptsExcludeEvent(r, "BeginTurnProduction")
}

// Player.cpp2091–2191, actual owned city order. Pay the readiness ledger
// from production including franchise income before cities spend the balance.
func (s *nativeSourceResolutionSession) productionInTrial(trial *nativeSourceResolutionSession, read callbackInputRead, scope productionWriteScope) error {
	owned, actual, actor := trial.state, trial.runtime, trial.actor
	if owned.NativeSourceTurn == nil || owned.NativeSourceTurn.Events == nil {
		return ErrNativeSourceFrameUnavailable
	}
	event := owned.NativeSourceTurn.Events.Current
	if event == nil || event.Kind != NativeSourceEventBeginProduction || event.Actor != actor || owned.NativeSourceTurn.Events.SelectedActor != actor || owned.NativeSourceTurn.Events.Pause != "" {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := trial.fifoTrialReference(NativeSourceCallbackBeginProduction)
	if err != nil {
		return err
	}
	if err := read.compareOriginal(s, ref, NativeSourceCallbackBeginProduction, actor); err != nil {
		return err
	}
	if !nativeProductionScriptsKnownAbsent(actual) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ids, err := nativePipelineCityOrder(*owned, actor)
	if err != nil {
		return err
	}
	if len(ids) != 0 {
		// fifoTrialReference admitted this exact trial. The script and city
		// order reads above do not write it. Keep the second admission at its
		// original boundary for every borrowed or escaped run.
		if s.ctx != context.Background() || trial.ctx != context.Background() || !trial.callbackDispatchAdmission().ownsSlotRead() {
			if err := ValidateNativeSourceCallbackReference(*owned, ref, NativeSourceCallbackBeginProduction, actor); err != nil {
				return err
			}
		}
		if err := collectAdmittedNativeSourceProduction(s.ctx, owned, actual, actor, ref, ids, scope); err != nil {
			return err
		}
	}
	if len(ids) == 0 {
		nation := nationForID(owned, nationForPlayer(*owned, actor))
		if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.CapitalIdentity == nil {
			return ErrNativeEconomyUnavailable
		}
		if err := validateNativePlayerCapital(*owned, *nation, actual); err != nil {
			return err
		}
		if nation.FranchiseProduction < 0 || nation.FranchiseProduction > math.MaxInt32 || nation.PublicWorks < 0 || nation.PublicWorks > math.MaxInt32 {
			return ErrNativeEconomyUnavailable
		}
		if err := applyNativeReadinessSupport(s.ctx, owned, actor, nil, actual, scope); err != nil {
			return err
		}
		if nation.PublicWorks > math.MaxInt32 {
			return fmt.Errorf("source franchise material pool overflow")
		}
		nation.FranchiseProduction = 0
		nation.NativeEconomy.SourceProduction = &NativeSourceProductionState{Version: NativeSourceProductionVersion, TotalProduction: 0, Callback: ref}
	}
	nation := nationForID(owned, nationForPlayer(*owned, actor))
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := validateNativeSourceProduction(*owned, *nation, actual); err != nil {
		return err
	}
	return nil
}
