package engine

import (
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
	got, err = s.copyGovernorFields(*s.state)
	if err != nil || &got.Tiles[0] == &s.state.Tiles[0] {
		t.Fatal("crowded make-room retained shared world", err)
	}
}
