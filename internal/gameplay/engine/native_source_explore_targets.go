package engine

import (
	"fmt"
	"slices"
)

// AddExploreTargets1901 is not robot-only. GoalElement order and the active
// class count are retained; MaxEval/MaxExec are NOT target-creation limits.
func (s *nativeSourceResolutionSession) checkExploreTargets() (bool, error) {
	ref, cursor, err := s.targetCallback(NativeSourceCallbackExploreTargets)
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
	inputs := []NativeSourcePositionGoal{}
	var explored map[[2]int]bool
	for _, element := range elements {
		if err := s.ctx.Err(); err != nil {
			return false, err
		}
		definition, known := program.Record("Goal", element.GoalID)
		if !known {
			return false, ErrNativeSourceFrameUnavailable
		}
		if !slices.Contains(definition.Record.Values("TargetType"), "Unexplored") {
			continue
		}
		count, err := nativeSourceActiveGoalCount(*s.state, s.actor, definition.Record.ID, s.runtime)
		if err != nil {
			return false, err
		}
		if count > 0 {
			continue
		}
		// This is CivilizationRecord source ordinal0, NOT source player slot0,
		// personality ordinal0, a BARBARIAN spelling, or a missing pointer default.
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
		if s.state.Topology == nil {
			return false, nil
		}
		if err := s.state.Topology.Validate(); err != nil {
			return false, err
		}
		width, height := s.state.Topology.Width, s.state.Topology.Height
		nx, ny := width/5, height/5
		if width%5 != 0 {
			nx++
		}
		if height%5 != 0 {
			ny++
		}
		if nx > maxNativeSourceGoals || ny > maxNativeSourceGoals || int64(nx)*int64(ny) > maxNativeSourceGoals {
			return false, fmt.Errorf("native source exploration cohort exceeds safe goal bound")
		}
		if explored == nil {
			explored = map[[2]int]bool{}
			// Same sticky owned gameplay exploration authority used by the native
			// trade pathfinder. Read ONLY public geometry of OWN observed handles.
			// Current movement sight, hidden terrain and foreign fog are not substitutes.
			for _, seen := range s.state.Fog {
				if seen.PlayerID != s.actor {
					continue
				}
				tile, known := tileByID(*s.state, seen.TileID)
				if !known || seen.Turn < 1 || seen.Turn > s.state.Phase.Turn {
					return false, ErrNativeSourceFrameUnavailable
				}
				explored[[2]int{tile.X, tile.Y}] = true
			}
		}
		for x := 0; x < width; x += 5 {
			for y := 0; y < height; y += 5 {
				if err := s.ctx.Err(); err != nil {
					return false, err
				}
				if !explored[[2]int{x, y}] {
					if len(inputs) == maxNativeSourceGoals {
						return false, fmt.Errorf("native source target cohort exceeds safe goal bound")
					}
					inputs = append(inputs, NativeSourcePositionGoal{TypeID: definition.Record.ID, X: x, Y: y})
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
	if err := enterNativeSourceCallback(&candidate, NativeSourceCallbackMiscTargets); err != nil {
		return false, err
	}
	if err := s.ctx.Err(); err != nil {
		return false, err
	}
	s.state.NativeSourceTurn = candidate.NativeSourceTurn
	return true, nil
}
