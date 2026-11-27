package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// ownedEndUnitClone is only selected by Player.EndTurn on the private world
// already detached by runNativeSourceEndHandoff. Units may mutate and die, so
// the map is read-only but a fuel death can reach other actors' scheduler
// records. Cold callers keep the standalone atomic clone.
func (s *nativeSourceResolutionSession) ownedEndUnitClone(state State) (State, error) {
	if s == nil || !s.ownsEndHandoff || s.ctx != context.Background() || !s.canUseActorSavepoint() {
		s.revokeTileReadLease()
		return canonicalClone(state)
	}
	for i := 1; i < len(state.Tiles); i++ {
		if state.Tiles[i-1].ID >= state.Tiles[i].ID {
			s.revokeTileReadLease()
			return canonicalClone(state)
		}
	}
	// Strict ordering is only a sort proof, never codec/admission permission.
	if err := ValidateState(state); err != nil {
		return State{}, err
	}
	next, err := s.copyTileFields(state, nil, s.copyEndUnitFields)
	if err != nil {
		return State{}, err
	}
	// The codec can normalize IDs (for example invalid UTF-8). The sort proof
	// must cover the actual output as well as the raw input.
	for i := 1; i < len(next.Tiles); i++ {
		if next.Tiles[i-1].ID >= next.Tiles[i].ID {
			s.revokeTileReadLease()
			return canonicalClone(state)
		}
	}
	next.NativeSourcePreflight = state.NativeSourcePreflight
	if err := normalizeStateWithTileSort(&next, false); err != nil {
		return State{}, err
	}
	return next, nil
}

// Only the non-fuel cohort is a read-only scheduler consumer. Check the
// actual decoder output: do not infer which units survive from the actor's
// raw roster. Normalization sorts effects but does not create effects or
// edit scheduler records. Unit health (and all other fields) remain detached.
func (s *nativeSourceResolutionSession) copyEndUnitFields(state State) (State, error) {
	w := s.sources.actorWriter
	if w.tiles.escaped || state.AIObservationTrace != nil || state.NativeSourceTurn == nil || endUnitsCanCrash(state.Units) {
		return copyOwnedStateFields(state)
	}
	rest := state
	rest.NativeSourceTurn = nil
	next, err := copyOwnedStateFields(rest)
	if err == nil && !endUnitsCanCrash(next.Units) {
		if turn, ok := w.closedSchedulerTurn(state.NativeSourceTurn, -1); ok {
			next.NativeSourceTurn = turn
			return next, nil
		}
	}
	// A sparse copy cannot report the original marshal/decode error order.
	return copyOwnedStateFields(state)
}

func endUnitsCanCrash(units []Unit) bool {
	for i := range units {
		if hasEffect(units[i].Effects, EffectNoFuelThenCrash) {
			return true
		}
	}
	return false
}

func (s *nativeSourceResolutionSession) endHandoffUnits(ctx context.Context, state *State, actor string, runtime *rules.RuntimeRules) error {
	s.observeTileReadScope()
	prepare := canonicalClone
	// Use the context actually lent to the kernel, not s.ctx after an Err may
	// have rebound it. Likewise retain the caller's exact captured State root.
	if ctx == context.Background() && s != nil && s.state == state {
		prepare = s.ownedEndUnitClone
	}
	return endNativeSourceUnitsWithClone(ctx, state, actor, runtime, prepare)
}
