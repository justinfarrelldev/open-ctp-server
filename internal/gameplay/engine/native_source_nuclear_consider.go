package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Diplomat::Initialize sets the actual target to -1 (diplomat.cpp503).
// Missing old history stays unknown. This scalar is data, never launch/body
// permission; positive target selection remains unavailable.
type NativeSourceNuclearState struct {
	Target            int32                          `json:"target"`
	LastConsideration *NativeSourceCallbackReference `json:"last_consideration,omitempty"`
}

func (p *NativeSourceNuclearState) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceNuclearState
	var v plain
	if len(raw) > 8<<10 {
		return fmt.Errorf("source nuclear cache exceeds bound")
	}
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	if v.Target != -1 {
		return fmt.Errorf("unsupported positive source nuclear target")
	}
	*p = NativeSourceNuclearState(v)
	return nil
}
func (read *participantValidationRead) validateNativeSourceNuclearState(row NativeDiplomaticParticipant) error {
	state, runtime := *read.state, read.runtime
	p := row.Nuclear
	if p == nil {
		return nil
	}
	if p.Target != -1 {
		return fmt.Errorf("unsupported source nuclear target")
	}
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return ErrNativeSourceFrameUnavailable
	}
	cursor, err := read.cursor(row.PlayerID)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	ref := p.LastConsideration
	if ref == nil {
		return nil
	}
	if ref.Version != rules.NativeSourceEventsVersion || ref.Actor != row.PlayerID || ref.EventActor != row.PlayerID || ref.EventKind != NativeSourceEventBeginScheduler || ref.Callback != NativeSourceCallbackConsiderNuclearWar || ref.RulesHash != state.Rules.ContentHash || ref.FrameStage != NativeSourceStageCallback || ref.FrameTurn < row.BirthTurn || ref.FrameTurn > state.Phase.Turn || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.ParticipantInvocation == 0 || ref.FrameGeneration == 0 || ref.EventSerial == 0 {
		return fmt.Errorf("unbound source nuclear consideration")
	}
	return validateNativeAllCitiesReferenceHistory(state.NativeSourceTurn, runtime, cursor, ref)
}

// ComputeNuclearLaunchTarget5077 exits before every foreign getter when both
// generated bit groups disable targeting. Absent selected fields are the real
// generated zero masks (StrategyRecord.cpp constructor), not missing history.
func nativeSourceNuclearStrategyDisabled(state State, actor string, runtime *rules.RuntimeRules) (bool, error) {
	cursor, err := nativeParticipantCursorFor(state, actor, runtime)
	if err != nil {
		return false, err
	}
	if cursor == nil || runtime == nil || runtime.NativeController == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return false, err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return false, err
	}
	bits := func(field string) (enabled, disabled bool) {
		for _, value := range strategy.Values(field) {
			enabled = enabled || value == "Enabled"
			disabled = disabled || value == "Disabled"
		}
		return
	}
	firstEnabled, firstDisabled := bits("NuclearFirstStrike")
	targetEnabled, targetDisabled := bits("NuclearTargeting")
	return firstDisabled && targetDisabled || !firstEnabled && !targetEnabled, nil
}

// Closed ComputeNuclearLaunchTarget + TargetNuclearAttack branches: zero cached
// arsenal with complete own rosters, or known-empty nuclear orders and actual
// public regards that skip every foreign target before arsenal/city reads.
// No foreign arsenal/city census, assignment or launch is inferred.
func nativeSourceClosedAINuclearInputs(state State, actor string, runtime *rules.RuntimeRules) error {
	row := nativeDiplomaticParticipantFor(&state, actor)
	if row == nil || row.Nuclear == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	cohort, err := nativeDiplomaticParticipantCohort(state)
	if err != nil {
		return err
	}
	disabled, err := nativeSourceNuclearStrategyDisabled(state, actor, runtime)
	if err != nil {
		return err
	}
	for _, other := range cohort {
		if disabled || other.ID == actor || *other.NativeIndex == 0 {
			continue
		}
		peer := diplomacy.ParticipantPeerFor(&row.Core, other.ID)
		// ComputeEffectiveRegard(HOTWAR): a declared war proves true;
		// otherwise regard > HOTWAR proves false without reading DesireWar.
		if playersAtWar(state, actor, other.ID) || peer == nil || !peer.RegardComplete || peer.Regard.Effective <= diplomacy.DiplomaticHotwarRegard {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	cursor, err := nativeParticipantCursorFor(state, actor, runtime)
	if err != nil || cursor == nil || cursor.SourceRound == nil || cursor.MapAnalysis == nil || cursor.MapAnalysis.OwnNuclearWeapons == nil || *cursor.MapAnalysis.OwnNuclearWeapons < 0 || cursor.MapAnalysis.Callback.PlayerRound != *cursor.SourceRound {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	cities, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return err
	}
	units, err := SourceActorUnitRoster(state, actor)
	if err != nil {
		return err
	}
	armies, err := SourceActorArmyRoster(state, actor)
	if err != nil {
		return err
	}
	count := *cursor.MapAnalysis.OwnNuclearWeapons
	if count == 0 {
		// TargetNuclearAttack returns before inspecting orders or the unit
		// array. Other ordinary units do not populate this source branch.
		return nil
	}
	if len(cities) != 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// ComputeNukeTargets5337(target=-1) reads PUBLIC (not effective)
	// regard, including slot0, BEFORE any foreign arsenal or city roster.
	// Prove the real early-continue for each peer; unknown is not peaceful.
	for _, other := range cohort {
		if other.ID == actor {
			continue
		}
		// GetPublicRegard1054 hard-codes MIN_REGARD for source0 on
		// either side; a generic stored total cannot override that branch.
		owner, known := playerByIDValue(state, actor)
		if !known || owner.NativeIndex == nil || *owner.NativeIndex == 0 || other.NativeIndex == nil || *other.NativeIndex == 0 {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		peer := diplomacy.ParticipantPeerFor(&row.Core, other.ID)
		if peer == nil || !peer.RegardComplete || peer.Regard.Total < diplomacy.DiplomaticColdwarRegard {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	ownedUnits := make([]Unit, 0, len(units))
	unitByID := make(map[string]Unit, len(units))
	for _, unit := range state.Units {
		if unit.OwnerID == actor {
			unitByID[unit.ID] = unit
		}
	}
	for _, id := range units {
		unit, known := unitByID[id]
		if !known {
			return ErrNativeSourceFrameUnavailable
		}
		ownedUnits = append(ownedUnits, unit)
	}
	ownedArmies := make([]Army, 0, len(armies))
	for _, army := range state.Armies {
		if army.OwnerID == actor {
			ownedArmies = append(ownedArmies, army)
		}
	}
	_, err = nativeSourceNoTargetNuclearOrders(actor, count, ownedUnits, ownedArmies, runtime)
	return err
}
