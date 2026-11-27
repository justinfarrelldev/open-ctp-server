package engine

import (
	"bytes"
	"context"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Only these closed physical handlers may consume a receipt. The write set
// is selected by code, never by a command, factory or decoded save.
type physicalEventWrites uint8

const (
	armyEventWrites physicalEventWrites = iota + 1
	visionEventWrites
)

type physicalEventFork struct {
	writes        physicalEventWrites
	turn          *NativeSourceTurnState
	writer, codec *NativeSourceSchedulerState
}

func (f physicalEventFork) follows(h *NativeSourceTurnState) bool {
	if h == nil || h != f.turn || h.Events.Current != nil || len(h.Events.Queue) == 0 {
		return false
	}
	k := h.Events.Queue[0].Kind
	switch f.writes {
	case armyEventWrites:
		return k == NativeSourceEventEntrenchOrder || k == NativeSourceEventEntrenchUnit || k == NativeSourceEventBeginTurnExecute
	case visionEventWrites:
		return isVisionEvent(k)
	}
	return false
}

// Bind the exact scheduler input/output at a real cold codec fork. Its
// manual writer can have a different representation (e.g. empty overlays).
// Do not treat writer bytes, validation, or revision as a fixed point.
type physicalForkSeed struct {
	writes       physicalEventWrites
	input, codec *NativeSourceSchedulerState
}

func seedPhysicalFork(writes physicalEventWrites, input, codec State) physicalForkSeed {
	if !samePhysicalRemainder(writes, input, codec) {
		return physicalForkSeed{}
	}
	return physicalForkSeed{writes, input.NativeSourceTurn.Scheduler, codec.NativeSourceTurn.Scheduler}
}
func (s physicalForkSeed) afterWriter(h *NativeSourceTurnState) physicalEventFork {
	if !s.matchesWriter(h.Scheduler) {
		return physicalEventFork{}
	}
	return physicalEventFork{s.writes, h, h.Scheduler, s.codec}
}
func (s physicalForkSeed) matchesWriter(w *NativeSourceSchedulerState) bool {
	return s.input != nil && samePhysicalValue(reflect.ValueOf(s.input), reflect.ValueOf(w))
}

// Exchange only the named writer roots. The same projection defines the
// fixed-point comparison, codec input and installation on the successor.
type physicalWorldRegion struct {
	Turn   *NativeSourceTurnState `json:"native_source_turn,omitempty"`
	Units  []Unit                 `json:"units"`
	Cities []City                 `json:"cities"`
	Armies []Army                 `json:"armies"`
}

func (w physicalEventWrites) exchange(s *State, r physicalWorldRegion) physicalWorldRegion {
	s.NativeSourceTurn, r.Turn = r.Turn, s.NativeSourceTurn
	s.Units, r.Units = r.Units, s.Units
	switch w {
	case armyEventWrites:
		s.Armies, r.Armies = r.Armies, s.Armies
	case visionEventWrites:
		s.Cities, r.Cities = r.Cities, s.Cities
	}
	return r
}
func samePhysicalRemainder(writes physicalEventWrites, a, b State) bool {
	if writes != armyEventWrites && writes != visionEventWrites {
		return false
	}
	writes.exchange(&a, physicalWorldRegion{})
	writes.exchange(&b, physicalWorldRegion{})
	a.AIObservationTrace, b.AIObservationTrace = nil, nil
	return sameCodecWorld(a, b)
}

// Callers remove exactly the roots their savepoint detaches. Compare all
// remaining fields, including tile pointer contents and signed zeroes.
func sameCodecWorld(a, b State) bool {
	if (a.Tiles == nil) != (b.Tiles == nil) || len(a.Tiles) != len(b.Tiles) {
		return false
	}
	for i := range a.Tiles {
		if !sameGuardTile(a.Tiles[i], b.Tiles[i]) {
			return false
		}
	}
	a.Tiles, b.Tiles = nil, nil
	return samePhysicalValue(reflect.ValueOf(a), reflect.ValueOf(b))
}

// Exact value equality for the acyclic Go state graph (including unexported
// codec storage). Wire equality drops omitted fields; DeepEqual alone loses
// the sign of zero. Reject unknown kinds rather than guessing equivalence.
func samePhysicalValue(a, b reflect.Value) bool {
	return comparePhysicalValue(a, b, false)
}

// A lent actor branch is also the published result: a reader can reslice its
// exported fields up to capacity. Private codec storage is not part of that API.
func sameActorStorage(a, b reflect.Value) bool { return comparePhysicalValue(a, b, true) }

func comparePhysicalValue(a, b reflect.Value, actorStorage bool) bool {
	if a.Type() != b.Type() {
		return false
	}
	if a.Type() == reflect.TypeFor[ArchivedMatchingPass]() && a.CanInterface() && b.CanInterface() {
		// An archive's derived wire/projection metadata isn't world data.
		// Keep comparing the original typed image, including spare elements
		// when this is an actor-storage comparison rather than a codec check.
		x, y := a.Interface().(ArchivedMatchingPass), b.Interface().(ArchivedMatchingPass)
		return x.record == y.record || comparePhysicalValue(reflect.ValueOf(x.borrow()), reflect.ValueOf(y.borrow()), actorStorage)
	}
	switch a.Kind() {
	case reflect.Pointer, reflect.Interface:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		if a.Kind() == reflect.Pointer && a.Pointer() == b.Pointer() {
			return true
		}
		return comparePhysicalValue(a.Elem(), b.Elem(), actorStorage)
	case reflect.Map:
		// Codec world maps have string or integer keys. Go map lookup would
		// otherwise conflate distinct representations such as -0.0 and 0.0.
		switch a.Type().Key().Kind() {
		case reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		default:
			return false
		}
		if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return false
		}
		if a.Pointer() == b.Pointer() {
			return true
		}
		it := a.MapRange()
		for it.Next() {
			v := b.MapIndex(it.Key())
			if !v.IsValid() || !comparePhysicalValue(it.Value(), v, actorStorage) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return false
		}
		if actorStorage && a.CanInterface() {
			if a.Cap() != b.Cap() {
				return false
			}
			if a.Len() < a.Cap() {
				a, b = a.Slice(0, a.Cap()), b.Slice(0, b.Cap())
			}
		}
		if a.Pointer() == b.Pointer() {
			return true
		}
		if a.Type().Elem().Kind() == reflect.Uint8 {
			return bytes.Equal(a.Bytes(), b.Bytes())
		}
		fallthrough
	case reflect.Array:
		for i := 0; i < a.Len(); i++ {
			if !comparePhysicalValue(a.Index(i), b.Index(i), actorStorage) {
				return false
			}
		}
		return true
	case reflect.Struct:
		for i := 0; i < a.NumField(); i++ {
			if !comparePhysicalValue(a.Field(i), b.Field(i), actorStorage) {
				return false
			}
		}
		return true
	case reflect.Float32, reflect.Float64:
		return math.Float64bits(a.Float()) == math.Float64bits(b.Float())
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.String:
		return a.Equal(b)
	default:
		return false
	}
}

// The cold producer proved the untouched world is a codec fixed point. Re-run
// codecs for the complete mutable region, including still-unwritten rows:
// a preceding order can have changed their Go representation. Slices have
// the same omission tags as State. Replay cold on any codec error.
func (f *physicalEventFork) copyFields(world State) (State, bool) {
	if f == nil || (f.writes != armyEventWrites && f.writes != visionEventWrites) || f.turn == nil || world.NativeSourceTurn != f.turn || world.NativeSourceTurn.Scheduler != f.writer {
		return State{}, false
	}
	dirty := f.writes.exchange(&world, physicalWorldRegion{})
	h := *dirty.Turn
	h.Scheduler = nil
	dirty.Turn = &h
	v, err := ownedStateCopier.CopyReflect(reflect.ValueOf(dirty))
	if err != nil {
		return State{}, false
	}
	w := v.Interface().(physicalWorldRegion)
	w.Turn.Scheduler = f.codec
	f.writes.exchange(&world, w)
	copyAIObservationTrace(&world, world)
	return world, true
}

func (f *physicalEventFork) writerTurn(h *NativeSourceTurnState) *NativeSourceTurnState {
	if f == nil || f.turn == nil {
		return cloneNativeSourceTurn(h)
	}
	next := cloneSourceTurnWithoutScheduler(h)
	next.Scheduler = f.writer
	return next
}

// Match the guarded callback's independent trace and compiled rules. This
// shortcut is unavailable before any borrowed poll or non-private execution.
func (f *physicalEventFork) callbackTrial(s *nativeSourceResolutionSession) *nativeSourceResolutionSession {
	if f == nil || s.ctx != context.Background() || !s.processing || s.checkRoots() != nil || s.state.NativePhysicalOrderError != nil {
		return nil
	}
	tr := s.state.AIObservationTrace
	if tr != nil && tr.nuclearExecution != nil {
		return nil
	}
	next, ok := f.copyFields(*s.state)
	if !ok || !reflect.DeepEqual(next.AIObservationTrace, tr) {
		return nil
	}
	actual, err := runtimeRulesForState(next)
	if err != nil || actual == nil || !rules.EqualRuntimeRules(actual, s.runtime) {
		return nil
	}
	return &nativeSourceResolutionSession{state: &next, runtime: actual, actor: s.actor, ctx: context.Background(), purpose: s.purpose, processing: true}
}
