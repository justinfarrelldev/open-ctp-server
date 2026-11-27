package engine

import (
	"bytes"
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

func TestParticipantRecordJournal(t *testing.T) {
	s := fixtureState()
	s.Fog = []FogObservation{{PlayerID: "player-a", TileID: "tile-a", Turn: 1}}
	s.Tiles = []Tile{{ID: "tile-a", Terrain: TerrainPlains}, {ID: "tile-b", X: 1, Terrain: TerrainPlains}}
	// Use an already normalized local frontier; both encoders must agree before reuse.
	s, err := CloneCanonicalState(s)
	if err != nil {
		t.Fatal(err)
	}
	var seq BatchSnapshotSequence
	prepare := func(s State, base *BatchStateSnapshot) *BatchStateSnapshot {
		t.Helper()
		snap, e := seq.prepare(s, &participantPublication{base: base})
		if e != nil {
			t.Fatal(e)
		}
		got, e := snap.CanonicalJSON()
		want, we := CanonicalStateJSON(s)
		if e != nil || we != nil || !bytes.Equal(got, want) {
			t.Fatalf("canonical mismatch: %v %v", e, we)
		}
		return snap
	}
	a := prepare(s, nil)
	next, err := a.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	next.Fog[0].Turn++
	b := prepare(next, a)
	if &a.tiles[0] != &b.tiles[0] {
		t.Error("rematerialized unchanged map")
	}
	if &b.state.Players[0] != &a.state.Players[0] || b.sections["players"] == nil || b.sections["players"] != a.sections["players"] {
		t.Error("rematerialized unchanged player records")
	}
	if b.state.Fog[0].Turn == a.state.Fog[0].Turn {
		t.Fatal("lost dirty fog record")
	}
	next.Tiles[0].Pollution++
	color := 42
	next.Players[0].ColorIndex = &color
	c := prepare(next, b)
	if c.tiles[0].Pollution != next.Tiles[0].Pollution || c.state.Players[0].ColorIndex == b.state.Players[0].ColorIndex {
		t.Fatal("lost changed records")
	}
	next.Tiles[0].Pollution++
	if c.tiles[0].Pollution == next.Tiles[0].Pollution {
		t.Fatal("mutable input escaped")
	}
}

func TestParticipantRecordJournalCapturedStorageSlots(t *testing.T) {
	s := capturedBatchState(t)
	var seq BatchSnapshotSequence
	a, err := seq.prepare(s, &participantPublication{})
	if err != nil {
		t.Fatal(err)
	}
	input, err := a.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	b, err := seq.prepare(input, &participantPublication{base: a})
	if err != nil {
		t.Fatal(err)
	}
	var reused int
	for i, record := range b.slotRecords {
		if record != nil && record == a.slotRecords[i] {
			reused++
		}
	}
	if reused == 0 {
		t.Fatal("rematerialized every scheduler storage record")
	}
	_, pub, err := b.PublicationWorld()
	if err != nil || pub == nil {
		t.Fatal("missing publication", err)
	}
	frontier := pub.Frontier()
	next, err := frontier.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	c, err := seq.prepare(next, &participantPublication{base: frontier})
	if err != nil {
		t.Fatal(err)
	}
	if len(frontier.slotRecords) == 0 || c.slotRecords[0] == nil || c.slotRecords[0] != frontier.slotRecords[0] {
		t.Fatal("next actor rebuilt unchanged slot record")
	}
	actual, err := c.CanonicalJSON()
	expected, e := CanonicalStateJSON(next)
	if err != nil || e != nil || !bytes.Equal(actual, expected) {
		t.Fatal("published slot wires differ", err, e)
	}
	raw, err := b.CanonicalJSON()
	want, we := CanonicalStateJSON(input)
	if err != nil || we != nil || !bytes.Equal(raw, want) {
		t.Fatal("reused wires differ", err, we)
	}
}

func TestParticipantStorageSlotRequiresExactOwnedRecords(t *testing.T) {
	s := nativeSourceCallbackCopyFixture()
	slot := &s.NativeSourceTurn.Scheduler.Slots[0]
	zero := 0.
	slot.Goals[0].SettlementValue = &zero
	src := cloneNativeSourceTurn(s.NativeSourceTurn)
	record := new(stateparts.SlotWire)
	base := BatchStateSnapshot{state: s}
	base.sealSlotRecords([]*stateparts.SlotWire{record}, src)
	p := participantPublication{base: &base}
	incoming := &src.Scheduler.Slots[0]
	if p.previousSlot(0, incoming) != record {
		t.Fatal("detached record missed")
	}
	*incoming.Goals[0].SettlementValue = math.Copysign(0, -1)
	if p.previousSlot(0, incoming) != nil {
		t.Fatal("lost sign of zero")
	}
	base.sealSlotRecords([]*stateparts.SlotWire{record}, src)
	if base.slotRecords[0] != nil {
		t.Fatal("sealed a record different from the local read")
	}
}
