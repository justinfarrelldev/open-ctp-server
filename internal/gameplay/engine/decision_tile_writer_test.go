package engine

import (
	"reflect"
	"testing"
)

// The journal has already paid for one detached codec slab. A read must move
// that slab (not allocate another one), refresh stale records, and leave only
// immutable images in the journal. Snapshot storage is never write-owned.
func TestDecisionTilesTransferDetachedRecordsOnce(t *testing.T) {
	original := []Tile{{ID: "a", Ruin: &Ruin{Profile: "ruin"}}, {ID: "b", NativeCellObjects: &NativeCellObjects{Objects: []NativeCellObject{{ID: "old"}}}}}
	var j actorTileJournal
	if _, err := j.savepoint(original, nil, false); err != nil {
		t.Fatal(err)
	}
	original[1].NativeCellObjects.Objects[0].ID = "new"
	snapshot := cloneTileBatch(original)
	owned := j.base.rows
	sibling := j
	got := j.takeDecisionTiles(snapshot)
	if got == nil || &got[0] != &owned[0] || !sameActorStorage(reflect.ValueOf(got), reflect.ValueOf(snapshot)) {
		t.Fatal("missed tile writer or stale record")
	}
	if sibling.takeDecisionTiles(snapshot) != nil || j.takeDecisionTiles(snapshot) != nil {
		t.Fatal("transferred immutable comparison storage")
	}
	got[0].Ruin.Profile = "discarded"
	got[1].NativeCellObjects.Objects[0].ID = "discarded"
	if snapshot[0].Ruin.Profile != "ruin" || original[0].Ruin.Profile != "ruin" || snapshot[1].NativeCellObjects.Objects[0].ID != "new" || original[1].NativeCellObjects.Objects[0].ID != "new" {
		t.Fatal("writer reached snapshot or live callback")
	}
}

func TestDecisionTilesRefuseEscapeAndNonCodecImages(t *testing.T) {
	rows := []Tile{{ID: "a", NativeCellObjects: &NativeCellObjects{Objects: []NativeCellObject{}}}}
	for _, kind := range []string{"escaped", "spare", "invalid text", "different length"} {
		t.Run(kind, func(t *testing.T) {
			var j actorTileJournal
			if _, err := j.savepoint(rows, nil, false); err != nil {
				t.Fatal(err)
			}
			next := cloneTileBatch(rows)
			switch kind {
			case "escaped":
				j.escaped = true
			case "spare":
				next[0].NativeCellObjects.Objects = make([]NativeCellObject, 0, 1)
			case "invalid text":
				next[0].ID = "\xff"
			case "different length":
				next = nil
			}
			if j.takeDecisionTiles(next) != nil {
				t.Fatal("borrowed unsupported image")
			}
		})
	}
}

func TestDecisionTilesRequireNextLocalFrontier(t *testing.T) {
	state := fixtureState()
	state.Tiles = []Tile{{ID: "tile", Terrain: TerrainPlains}}
	public, err := PrepareBatchStateSnapshot(state)
	if err != nil {
		t.Fatal(err)
	}
	state, err = public.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := public.CanonicalJSON()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeBatchStateSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, frontier := range []*BatchStateSnapshot{public, restored} {
		var w LockedActorWriter
		if _, err = w.tiles.savepoint(state.Tiles, nil, false); err != nil {
			t.Fatal(err)
		}
		p := LockedParticipantPublication{accepted: &state, writes: &participantPublication{writer: &w, base: public}}
		local, err := p.PrepareObserved(new(BatchSnapshotSequence), state.Fog)
		if err != nil || local != w.decisionFrontier {
			t.Fatal("missing local decision handoff", err)
		}
		slab := &w.tiles.base.rows[0]
		bad, err := w.readDecisionOwned(frontier)
		if err != nil || &bad.Tiles[0] == slab || w.decisionFrontier != nil {
			t.Fatal("foreign same-revision frontier retained handoff", err)
		}
		bad.Tiles[0].ID = "mutated"
		again, err := w.readDecisionOwned(local)
		if err != nil || again.Tiles[0].ID != "tile" || &again.Tiles[0] == slab {
			t.Fatal("replayed stale local receipt", err)
		}
	}
}

func TestDecisionTilesReturnCompleteReadError(t *testing.T) {
	state := State{Tiles: []Tile{{ID: "one"}}, Rules: RulesPin{Definitions: []byte(`!`)}}
	snap := &BatchStateSnapshot{state: state, locked: []byte(`{}`)}
	var w LockedActorWriter
	if _, err := w.tiles.savepoint(state.Tiles, nil, false); err != nil {
		t.Fatal(err)
	}
	w.decisionFrontier = snap
	_, want := snap.ReadOwned()
	_, err := w.readDecisionOwned(snap)
	if want == nil || err == nil || reflect.TypeOf(err) != reflect.TypeOf(want) || err.Error() != want.Error() {
		t.Fatal("sparse codec changed cold error", err, want)
	}
}

func TestDecisionTilesPlanningTrialCannotReachSnapshot(t *testing.T) {
	state := capturedBatchState(t)
	if len(state.Tiles) < 2 || state.Tiles[0].NativeEnvironment == nil {
		t.Fatal("expected captured packed map")
	}
	var w LockedActorWriter
	if _, err := w.tiles.savepoint(state.Tiles, nil, false); err != nil {
		t.Fatal(err)
	}
	slab := &w.tiles.base.rows[0]
	p := LockedParticipantPublication{accepted: &state, writes: &participantPublication{writer: &w}}
	local, err := p.PrepareObserved(new(BatchSnapshotSequence), state.Fog)
	if err != nil {
		t.Fatal(err)
	}
	original, err := local.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	got, err := w.readDecisionOwned(local)
	if err != nil || &got.Tiles[0] != slab || !sameActorStorage(reflect.ValueOf(original), reflect.ValueOf(got)) {
		t.Fatal("donation changed raw world", err)
	}
	trial, err := local.planningFork(got).trial()
	if err != nil || &trial.Tiles[0] != slab {
		t.Fatal("planner did not take transferred writer", err)
	}
	// A later unrestricted factory can retain this trial indefinitely. It may
	// write even nested records that were identical when the baseline moved.
	trial.Tiles[0].NativeEnvironment.TileID = "discarded"
	again, err := local.ReadOwned()
	if err != nil || !sameActorStorage(reflect.ValueOf(original), reflect.ValueOf(again)) {
		t.Fatal("retained planning writer mutated private frontier", err)
	}
}
