package engine

import (
	"context"
	"reflect"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// LockedActorWriter belongs to one synchronous built-in actor transaction.
// Its zero value owns no branches and cannot authorize a decision.
// Read-only branches enter the base lazily at an actual callback codec copy.
// No State passed to a callback contains an ownership marker. In particular
// the writer does not trust the current revision, event or last publication.
type LockedActorWriter struct {
	decisionFrontier *BatchStateSnapshot
	base             State
	fixed            actorBranches
	tiles            actorTileJournal
	slots            schedulerSlotCertificates
	slotImages       [rules.OriginalMaxPlayers]*NativeSourceSchedulerSlot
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
		return sameActorStorage(a, b)
	}
	x, y := a.Interface().([]Tile), b.Interface().([]Tile)
	if cap(x) != len(x) || cap(y) != len(y) || len(x) != len(y) || (x == nil) != (y == nil) {
		return false
	}
	for i := range x {
		if !sameGuardTile(x[i], y[i]) {
			return false
		}
		if m, n := x[i].NativeCellObjects, y[i].NativeCellObjects; m != nil && m != n {
			// The packed codec fences each inventory at len. Unlike the wire
			// guard, a published read branch must not expose the following row.
			if cap(m.Objects) != cap(n.Objects) || !slices.Equal(m.Objects[len(m.Objects):cap(m.Objects)], n.Objects[len(n.Objects):cap(n.Objects)]) {
				return false
			}
		}
	}
	return true
}

// Only the root slice header is ours to narrow; a nested mismatch needs the
// detached codec output instead of a write into a shared record.
func actorReadHeader(live, codec reflect.Value) reflect.Value {
	if live.Kind() == reflect.Slice && live.Cap() > live.Len() && codec.Cap() == live.Len() {
		return live.Slice3(0, live.Len(), live.Len())
	}
	return live
}

// Only read branches identical to an independently owned codec fixed point
// can be lent from the transaction's live root. Record collections are handled
// by savepointRecords; changed reads, turn headers and unclassified fields
// retain the ordinary codec.
func (w *LockedActorWriter) savepointFields(state State, writes actorBranches) (State, error) {
	rest := state
	live, base, r := reflect.ValueOf(state), reflect.ValueOf(&w.base).Elem(), reflect.ValueOf(&rest).Elem()
	var shared actorBranches
	for _, f := range actorBranchFields {
		if writes&f.bit != 0 || w.fixed&f.bit == 0 {
			continue
		}
		codec := base.Field(f.index)
		if sameActorBranch(f.bit, actorReadHeader(live.Field(f.index), codec), codec) {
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
			current = actorReadHeader(current, copied)
			// A later writer can change the live value without changing its
			// codec shape. Replace the obsolete private image on a fixed read.
			if !sameActorBranch(f.bit, current, copied) {
				continue
			}
			base.Field(f.index).Set(copied)
			w.fixed |= f.bit
		} else {
			current = actorReadHeader(current, base.Field(f.index))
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
	s.observeTileReadScope()
	if s == nil || s.sources.actorWriter == nil || s.tileReadBlocked || s.ctx != context.Background() || !s.processing || s.checkRoots() != nil || s.state.NativePhysicalOrderError != nil {
		return false
	}
	if route := s.sources.lockedNativeIntent; route != nil && route.escaped {
		return false
	}
	t := s.state.AIObservationTrace
	return t == nil || t.nuclearExecution == nil && t.nativeReplyDate == nil
}

func (s *nativeSourceResolutionSession) actorRecordSavepoint(writes actorBranches, records actorRecordSet) (State, bool) {
	if !s.canUseActorSavepoint() {
		s.revokeTileReadLease()
		return State{}, false
	}
	next, lease, err := s.sources.actorWriter.recordSavepoint(*s.state, writes, records, s.tileReadLease)
	s.bindTileReadLease(lease)
	if err != nil {
		return State{}, false
	}
	return next, true
}

func (s *nativeSourceResolutionSession) cloneActorTrial(writes actorBranches) (*nativeSourceResolutionSession, error) {
	return s.cloneActorRecordTrial(writes, nil)
}
func (s *nativeSourceResolutionSession) actorCallbackTrial(writes actorBranches) (*nativeSourceResolutionSession, func() error, error) {
	return s.recordCallbackTrial(writes, nil)
}

func (s *nativeSourceResolutionSession) copyActorCallbackFields(state State, writes actorBranches) (State, error) {
	return s.copyActorRecordCallbackFields(state, writes, nil)
}
