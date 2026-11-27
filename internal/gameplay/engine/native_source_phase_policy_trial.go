package engine

import "reflect"

// Only phase tails, ComputeMotivations (including strategic selection) and
// closed StartNegotiations call this copier. Their union of writes is also the
// set that FIFO entry and these successors must renew. Capture the fixed point
// at a real full fork, never from validation, revision, or a decoded header.
// No durable ownership marker: the dispatcher consumes the result once.
type phasePolicyFork struct {
	fixed         bool
	publishedCopy bool
}

// A fixed phase remainder includes Tiles. Its proof cannot cross the same
// ownership boundaries that force the ordinary tile savepoint to detach.
func (s *nativeSourceResolutionSession) usablePhasePolicyFork(f *phasePolicyFork) *phasePolicyFork {
	if s.tileReadBlocked || s.sources.actorWriter != nil && s.sources.actorWriter.tiles.escaped {
		return nil
	}
	return f
}

func (f *phasePolicyFork) copyFields(state State) (State, error) {
	if f == nil {
		return copyOwnedStateFields(state)
	}
	if f.fixed {
		next, err := copyPhasePolicyFields(state)
		f.publishedCopy = err == nil
		return next, err
	}
	next, err := copyOwnedStateFields(state)
	if err == nil {
		f.fixed = samePhasePolicyRemainder(state, next)
		f.publishedCopy = f.fixed
	}
	return next, err
}

func samePhasePolicyRemainder(a, b State) bool {
	a.NativeDiplomacy, b.NativeDiplomacy = nil, nil
	a.NativeSourceTurn, b.NativeSourceTurn = nil, nil
	a.Nations, b.Nations = nil, nil
	// Copied separately at each original trial boundary.
	a.AIObservationTrace, b.AIObservationTrace = nil, nil
	if (a.Tiles == nil) != (b.Tiles == nil) || len(a.Tiles) != len(b.Tiles) {
		return false
	}
	for i := range a.Tiles {
		if !sameGuardTile(a.Tiles[i], b.Tiles[i]) {
			return false
		}
	}
	a.Tiles, b.Tiles = nil, nil
	if !reflect.DeepEqual(a, b) {
		return false
	}
	// Go equality alone would conflate the two signs of zero.
	guard, err := captureGuardedWorld(a, nil)
	if err != nil {
		return false
	}
	same, err := guard.matches(b, nil)
	return err == nil && same
}

type phasePolicyBranches struct {
	Diplomacy *NativeDiplomacyState
	Turn      *NativeSourceTurnState
	Nations   []Nation
}

func copyPhasePolicyFields(state State) (State, error) {
	// On failure use whole-State codec error ordering and field paths.
	branches := phasePolicyBranches{state.NativeDiplomacy, state.NativeSourceTurn, state.Nations}
	v, err := ownedStateCopier.CopyReflect(reflect.ValueOf(branches))
	if err != nil {
		return copyOwnedStateFields(state)
	}
	owned := v.Interface().(phasePolicyBranches)
	state.NativeDiplomacy, state.NativeSourceTurn, state.Nations = owned.Diplomacy, owned.Turn, owned.Nations
	return state, nil
}
