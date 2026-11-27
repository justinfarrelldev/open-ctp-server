package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Retained class inputs are data, not agent construction or callback authority.
// Validate historical classes against these inputs, not a later live roster.
type NativeSourceArmyClassInput struct {
	ArmyID      string   `json:"army_id"`
	TypeIDs     []string `json:"type_ids"`
	EmptyOrders bool     `json:"empty_orders"`
}

type NativeSourceSquadClassPass struct {
	Callback NativeSourceCallbackReference `json:"callback"`
	Armies   []NativeSourceArmyClassInput  `json:"armies"`
}

func (p *NativeSourceArmyClassInput) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceArmyClassInput
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceArmyClassInput(next)
	return nil
}

func (p *NativeSourceSquadClassPass) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceSquadClassPass
	var next plain
	if len(raw) > 8<<20 {
		return fmt.Errorf("source squad class inputs exceed bound")
	}
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceSquadClassPass(next)
	return nil
}

func cloneNativeSourceSquadClassPass(p *NativeSourceSquadClassPass) *NativeSourceSquadClassPass {
	if p == nil {
		return nil
	}
	next := *p
	next.Armies = slices.Clone(p.Armies)
	for i := range next.Armies {
		next.Armies[i].TypeIDs = slices.Clone(p.Armies[i].TypeIDs)
	}
	return &next
}

func nativeSourceRecordedArmyClass(ctx context.Context, input NativeSourceArmyClassInput, runtime *rules.RuntimeRules) (retail.Class, error) {
	if !physicalBodyToken(input.ArmyID) || len(input.TypeIDs) == 0 || len(input.TypeIDs) > maxArmySize || !input.EmptyOrders {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	definitions := make([]rules.RuntimeUnitDefinition, 0, len(input.TypeIDs))
	nuclear := false
	for _, id := range input.TypeIDs {
		definition, known := runtime.Unit(id)
		if !known || definition.OriginalClass == nil {
			return 0, ErrNativeSourceTurnCallbacksUnavailable
		}
		// Own the class inputs before the classifier's first borrowed Err call.
		// Runtime immutability is separately checked by the callback publisher.
		class := *definition.OriginalClass
		definition.OriginalClass = &class
		if definition.TacticalClass != nil {
			raw := *definition.TacticalClass
			definition.TacticalClass = &raw
		}
		nuclear = nuclear || class.Nuclear
		definitions = append(definitions, definition)
	}
	// CharacterizeArmy calls Unit's NO-ARGUMENT getters. Unit.cpp642/648
	// return raw DB stats; the opponent-dependent UnitData overload is not used.
	// Nuclear resets the whole characterization regardless of other members.
	// Otherwise require pinned raw stats and never borrow materialized mirrors.
	if !nuclear {
		for i := range definitions {
			raw := definitions[i].TacticalClass
			if raw == nil || rules.ValidateUnitTacticalClass(raw) != nil {
				return 0, ErrNativeSourceTurnCallbacksUnavailable
			}
			definitions[i].Attack, definitions[i].Defense = int(raw.Attack), int(raw.Defense)
		}
	}
	return retail.ClassifySourceArmyTypes(ctx, definitions)
}

func validateNativeSourceSquadClassReference(state State, actor string, ref NativeSourceCallbackReference, runtime *rules.RuntimeRules) error {
	return newNativeSchedulerReferenceValidator(state, actor, runtime).validateSquadClassReference(ref)
}

func (v *nativeSchedulerReferenceValidator) validateSquadClassReference(ref NativeSourceCallbackReference) error {
	state, actor, runtime := v.state, v.actor, v.runtime
	if ref.EventKind == NativeSourceEventBeginScheduler && ref.Callback == NativeSourceCallbackBeginScheduler {
		return v.validate(ref)
	}
	if ref.EventKind != NativeSourceEventProcessMatches || ref.Callback != NativeSourceCallbackProcessSquadChanges || ref.CallbackOrdinal != 0 || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.Actor != actor || ref.EventActor != actor || ref.FrameStage != NativeSourceStageCallback || runtime.NativeController == nil || ref.ProgramHash != runtime.NativeController.CatalogHash {
		return fmt.Errorf("unsupported source squad class callback")
	}
	present, err := v.resolveCursor()
	if err != nil {
		return err
	}
	cycles, err := nativeSourceMatchingCycles(runtime)
	if err != nil {
		return err
	}
	if !present || ref.NativeIdentityHash != v.identity || ref.PlayerRound < 1 || ref.PlayerRound > v.round || ref.MatchCycle < 0 || ref.MatchCycle >= cycles || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > v.invocation || ref.FrameTurn < v.birthTurn || ref.FrameTurn > state.Phase.Turn || ref.EventSerial == 0 || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial || ref.FrameGeneration == 0 || ref.FrameGeneration > state.NativeSourceTurn.Generation {
		return fmt.Errorf("unbound source squad class clock")
	}
	return nil
}

func (read schedulerInputRead) validateSquadChangeGoals(state State, actor string, r *rules.RuntimeRules, goals []NativeSourceGoal, work *NativeSourceSchedulerWork) error {
	// No callbacks or writes during this actor's ordered goal scan.
	refs := newNativeSchedulerReferenceValidator(state, actor, r)
	prep := &nativeExploreStaticPreparation{runtime: r, rulesHash: state.Rules.ContentHash}
	for _, goal := range goals {
		if !nativeSourceUnrankedGoal(goal) {
			var err error
			switch e := goal.Evaluation; {
			case e != nil && e.Explore != nil:
				// The slot reader checked this same Explore row, unless a
				// higher-priority Hut branch consumed it instead. A borrowed
				// poll can change either the row or its live callback.
				if read == schedulerNeedsCheck || e.Hut != nil {
					err = validateNativeSourceExploreDecisionWithRefs(goal, prep, refs)
				}
			case e != nil && e.Hut != nil:
				err = validateNativeSourceHutDecision(goal, prep, refs)
			case e != nil && e.City != nil:
				err = prep.validateCityEvaluation(goal, refs)
			default:
				err = validateNativeSourceSettlementEvaluationWithRefs(goal, prep, refs)
			}
			if err != nil {
				return err
			}
		}
		if goal.Evaluation.Unavailable == "unjoined-city-map" && !nativeSourceCityEvaluationPrecedesCurrentAgents(goal.Evaluation.Callback, work) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return nil
}

// Both entry paths (primaryRosterAdmission and admitMatchCallback) just read
// the live callback under complete turn admission. No factory or write takes
// place before the first squad mutation below. A borrowed context, however,
// can change the world at a poll, so keep both original live checks for it.
func (s *nativeSourceResolutionSession) processSquadsAtCurrentCallback(ref NativeSourceCallbackReference) error {
	borrowed := s.ctx != context.Background() // capture before the first poll
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeSourceSquadClassReference(*s.state, s.actor, ref, s.runtime); err != nil {
		return err
	}
	if borrowed {
		if err := ValidateNativeSourceCallbackReference(*s.state, ref, ref.Callback, s.actor); err != nil {
			return err
		}
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	slot := &s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	work := slot.Work
	if work == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	moved := nativeSourceMovedCycles(s.actor, work, ref)
	if moved && len(work.NewSquads) != 0 {
		birth := nativeSourceRuinFollowupBirth(work, work.Matching)
		if !nativeSourceRuinFollowupCycle(work.Matching.Callback, ref, birth) || len(work.NewSquads) != 1 || work.NewSquads[0].ID != birth.ArmyID {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	if (len(work.Matches) != 0 || work.CommittedAgents != 0) && !batchOwnsRound(work, ref) && !(ref.Callback == NativeSourceCallbackBeginScheduler && work.Matching != nil && work.Matching.Batch != nil) && !(work.Matching != nil && work.Matching.NoMatch && work.CommittedAgents == 0) && !nativeSourceMatchingFounded(*s.state, s.actor, work) && !nativeSourceClearOnlyCycles(*s.state, s.actor, work, ref) && !moved && !nativeSourceHumanSortedWaiting(*s.state, s.actor, work, ref) && !nativeSourceSortedWaiting(*s.state, s.actor, work, ref) && !nativeSourceHumanMatchingCycles(*s.state, s.actor, work, ref) {
		var err error
		if player.Controller == ControllerHuman && work.Matching != nil && work.Matching.Human {
			_, err = nativeSourceRetainedHumanBegin(s.ctx, *s.state, s.actor, work, ref, s.runtime)
		} else {
			err = nativeSourceRetainedCityBegin(s.ctx, *s.state, s.actor, work, ref, s.runtime)
		}
		if err != nil {
			return fmt.Errorf("retained squads actor=%s round=%d invocation=%d callback=%s: %w", s.actor, ref.PlayerRound, ref.ParticipantInvocation, ref.Callback, err)
		}
	}
	read := schedulerNeedsCheck
	if !borrowed {
		read = schedulerAlreadyChecked
	}
	if err := read.validateSquadChangeGoals(*s.state, s.actor, s.runtime, slot.Goals, work); err != nil {
		return err
	}
	deaths, err := validateNativeSourceAgentDeaths(*s.state, s.actor, work, s.runtime)
	if err != nil {
		return err
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if borrowed {
		if err := ValidateNativeSourceCallbackReference(*s.state, ref, ref.Callback, s.actor); err != nil {
			return err
		}
	}
	if len(deaths) != 0 {
		if err := removeNativeSourceDeadSquadsData(work, ref, deaths); err != nil {
			return err
		}
	}
	all := append(append([]retail.AllocationSquad{}, work.Squads...), work.NewSquads...)
	if len(all) == 0 {
		work.TotalAgents = 0
		if len(work.AgentDeaths) > 0 {
			work.installProcessedSquadClasses(&NativeSourceSquadClassPass{Callback: ref, Armies: []NativeSourceArmyClassInput{}}, !borrowed)
		}
		return nil
	}
	units := make(map[string]Unit)
	armies := make(map[string]Army)
	for _, unit := range s.state.Units {
		if unit.OwnerID == s.actor {
			units[unit.ID] = unit
		}
	}
	for _, army := range s.state.Armies {
		if army.OwnerID == s.actor {
			armies[army.ID] = army
		}
	}
	pass := &NativeSourceSquadClassPass{Callback: ref, Armies: []NativeSourceArmyClassInput{}}
	for i := range all {
		if err := s.check(); err != nil {
			return err
		}
		squad := &all[i]
		army, known := armies[squad.ID]
		if !known || len(squad.Agents) != 1 || squad.Agents[0].ID != army.ID || !nativeArmyOrdersKnownEmpty(army) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		input := NativeSourceArmyClassInput{ArmyID: army.ID, TypeIDs: []string{}, EmptyOrders: true}
		for _, id := range army.UnitIDs {
			unit, known := units[id]
			if !known || unit.ArmyID != army.ID || unit.TransportID != "" || unit.InSpace && !sourceOrbitalMember(*s.state, unit, &army) {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			input.TypeIDs = append(input.TypeIDs, unit.TypeID)
		}
		class, err := nativeSourceRecordedArmyClass(s.ctx, input, s.runtime)
		if err != nil {
			return err
		}
		if moved && i < len(work.Squads) && class != squad.Agents[0].Class {
			// Process_Squad_Changes would remove and rebuild this squad's plans.
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		squad.Agents[0].Class = class
		if ref.Callback == NativeSourceCallbackBeginScheduler {
			squad.Agents[0].Executable = true // actual Reset_Squad_Execution follows
		}
		squad.Agents[0].NeedsOrders = true // actual retained source queue empty
		// Compute_Squad_Class does NOT compute CTPAgent cached strength. It
		// remains constructor0 and cannot satisfy a positive-force match.
		pass.Armies = append(pass.Armies, input)
	}
	work.Squads, work.NewSquads = all, []retail.AllocationSquad{}
	work.TotalAgents = int32(len(all)) // one CTPAgent per squad, NOT unit count
	work.installProcessedSquadClasses(pass, !borrowed)
	return nil
}
