package engine

import (
	"bytes"
	"encoding/json"
	"testing"
)

func capturedMovementContact(t testing.TB) (*nativeSourceResolutionSession, *Unit) {
	t.Helper()
	s := capturedMoveOrderSession(t)
	u, ok := unitByID(*s.state, s.matchedMove.unitID)
	if !ok {
		t.Fatal("missing captured mover")
	}
	return s, u
}

func TestCapturedMovementContactGuard(t *testing.T) {
	s, u := capturedMovementContact(t)
	before := *u
	prepare := func(t *testing.T) *nativeSourceMovementContact {
		t.Helper()
		proof := prepareNativeSourceMovementContact(s.ctx, s.state, before, []string{s.matchedMove.toTileID}, s.runtime)
		if proof == nil {
			t.Fatal("fixture lacks joined ordinary movement contact")
		}
		return proof
	}
	t.Run("no-world-sized-wire", func(t *testing.T) {
		proof := prepare(t)
		full, err := json.Marshal(movementContactMapAndTurn(*s.state))
		if err != nil {
			t.Fatal(err)
		}
		n := len(proof.facts) + len(proof.mapAndTurn.rest)
		t.Logf("contact wire %d bytes; split guard including live goals %d; whole map/turn %d", len(proof.facts), n, len(full))
		if len(proof.facts) >= 1<<20 || n >= len(full)/2 {
			t.Fatalf("retained world-sized wire for one contact")
		}
	})
	for _, name := range []string{"unchanged", "foreign tile", "same frontier changed serial", "changed player", "retired pass replaced", "unencodable archive", "cancelled after compare"} {
		t.Run(name, func(t *testing.T) {
			proof := prepare(t)
			u.TileID = s.matchedMove.toTileID
			defer func() { *u = before }()
			ctx := s.ctx
			switch name {
			case "foreign tile":
				tile := &s.state.Tiles[len(s.state.Tiles)-1]
				old := tile.Terrain
				tile.Terrain = "dirty"
				defer func() { tile.Terrain = old }()
			case "same frontier changed serial":
				h := s.state.NativeSourceTurn.Events
				h.NextSerial++
				defer func() { h.NextSerial-- }()
			case "retired pass replaced", "unencodable archive":
				// Leave the turn, scheduler, slot and history slice headers in place.
				var history matchingHistory
				for _, slot := range s.state.NativeSourceTurn.Scheduler.Slots {
					if slot.Work != nil && len(slot.Work.MatchingHistory) > 0 && slot.Work.MatchingHistory[0] != nil {
						history = slot.Work.MatchingHistory
						break
					}
				}
				if len(history) == 0 {
					t.Fatal("missing retired pass")
				}
				old := history[0]
				history[0] = nil
				if name == "unencodable archive" {
					history[0] = &ArchivedMatchingPass{}
				}
				defer func() { history[0] = old }()
			case "changed player":
				p := &s.state.Players[0]
				old := p.Lifecycle
				p.Lifecycle += "dirty"
				defer func() { p.Lifecycle = old }()
			case "cancelled after compare":
				ctx = &inspectorCancelContext{Context: ctx}
			}
			got := proof.consume(ctx, s.state, before)
			if got != (name == "unchanged") || proof.consume(s.ctx, s.state, before) {
				t.Fatal("incorrect admission/reusable contact witness", got)
			}
		})
	}
}

// The contact proof compares wire facts, not pointer or codec-image identity.
// Exercise the projection without needing an external movement capture.
func TestMovementContactMapAndTurnWireEquivalence(t *testing.T) {
	w := &NativeSourceSchedulerWork{Matching: &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte{})}}
	s := State{Tiles: []Tile{{ID: "\xff"}}, NativeSourceTurn: &NativeSourceTurnState{Scheduler: &NativeSourceSchedulerState{Slots: []NativeSourceSchedulerSlot{{Work: w}}}}}
	wire := func() ([]byte, error) {
		return json.Marshal(struct {
			Tiles  []Tile
			Source *NativeSourceTurnState
		}{s.Tiles, s.NativeSourceTurn})
	}
	original, err := wire()
	if err != nil {
		t.Fatal(err)
	}
	guard, err := captureGuardedWorld(movementContactMapAndTurn(s), nil)
	if err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		raw, e := wire()
		equal, ge := guard.matches(movementContactMapAndTurn(s), nil)
		if (e == nil) != (ge == nil) || equal != (e == nil && bytes.Equal(raw, original)) {
			t.Fatal(equal, ge, e)
		}
	}
	s.Units = []Unit{{ID: "not part of this wire component"}}
	check()
	s.Tiles[0].ID = "\xfe"
	check() // Different invalid UTF-8, same JSON.
	w.Matching.Checkpoint = freezePassCheckpoint(nil)
	check() // null vs empty base64 string.
	w.Matching.Checkpoint = freezePassCheckpoint([]byte{})
	check()
	w.HumanSortHistory = []*ArchivedHumanSort{{}}
	check() // Marshal error, not an unchanged empty row.
}

func BenchmarkCapturedMovementContact(b *testing.B) {
	s, u := capturedMovementContact(b)
	before := *u
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := prepareNativeSourceMovementContact(s.ctx, s.state, before, []string{s.matchedMove.toTileID}, s.runtime)
		u.TileID = s.matchedMove.toTileID
		if !p.consume(s.ctx, s.state, before) {
			b.Fatal("capture denied")
		}
		*u = before
	}
}
