package engine

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"strings"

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
	if nation.NativeEconomy == nil || nation.NativeEconomy.SourceProduction == nil {
		return nil
	}
	p := nation.NativeEconomy.SourceProduction
	ref := p.Callback
	cursor, err := nativeParticipantCursorFor(state, nation.NativeEconomy.OwnerID, r)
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
	if r == nil || r.CombatModifierAbsence == nil || rules.ValidateCombatModifierAbsence(r.CombatModifierAbsence) != nil {
		return false
	}
	for _, f := range r.CombatModifierAbsence.Files {
		if strings.Contains(strings.ToLower(f.Source), "beginturnproduction") {
			return false
		}
	}
	return true
}

// Player.cpp2091–2191, actual owned city order. Populated admission requires
// genuine first-pass/Place/contribution/infection history. Positive unjoined
// budget-death/SLIC branches still fail the owned trial; no annual advance.
func (s *nativeSourceResolutionSession) runProductionEvent() error {
	if s == nil || s.state == nil || s.runtime == nil {
		return ErrNativeSourceFrameUnavailable
	}
	baseline, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil {
		return ErrNativeSourceFrameUnavailable
	}
	var privateBefore State
	copyAIObservationTrace(&privateBefore, *s.state)
	copied, err := copyJSONValue(reflect.ValueOf(*s.state))
	if err != nil {
		return err
	}
	owned := copied.Interface().(State)
	copyAIObservationTrace(&owned, *s.state)
	actual, err := runtimeRulesForState(owned)
	if err != nil {
		return err
	}
	if actual == nil || !reflect.DeepEqual(*actual, *s.runtime) {
		return ErrNativeSourceFrameUnavailable
	}
	trial := *s
	trial.state, trial.runtime = &owned, actual
	actor := s.actor
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.actor != actor || s.state.NativePhysicalOrderError != nil {
		return ErrNativeSourceFrameUnavailable
	}
	if owned.NativeSourceTurn == nil || owned.NativeSourceTurn.Events == nil {
		return ErrNativeSourceFrameUnavailable
	}
	event := owned.NativeSourceTurn.Events.Current
	if event == nil || event.Kind != NativeSourceEventBeginProduction || event.Actor != actor || owned.NativeSourceTurn.Events.SelectedActor != actor || owned.NativeSourceTurn.Events.Pause != "" {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(owned, actor, NativeSourceCallbackBeginProduction)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackBeginProduction, actor); err != nil {
		return err
	}
	if !nativeProductionScriptsKnownAbsent(actual) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ids, err := nativePipelineCityOrder(owned, actor)
	if err != nil {
		return err
	}
	if len(ids) != 0 {
		if err := collectNativeSourceProduction(s.ctx, &owned, actual, actor, ref, ids); err != nil {
			return err
		}
	}
	if len(ids) == 0 {
		nation := nationForID(&owned, nationForPlayer(owned, actor))
		if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.CapitalIdentity == nil {
			return ErrNativeEconomyUnavailable
		}
		if err := validateNativePlayerCapital(owned, *nation, actual); err != nil {
			return err
		}
		ledger, _, _, err := nativeMaterialForActor(owned, actor)
		if err != nil {
			return err
		}
		if nation.FranchiseProduction < 0 || nation.FranchiseProduction > math.MaxInt32 || nation.PublicWorks < 0 || nation.PublicWorks > math.MaxInt32 {
			return ErrNativeEconomyUnavailable
		}
		surplus := 0
		if float64(nation.FranchiseProduction) > ledger.Cost {
			surplus, err = nativeReadinessIntegerCost(float64(nation.FranchiseProduction)-ledger.Cost, false)
			if err != nil {
				return err
			}
		}
		if !nation.NativeEconomy.CapitalIdentity.FirstCity {
			cost, err := nativeReadinessIntegerCost(ledger.Cost, false)
			if err != nil {
				return err
			}
			// No arbitrary annual killer may stand in for the still-unjoined positive
			// source disband/SLIC/death event chain. Definite no-kill is exact here.
			if cost > nation.FranchiseProduction {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
		}
		if surplus > math.MaxInt32-nation.PublicWorks {
			return fmt.Errorf("source franchise material pool overflow")
		}
		ledger.PercentLastTurn = 0 // mil_total0 => p0, roundedCost0, no city payment loop
		nation.PublicWorks += surplus
		nation.FranchiseProduction = 0
		nation.NativeEconomy.SourceProduction = &NativeSourceProductionState{Version: NativeSourceProductionVersion, TotalProduction: 0, Callback: ref}
	}
	nation := nationForID(&owned, nationForPlayer(owned, actor))
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := validateNativeSourceProduction(owned, *nation, actual); err != nil {
		return err
	}
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if err := s.checkRoots(); err != nil {
		return err
	}
	after, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if actor != s.actor || !bytes.Equal(baseline, after) || !reflect.DeepEqual(*actual, *s.runtime) || !reflect.DeepEqual(privateBefore.AIObservationTrace, s.state.AIObservationTrace) || s.state.NativePhysicalOrderError != nil {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = owned
	return nil
}
