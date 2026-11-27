package engine

import (
	"context"
	"reflect"
)

// LockedActorWriter belongs to one synchronous built-in actor transaction.
// Its zero value owns no branches and cannot authorize a decision.
// Read-only branches enter the base lazily at an actual callback codec copy.
// No State passed to a callback contains an ownership marker. In particular
// the writer does not trust the current revision, event or last publication.
type LockedActorWriter struct {
	base  State
	fixed actorBranches
}
type actorBranches uint16

const (
	actorNations actorBranches = 1 << iota
	actorCities
	actorArmies
	actorUnits
	actorOverlays
	actorTiles
	actorFog
	actorDiplomacy
	actorPin
	actorIntelligence
	actorControl
)

// Unlisted fields are always detached by the normal field codec.
type actorBranchField struct {
	bit   actorBranches
	index int
}

func actorField(bit actorBranches, name string) actorBranchField {
	field, ok := reflect.TypeFor[State]().FieldByName(name)
	if !ok {
		panic(name)
	}
	return actorBranchField{bit, field.Index[0]}
}

var actorBranchFields = [...]actorBranchField{
	actorField(actorNations, "Nations"),
	actorField(actorCities, "Cities"),
	actorField(actorArmies, "Armies"),
	actorField(actorUnits, "Units"),
	actorField(actorOverlays, "Overlays"),
	actorField(actorTiles, "Tiles"),
	actorField(actorFog, "Fog"),
	actorField(actorDiplomacy, "NativeDiplomacy"),
	actorField(actorPin, "Rules"),
	actorField(actorIntelligence, "NativeMapIntelligence"),
	actorField(actorControl, "AIControl"),
}

func sameActorBranch(bit actorBranches, a, b reflect.Value) bool {
	if bit != actorTiles {
		return samePhysicalValue(a, b)
	}
	x, y := a.Interface().([]Tile), b.Interface().([]Tile)
	if len(x) != len(y) || (x == nil) != (y == nil) {
		return false
	}
	for i := range x {
		if !sameGuardTile(x[i], y[i]) {
			return false
		}
	}
	return true
}

// Only read branches identical to an independently owned codec fixed point
// can be lent from the transaction's live root. Every declared write,
// changed read, turn header and unclassified field takes the normal codec.
func (w *LockedActorWriter) savepoint(state State, writes actorBranches) (State, error) {
	rest := state
	live, base, r := reflect.ValueOf(state), reflect.ValueOf(&w.base).Elem(), reflect.ValueOf(&rest).Elem()
	var shared actorBranches
	for _, f := range actorBranchFields {
		if writes&f.bit == 0 && w.fixed&f.bit != 0 && sameActorBranch(f.bit, live.Field(f.index), base.Field(f.index)) {
			r.Field(f.index).SetZero()
			shared |= f.bit
		}
	}
	next, err := copyActorSavepointFields(rest, shared)
	if err != nil {
		return State{}, err
	}
	out := reflect.ValueOf(&next).Elem()
	for _, f := range actorBranchFields {
		if writes&f.bit != 0 {
			continue
		}
		current, copied := live.Field(f.index), out.Field(f.index)
		if shared&f.bit == 0 {
			if w.fixed&f.bit != 0 || !sameActorBranch(f.bit, current, copied) {
				continue
			}
			base.Field(f.index).Set(copied)
			w.fixed |= f.bit
		}
		copied.Set(current)
	}
	return next, nil
}

func copyActorSavepointFields(rest State, shared actorBranches) (State, error) {
	if shared == 0 {
		return copyOwnedStateFields(rest)
	}
	value, err := copyJSONValue(reflect.ValueOf(rest))
	if err != nil {
		return State{}, err
	}
	return value.Interface().(State), nil
}

func (s *nativeSourceResolutionSession) canUseActorSavepoint() bool {
	if s == nil || s.sources.actorWriter == nil || s.ctx != context.Background() || !s.processing || s.checkRoots() != nil || s.state.NativePhysicalOrderError != nil {
		return false
	}
	t := s.state.AIObservationTrace
	return t == nil || t.nuclearExecution == nil && t.nativeReplyDate == nil
}

func (s *nativeSourceResolutionSession) actorSavepoint(writes actorBranches) (State, bool) {
	if !s.canUseActorSavepoint() {
		return State{}, false
	}
	next, err := s.sources.actorWriter.savepoint(*s.state, writes)
	if err != nil {
		return State{}, false
	}
	return next, true
}

func (s *nativeSourceResolutionSession) cloneActorTrial(writes actorBranches) (*nativeSourceResolutionSession, error) {
	if next, ok := s.actorSavepoint(writes); ok {
		copyAIObservationTrace(&next, *s.state)
		return s.trialWithState(next), nil
	}
	return s.cloneTrial()
}
func (s *nativeSourceResolutionSession) actorCallbackTrial(writes actorBranches) (*nativeSourceResolutionSession, func() error, error) {
	return s.callbackTrialWithCopy(runtimeRulesForState, func(state State) (State, error) {
		if next, ok := s.actorSavepoint(writes); ok {
			return next, nil
		}
		return copyOwnedStateFields(state)
	})
}
