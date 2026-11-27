package engine

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// Use an actual established Huge scheduler: several foreign slots now contain
// both a retired move and a current one. Check independent receipts on hits.
func TestEstablishedSingletonMoveReplayWindow(t *testing.T) {
	path := os.Getenv("CTP_ESTABLISHED_MOVE_CAPTURE")
	if path == "" {
		t.Skip("set to established rev97 canonical world")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err = json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	type sample struct {
		binding singletonMoveBinding
		pass    *NativeSourceMatchingPass
		cp      retail.ScheduleCheckpoint
	}
	var samples []sample
	for _, slot := range state.NativeSourceTurn.Scheduler.Slots {
		w := slot.Work
		if w == nil {
			continue
		}
		passes := append([]*NativeSourceMatchingPass{}, w.MatchingHistory.rows()...)
		for _, p := range append(passes, w.Matching) {
			if p == nil || p.Move == nil || p.NoActionTail != nil {
				continue
			}
			id := nativeSourceMatchingIdentity(state, p.Callback.Actor, p.Callback)
			s, err := retail.DecodeSchedule(context.Background(), p.Checkpoint.raw, p.Digest, id)
			if err != nil {
				t.Fatal(err)
			}
			samples = append(samples, sample{singletonMoveBinding{id, p.Move.TaskID, p.Move.ArmyID, p.Paired == nil && p.RuinFollowup == nil}, p, s.Checkpoint()})
		}
	}
	if len(samples) < 13 {
		t.Fatal("capture does not exercise the established sweep")
	}
	n := testing.AllocsPerRun(2, func() {
		for _, s := range samples {
			p := s.pass
			if err := s.binding.validateTransition(p.Move.BeforeCheckpoint.raw, p.Move.BeforeDigest, p.Checkpoint.raw, p.Digest, s.cp); err != nil {
				t.Fatal(err)
			}
		}
	})
	if n > 3*float64(len(samples)) {
		t.Fatalf("%d moves: %.0f warm allocations", len(samples), n)
	}
}
