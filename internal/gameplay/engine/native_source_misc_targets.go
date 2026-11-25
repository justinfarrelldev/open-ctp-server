package engine

import (
	"fmt"
	"slices"
)

// AddMiscMapTargets2061: retained GoalElement/type order, active-only counts,
// actual civilization DB0 exclusion, x-outer/y-inner, choke BEFORE hut. AI031
// only attaches hut positives to GoodyHut-enabled definitions. MaxEval/Exec do
// not bound this creation stage. No unobserved global hut/choke scan is used.
func (s *nativeSourceResolutionSession) checkMiscTargets() (bool, error) {
	ref, cursor, err := s.targetCallback(NativeSourceCallbackMiscTargets)
	if err != nil || cursor == nil {
		return false, err
	}
	if err := validateNativeSourceSchedulerState(*s.state, s.runtime); err != nil {
		return false, err
	}
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return false, err
	}
	strategy, err := program.Strategy(cursor.CurrentStrategy.Base, cursor.CurrentStrategy.Overlays)
	if err != nil {
		return false, err
	}
	elements, err := strategy.Goals()
	if err != nil {
		return false, err
	}
	type family struct {
		id         string
		choke, hut bool
	}
	families := []family{}
	for _, element := range elements {
		if err := s.ctx.Err(); err != nil {
			return false, err
		}
		definition, known := program.Record("Goal", element.GoalID)
		if !known {
			return false, ErrNativeSourceFrameUnavailable
		}
		types := definition.Record.Values("TargetType")
		choke, hut := slices.Contains(types, "ChokePoint"), slices.Contains(types, "GoodyHut")
		if !choke && !hut {
			continue
		}
		count, err := nativeSourceActiveGoalCount(*s.state, s.actor, definition.Record.ID, s.runtime)
		if err != nil {
			return false, err
		}
		if count > 0 {
			continue
		}
		identity, err := nativeIdentityFor(*s.state, s.actor, s.runtime)
		if err != nil || identity == nil {
			return false, ErrNativeSourceFrameUnavailable
		}
		var sourceIndex *int
		for _, civ := range s.runtime.NativePersonalities.Civilizations {
			if civ.ID == identity.CivilizationID {
				sourceIndex = civ.SourceIndex
				break
			}
		}
		if sourceIndex == nil {
			return false, nil
		}
		if *sourceIndex == 0 {
			continue
		}
		families = append(families, family{definition.Record.ID, choke, hut})
	}
	inputs := []NativeSourcePositionGoal{}
	if len(families) > 0 {
		wantChokes, wantHuts := false, false
		for _, f := range families {
			wantChokes = wantChokes || f.choke
			wantHuts = wantHuts || f.hut
		}
		facts, err := s.observedMiscTargets(wantChokes, wantHuts)
		if err != nil {
			return false, err
		}
		for _, f := range families {
			for _, fact := range facts {
				if err := s.ctx.Err(); err != nil {
					return false, err
				}
				for _, contributes := range []bool{f.choke && fact.Choke, f.hut && fact.Hut} {
					if contributes {
						if len(inputs) == maxNativeSourceGoals {
							return false, fmt.Errorf("source misc target cohort exceeds safe bound")
						}
						inputs = append(inputs, NativeSourcePositionGoal{TypeID: f.id, X: fact.X, Y: fact.Y})
					}
				}
			}
		}
	}
	candidate := *s.state
	handler := *s
	handler.state = &candidate
	handler.processing = true
	if err := handler.appendSourcePositionGoals(ref, inputs); err != nil {
		return false, err
	}
	nextSequence := candidate.NativeSourceTurn.Scheduler.NextGoalSequence
	attack, _ := program.Record("Goal", nativeFieldAttackGoal)
	if err := handler.refreshNativeFieldObjective(ref, elements, attack); err != nil {
		return false, err
	}
	if candidate.NativeSourceTurn.Scheduler.NextGoalSequence != nextSequence {
		if err := validateNativeSourceSchedulerState(candidate, s.runtime); err != nil {
			return false, err
		}
	}
	if err := enterNativeSourceCallback(&candidate, NativeSourceCallbackBeginSales); err != nil {
		return false, err
	}
	if err := s.ctx.Err(); err != nil {
		return false, err
	}
	s.state.NativeSourceTurn = candidate.NativeSourceTurn
	return true, nil
}
