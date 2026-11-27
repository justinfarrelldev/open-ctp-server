package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
)

func TestGovernorRecordSavepoint(t *testing.T) {
	s := phaseTailSession(t)
	s.sources.actorWriter = new(LockedActorWriter)
	s.state.Tiles = []Tile{{ID: "land"}}
	s.state.Cities = []City{{ID: "home", OwnerID: s.actor, Specialists: map[string]int{"p": 1}}, {ID: "foreign", OwnerID: "other", Specialists: map[string]int{"p": 2}}}
	want, err := copyOwnedStateFields(*s.state)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.copyGovernorFields(*s.state)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("codec mismatch", err)
	}
	if &got.Tiles[0] != &s.state.Tiles[0] || reflect.ValueOf(got.Cities[1].Specialists).Pointer() != reflect.ValueOf(s.state.Cities[1].Specialists).Pointer() {
		t.Fatal("did not use record savepoint")
	}
	got.Cities[0].Specialists["p"]++
	nationForID(&got, "nation-normal").NativeParticipant.Invocation++
	if s.state.Cities[0].Specialists["p"] != 1 || reflect.DeepEqual(nationForID(&got, "nation-normal"), nationForID(s.state, "nation-normal")) {
		t.Fatal("discarded trial changed world")
	}
	s.state.Cities[0].Name = "new home"
	got, err = s.copyGovernorFields(*s.state)
	if err != nil || got.Cities[0].Name != "new home" || reflect.ValueOf(got.Cities[1].Specialists).Pointer() != reflect.ValueOf(s.state.Cities[1].Specialists).Pointer() {
		t.Fatal("one changed city invalidated independent read-only record", err)
	}
	s.state.Cities[1].ID = s.state.Cities[0].ID
	got, err = s.copyGovernorFields(*s.state)
	if err != nil || &got.Tiles[0] == &s.state.Tiles[0] {
		t.Fatal("ambiguous city record identity retained shared world", err)
	}
	s.state.Cities[1].ID = "foreign"
	s.state.Units = make([]Unit, maxArmySize)
	for i := range s.state.Units {
		s.state.Units[i].TileID = "land"
	}
	s.state.Cities[0].TileID = "land"
	for _, tc := range []struct {
		controller, kind string
		shared           bool
	}{{ControllerAI, "", true}, {ControllerHuman, ProductionUnit, true}, {ControllerAI, ProductionUnit, false}} {
		for i := range s.state.Players {
			if s.state.Players[i].ID == s.actor {
				s.state.Players[i].Controller = tc.controller
			}
		}
		s.state.Cities[0].Queue = nil
		if tc.kind != "" {
			if len(s.runtime.Units) == 0 {
				t.Fatal("missing test unit")
			}
			s.state.Cities[0].Queue = []ProductionItem{{Kind: tc.kind, ID: s.runtime.Units[0].ID}}
		}
		got, err = s.copyGovernorFields(*s.state)
		if err != nil || (&got.Tiles[0] == &s.state.Tiles[0]) != tc.shared {
			t.Fatal("crowded Governor fork", tc, err)
		}
	}
}

func TestGovernorRecordCapacityMatchesColdCopy(t *testing.T) {
	for n := 1; n <= 16; n++ {
		cities := make([]City, n, n+2)
		var w LockedActorWriter
		got, err := governorRecords(&w, actorCities, cities, &w.base.Cities, func(City) bool { return false })
		if err != nil {
			t.Fatal(err)
		}
		want, err := copyJSONValue(reflect.ValueOf(cities))
		if err != nil || cap(got) != want.Cap() {
			t.Fatalf("len %d: warm cap %d, codec cap %d (%v)", n, cap(got), want.Cap(), err)
		}
	}
}

// Replay the actual entered PG97 Governor, including its publication guard.
func TestGovernorFinishCapturedSavepoint(t *testing.T) {
	path := os.Getenv("CTP_GOVERNOR_FRONTIER")
	if path == "" {
		t.Skip("requires entered Governor finish capture")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	run := func(locked bool) (State, bool) {
		var state State
		if err := json.Unmarshal(b, &state); err != nil {
			t.Fatal(err)
		}
		r, err := runtimeRulesForState(state)
		if err != nil {
			t.Fatal(err)
		}
		s := nativeSourceResolutionSession{state: &state, runtime: r, ctx: context.Background(), processing: true, purpose: nativeParticipantExecute, actor: state.NativeSourceTurn.Actor}
		if locked {
			s.sources.actorWriter = new(LockedActorWriter)
		}
		before := state
		beforeWire, err := json.Marshal(before)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.runGovernorFinishEvent(); err != nil {
			t.Fatal(err)
		}
		wire, err := json.Marshal(before)
		if err != nil || !bytes.Equal(wire, beforeWire) {
			t.Fatal("Governor changed the pre-publication world", err)
		}
		return state, &state.Tiles[0] == &before.Tiles[0]
	}
	cold, sharedCold := run(false)
	locked, sharedLocked := run(true)
	if !reflect.DeepEqual(locked, cold) || sharedCold || !sharedLocked {
		t.Fatal("Governor publication differs or scoped fork not selected")
	}
	assertPublishedSliceStorage(t, "State", reflect.ValueOf(locked), reflect.ValueOf(cold))
}

// DeepEqual checks only the visible prefix. Inspect what a caller can reach
// through each exported slice header, independently of the writer's comparer.
func assertPublishedSliceStorage(t *testing.T, path string, a, b reflect.Value) {
	switch a.Kind() {
	case reflect.Struct:
		for i := 0; i < a.NumField(); i++ {
			field := a.Type().Field(i)
			if field.IsExported() {
				assertPublishedSliceStorage(t, path+"."+field.Name, a.Field(i), b.Field(i))
			}
		}
	case reflect.Map:
		it := a.MapRange()
		for it.Next() {
			assertPublishedSliceStorage(t, fmt.Sprintf("%s[%v]", path, it.Key()), it.Value(), b.MapIndex(it.Key()))
		}
	case reflect.Interface, reflect.Pointer:
		if !a.IsNil() {
			assertPublishedSliceStorage(t, path, a.Elem(), b.Elem())
		}
	case reflect.Slice:
		if a.Cap() != b.Cap() {
			t.Errorf("%s len %d: actor cap %d, cold cap %d", path, a.Len(), a.Cap(), b.Cap())
			return
		}
		if a.Len() < a.Cap() && !reflect.DeepEqual(a.Slice(a.Len(), a.Cap()).Interface(), b.Slice(b.Len(), b.Cap()).Interface()) {
			t.Errorf("%s: different spare elements", path)
			return
		}
		a, b = a.Slice(0, a.Cap()), b.Slice(0, b.Cap())
		fallthrough
	case reflect.Array:
		switch a.Type().Elem().Kind() {
		case reflect.Slice, reflect.Array, reflect.Struct, reflect.Pointer, reflect.Interface, reflect.Map:
			for i := 0; i < a.Len(); i++ {
				assertPublishedSliceStorage(t, fmt.Sprintf("%s[%d]", path, i), a.Index(i), b.Index(i))
			}
		}
	}
}

// The research-offer codec rounds a 107-entry PG99 roster up to the next
// allocation class. Even with canonical capacity, a truncated live roster
// can still contain data that the cold callback would discard.
func TestGovernorRecordsForeignResearchOfferSpare(t *testing.T) {
	id := "advance"
	cache := cloneNativeResearchOffers(&NativeResearchOfferCache{Version: NativeResearchOfferCacheVersion, Ages: make([]uint16, 107), Offered: make([]bool, 107), LastAdvanceID: &id, ResetCount: 1})
	live := []Nation{{ID: "foreign", ResearchOffers: cache}}
	var w LockedActorWriter
	records := func() []Nation {
		t.Helper()
		got, err := governorRecords(&w, actorNations, live, &w.base.Nations, func(Nation) bool { return false })
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if records()[0].ResearchOffers != cache {
		t.Fatal("fixed foreign cache was detached")
	}
	n := len(cache.Ages)
	if cap(cache.Ages) <= n {
		t.Skip("allocator returned an exact-fit research roster")
	}
	cache.Ages[:n+1][n] = 1
	got := records()[0].ResearchOffers
	if got == cache || got.Ages[:n+1][n] != 0 || cache.Ages[:n+1][n] != 1 {
		t.Fatal("foreign record published a stale spare research age or modified its input")
	}
}
