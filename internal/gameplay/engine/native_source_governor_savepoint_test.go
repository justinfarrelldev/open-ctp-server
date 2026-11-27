package engine

import (
	"bytes"
	"context"
	"encoding/json"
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
}
