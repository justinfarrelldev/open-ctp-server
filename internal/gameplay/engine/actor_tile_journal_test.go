package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"sort"
	"testing"
)

func TestActorTileJournalSparseBranches(t *testing.T) {
	tiles := []Tile{{ID: "a", NativeCellObjects: &NativeCellObjects{Objects: []NativeCellObject{}}}, {ID: "b", Ruin: &Ruin{Profile: "old"}}}
	var journal actorTileJournal
	read, err := journal.savepoint(tiles, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	cold, e := copyJSONValue(reflect.ValueOf(tiles))
	if e != nil || !reflect.DeepEqual(read, cold.Interface()) {
		t.Fatal("cold parity", e)
	}
	first, err := journal.savepoint(read, []int{1}, false)
	if err != nil {
		t.Fatal(err)
	}
	first[1].Ruin.Profile = "first"
	second, err := journal.savepoint(first, []int{1}, false)
	if err != nil {
		t.Fatal(err)
	}
	second[1].Ruin.Profile = "second"
	if tiles[1].Ruin.Profile != "old" || first[1].Ruin.Profile != "first" || second[1].Ruin.Profile != "second" {
		t.Fatal("sibling rollback aliases")
	}
	if first[0].NativeCellObjects != read[0].NativeCellObjects {
		t.Fatal("untouched tile deeply copied")
	}
	next, err := journal.savepoint(first, nil, false)
	if err != nil || &next[0] != &first[0] {
		t.Fatal("canonical changed tile forced whole root copy", err)
	}
	first[1].Ruin.Profile = "\xff"
	next, err = journal.savepoint(first, nil, false)
	if err != nil || next[1].Ruin.Profile != "�" || first[1].Ruin.Profile != "\xff" {
		t.Fatal("noncanonical changed record", err)
	}
}

func TestActorTileJournalSpareStorageAndMaterialization(t *testing.T) {
	tiles := make([]Tile, 1, 3)
	tiles[0] = Tile{ID: "one", NativeCellObjects: &NativeCellObjects{Objects: make([]NativeCellObject, 0, 4)}}
	var journal actorTileJournal
	for _, all := range []bool{false, true} {
		got, err := journal.savepoint(tiles, nil, all)
		cold, e := copyJSONValue(reflect.ValueOf(tiles))
		if err != nil || e != nil {
			t.Fatal(err, e)
		}
		assertPublishedSliceStorage(t, "Tiles", reflect.ValueOf(got), cold)
		if !reflect.DeepEqual(got, cold.Interface()) {
			t.Fatal("codec mismatch")
		}
		if all && got[0].NativeCellObjects == tiles[0].NativeCellObjects {
			t.Fatal("unknown-write materialization lent nested storage")
		}
	}
}

func TestActorTileJournalLeaseBoundaries(t *testing.T) {
	s := phaseTailSession(t)
	s.sources.actorWriter = new(LockedActorWriter)
	s.state.Tiles = []Tile{{ID: "land", Ruin: &Ruin{Profile: "old"}}}
	trial, err := s.cloneTileReadTrial()
	if err != nil {
		t.Fatal(err)
	}
	if trial.tileReadLease == nil || &trial.state.Tiles[0] != &s.state.Tiles[0] {
		t.Fatal("missing lexical read root")
	}
	if trial.tileReadLease.matches(&actorTileJournal{}, trial.state.Tiles) {
		t.Fatal("lease crossed writer")
	}
	cold, err := trial.cloneTrial()
	if err != nil {
		t.Fatal(err)
	}
	if trial.tileReadLease != nil || cold.tileReadLease != nil || cold.state.Tiles[0].Ruin == s.state.Tiles[0].Ruin {
		t.Fatal("unknown trial retained tile ownership")
	}
	// A fresh input cannot recover a lease from identical root identity.
	s.tileReadLease = nil
	s.state.Tiles[0].Ruin.Profile = "\xff"
	next, err := s.cloneTileReadTrial()
	if err != nil || next.state.Tiles[0].Ruin.Profile != "�" {
		t.Fatal("ambiguous root bypassed codec", err)
	}
}

func TestPhysicalEventTileFootprint(t *testing.T) {
	state := State{Tiles: []Tile{{ID: "home"}, {ID: "cargo"}, {ID: "idle"}}, Units: []Unit{{TileID: "home"}, {TileID: "cargo"}}, NativeSourceTurn: &NativeSourceTurnState{Events: &NativeSourceEventFrontier{}}}
	state.NativeSourceTurn.Events.Current = &NativeSourceEvent{Kind: NativeSourceEventResetMovement}
	indices, ok := physicalEventTileIndices(state)
	if !ok || !reflect.DeepEqual(indices, []int{0, 1}) {
		t.Fatal("reset footprint", indices, ok)
	}
	state.NativeSourceTurn.Events.Current = &NativeSourceEvent{Kind: NativeSourceEventKillTile, SubjectID: "idle"}
	indices, ok = physicalEventTileIndices(state)
	if !ok || !reflect.DeepEqual(indices, []int{2}) {
		t.Fatal("KillTile footprint", indices, ok)
	}
	state.NativeSourceTurn.Events.Current.SubjectID = "missing"
	if _, ok := physicalEventTileIndices(state); ok {
		t.Fatal("unknown selector authorized sparse ownership")
	}
	state.NativeSourceTurn.Events.Current.SubjectID = "idle"
	state.Tiles[0].ID = "idle"
	if _, ok := physicalEventTileIndices(state); ok {
		t.Fatal("duplicate identity authorized sparse ownership")
	}

}

func TestActorTileReadTrialPreservesDenial(t *testing.T) {
	s := phaseTailSession(t)
	s.sources.actorWriter = new(LockedActorWriter)
	s.state.NativeSourcePreflight = true
	cold, want := s.cloneTrial()
	next, err := s.cloneTileReadTrial()
	if reflect.TypeOf(err) != reflect.TypeOf(want) || (err != nil && err.Error() != want.Error()) {
		t.Fatal("denial error changed", err, want)
	}
	if err == nil && (!next.state.NativeSourcePreflight || !reflect.DeepEqual(next.state, cold.state)) {
		t.Fatal("tile read trial laundered execution-only denial")
	}
}

func TestActorTileJournalActualKillTile(t *testing.T) {
	state, runtime := nativeCellObjectsFixture(t)
	runtime.Movement.Terrains = append(runtime.Movement.Terrains, rules.RuntimeTerrain{ID: "TERRAIN_DEAD", Cost: 100, Domains: []string{DomainLand}})
	sort.Slice(runtime.Movement.Terrains, func(i, j int) bool { return runtime.Movement.Terrains[i].ID < runtime.Movement.Terrains[j].ID })
	runtime.NativeConnectivity.Terrains = append(runtime.NativeConnectivity.Terrains, rules.NativeConnectivityTerrain{ID: "TERRAIN_DEAD", Movement: rules.NativeMoveLand})
	frozen, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	cold, err := copyOwnedStateFields(state)
	if err != nil {
		t.Fatal(err)
	}
	rest := state
	rest.Tiles = nil
	hot, err := copyOwnedStateFields(rest)
	if err != nil {
		t.Fatal(err)
	}
	var journal actorTileJournal
	hot.Tiles, err = journal.savepoint(state.Tiles, []int{0}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, trial := range []*State{&cold, &hot} {
		if err := killNativeTileInTrial(context.Background(), trial, runtime, state.Tiles[0].ID); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(cold, hot) || hot.Tiles[0].Terrain != "TERRAIN_DEAD" {
		t.Fatal("actual KillTile differs")
	}
	after, err := json.Marshal(state)
	if err != nil || !bytes.Equal(after, frozen) {
		t.Fatal("KillTile wrote parent graph", err)
	}
	if hot.Tiles[1].NativeEnvironment != state.Tiles[1].NativeEnvironment {
		t.Fatal("untouched physical tile deeply copied")
	}
}

func TestActorTileJournalMixedBatchCodecStorage(t *testing.T) {
	for n := 0; n <= 128; n++ {
		tiles := []Tile{{ID: "fixed", NativeCellObjects: &NativeCellObjects{Objects: make([]NativeCellObject, n)}}, {ID: "\xff"}}
		cold, err := copyJSONValue(reflect.ValueOf(tiles))
		if err != nil {
			t.Fatal(err)
		}
		var journal actorTileJournal
		first, lease, err := journal.fork(tiles, nil, false, nil)
		if err != nil || lease != nil {
			t.Fatal("ambiguous batch acquired lexical proof", err)
		}
		second, _, err := journal.fork(first, nil, false, lease)
		fixed, e := copyJSONValue(reflect.ValueOf(first))
		if err != nil || e != nil {
			t.Fatal(err, e)
		}
		assertPublishedSliceStorage(t, "Tiles", reflect.ValueOf(second), fixed)
		for _, writes := range [][]int{nil, {0}} {
			got, err := journal.savepoint(tiles, writes, false)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, cold.Interface()) {
				t.Fatal("mixed codec values")
			}
			assertPublishedSliceStorage(t, "Tiles", reflect.ValueOf(got), cold)
		}
	}
}

// Test adapter: direct journal tests never carry a lexical session proof.
func (j *actorTileJournal) savepoint(live []Tile, writes []int, all bool) ([]Tile, error) {
	next, _, err := j.fork(live, writes, all, nil)
	return next, err
}

func TestActorTileLeaseRevocationRetainsNilSessionErrors(t *testing.T) {
	var session *nativeSourceResolutionSession
	if _, err := session.cloneTrial(); err != ErrNativeSourceFrameUnavailable {
		t.Fatal(err)
	}
	if _, _, err := session.ownedCallbackTrial(); err != ErrNativeSourceFrameUnavailable {
		t.Fatal(err)
	}
	if _, err := session.cloneTileReadTrial(); err != ErrNativeSourceFrameUnavailable {
		t.Fatal(err)
	}
}
