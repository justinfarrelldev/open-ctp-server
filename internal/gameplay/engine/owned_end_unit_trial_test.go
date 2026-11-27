package engine

import (
	"bytes"
	"context"
	"reflect"
	"testing"
)

func TestOwnedEndUnitTrialCanonicalParity(t *testing.T) {
	for _, mode := range []string{"owned", "borrowed", "unsorted", "unowned", "spare"} {
		t.Run(mode, func(t *testing.T) {
			state := establishedSlotState(t)
			runtime, err := runtimeRulesForState(state)
			if err != nil {
				t.Fatal(err)
			}
			state, err = canonicalClone(state)
			if err != nil {
				t.Fatal(err)
			}
			s := nativeSourceResolutionSession{state: &state, runtime: runtime, ctx: context.Background(), actor: state.NativeSourceTurn.Events.SelectedActor, purpose: nativeParticipantExecute, processing: true, ownsEndHandoff: true}
			s.sources.actorWriter = new(LockedActorWriter)
			if mode == "borrowed" {
				s.ctx = context.WithValue(s.ctx, struct{}{}, true)
			}
			if mode == "unowned" {
				s.ownsEndHandoff = false
			}
			if mode == "spare" {
				p := state.Tiles[0].NativeCellObjects
				objects := make([]NativeCellObject, len(p.Objects), len(p.Objects)+40)
				copy(objects, p.Objects)
				p.Objects = objects
			}
			if mode == "unsorted" {
				state.Tiles[0], state.Tiles[1] = state.Tiles[1], state.Tiles[0]
			}
			cold, err := canonicalClone(state)
			if err != nil {
				t.Fatal(err)
			}
			next, err := s.ownedEndUnitClone(state)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(next, cold) {
				t.Fatal("canonical normalization changed")
			}
			assertPublishedSliceStorage(t, "State", reflect.ValueOf(next), reflect.ValueOf(cold))
			if (&next.Tiles[0] == &state.Tiles[0]) != (mode == "owned") {
				t.Fatal("incorrect ownership boundary", mode)
			}
			// A unit-End savepoint owns all writable unit/ledger roots even when its
			// read-only physical map is retained by the enclosing handoff transaction.
			if len(next.Units) > 0 && &next.Units[0] == &state.Units[0] {
				t.Fatal("writable unit root shared")
			}
		})
	}
}

func TestOwnedEndUnitCohortLateFailure(t *testing.T) {
	state := establishedSlotState(t)
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	actor := "account-7"
	var unitID string
	for i := range state.Units {
		u := &state.Units[i]
		if u.OwnerID == actor {
			unitID = u.ID
			u.FirstMove = nativeEndFirstMove(true)
			u.Effects = append(u.Effects, Effect{ID: "fuel", Kind: EffectNoFuelThenCrash})
			u.Fuel, u.MaxFuel = 1, 1000
			if err := SetNativeUnitHealth(u, 1); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if unitID == "" {
		t.Fatal("missing genuine unit")
	}
	probe, err := canonicalClone(state)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := unitByID(probe, unitID)
	initial := u.NativeHealth.Current
	late := endNativeSourceUnit(context.Background(), &probe, u, runtime)
	if late == nil || u.NativeHealth.Current <= initial {
		t.Fatal("fixture must fail after healing", late)
	}
	cold, err := canonicalClone(state)
	if err != nil {
		t.Fatal(err)
	}
	want := endNativeSourceUnits(context.Background(), &cold, actor, runtime)
	hot, err := canonicalClone(state)
	if err != nil {
		t.Fatal(err)
	}
	before, err := CanonicalStateJSON(hot)
	if err != nil {
		t.Fatal(err)
	}
	s := nativeSourceResolutionSession{state: &hot, runtime: runtime, ctx: context.Background(), actor: actor, purpose: nativeParticipantExecute, processing: true, ownsEndHandoff: true}
	s.sources.actorWriter = new(LockedActorWriter)
	got := endNativeSourceUnitsWithClone(s.ctx, &hot, actor, runtime, s.ownedEndUnitClone)
	after, e := CanonicalStateJSON(hot)
	if got == nil || want == nil || got.Error() != want.Error() || e != nil || !bytes.Equal(before, after) || !reflect.DeepEqual(cold, hot) {
		t.Fatal("late cohort rollback", got, want, e)
	}
}

func TestOwnedEndUnitHandoffBorrowedRebound(t *testing.T) {
	run := func(owned bool) (State, int) {
		state := establishedSlotState(t)
		runtime, err := runtimeRulesForState(state)
		if err != nil {
			t.Fatal(err)
		}
		state, err = canonicalClone(state)
		if err != nil {
			t.Fatal(err)
		}
		s := nativeSourceResolutionSession{state: &state, runtime: runtime, actor: state.NativeSourceTurn.Events.SelectedActor, purpose: nativeParticipantExecute, processing: true, ownsEndHandoff: true}
		s.sources.actorWriter = new(LockedActorWriter)
		calls := 0
		borrowed := directorPublicationPoll{context.Background(), func() error {
			calls++
			if calls == 1 {
				p := state.Tiles[0].NativeCellObjects
				objects := make([]NativeCellObject, len(p.Objects), len(p.Objects)+40)
				copy(objects, p.Objects)
				p.Objects = objects
				s.ctx = context.Background()
			}
			return nil
		}}
		s.ctx = borrowed
		old := &state.Tiles[0]
		if owned {
			err = s.endHandoffUnits(borrowed, &state, s.actor, runtime)
		} else {
			err = endNativeSourceUnits(borrowed, &state, s.actor, runtime)
		}
		if err != nil {
			t.Fatal(err)
		}
		if old == &state.Tiles[0] {
			t.Fatal("rebound context lent a physical root")
		}
		return state, calls
	}
	cold, cp := run(false)
	hot, hp := run(true)
	if !reflect.DeepEqual(cold, hot) || cp != hp {
		t.Fatal("borrowed handoff changed output/poll count", cp, hp)
	}
	assertPublishedSliceStorage(t, "State", reflect.ValueOf(hot), reflect.ValueOf(cold))
}
