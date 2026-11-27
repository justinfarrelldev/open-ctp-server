package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestClosedMatchingProbeIsFinalOnly(t *testing.T) {
	s := unrankedMatchingFixture(t)
	s.purpose = nativeParticipantExecute
	s.sources.actorWriter = new(LockedActorWriter)
	cur := s.state.NativeSourceTurn.Events.Current
	cycles, err := nativeSourceMatchingCycles(s.runtime)
	if err != nil {
		t.Fatal(err)
	}
	cur.Callback, cur.MatchCycle = NativeSourceCallbackMatchResources, cycles-1
	const writes = actorArmies | actorCities | actorNations
	if s.closedFinalMatchingProbe(writes) == nil {
		t.Fatal("eligible final cycle did not open a private probe")
	}
	cur.MatchCycle--
	if s.closedFinalMatchingProbe(writes) != nil {
		t.Fatal("penultimate cycle opened a final matching probe")
	}
}

func TestCapturedFinalMatchingProbe(t *testing.T) {
	path := os.Getenv("CTP_FINAL_MATCHING_PROBE")
	if path == "" {
		t.Skip("requires entered Huge final MatchResources event")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var base State
	if err := json.Unmarshal(raw, &base); err != nil {
		t.Fatal(err)
	}
	current := base.NativeSourceTurn.Events.Current
	if current == nil || current.MatchCycle != 5 || current.Kind != NativeSourceEventProcessMatches {
		t.Fatal("not final ProcessMatches")
	}
	base.AIObservationTrace = &aiObservationTrace{}
	before, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	r, err := runtimeRulesForState(base)
	if err != nil {
		t.Fatal(err)
	}
	var expected State
	for _, mode := range []string{"cold", "locked", "escaped", "borrowed"} {
		t.Run(mode, func(t *testing.T) {
			root := base
			s := nativeSourceResolutionSession{state: &root, runtime: r, ctx: context.Background(), actor: current.Actor, purpose: nativeParticipantExecute, processing: true}
			w := new(LockedActorWriter)
			if mode != "cold" {
				s.sources.actorWriter = w
			}
			w.tiles.escaped = mode == "escaped"
			if mode == "borrowed" {
				s.ctx = struct{ context.Context }{context.Background()}
			}
			got, err := s.runUnrankedMatchingCycle()
			if got != nil || err != nil {
				t.Fatal(got, err)
			}
			if mode == "cold" {
				expected = root
			} else if !reflect.DeepEqual(root, expected) {
				t.Fatal("guarded and private final cycle differ")
			}
			after, err := json.Marshal(base)
			if err != nil || !bytes.Equal(after, before) {
				t.Fatal("final cycle modified its predecessor", err)
			}
			if (w.slotImages[0] != nil) != (mode == "locked") {
				t.Fatalf("private slot records not selected at expected boundary: %v", w.slotImages[0] != nil)
			}
		})
	}
}
