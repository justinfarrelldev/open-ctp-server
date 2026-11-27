package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// ownedEndUnitClone is only selected by Player.EndTurn on the private world
// already detached by runNativeSourceEndHandoff. Units may mutate and die, so
// all non-tile roots still take the ordinary codec and normalization. The map
// is read-only to Unit.EndTurn; cold callers keep the standalone atomic clone.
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
	next, err := s.copyTileReadFields(state)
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
