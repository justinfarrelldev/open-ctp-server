package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestMatchingResultWire(t *testing.T) {
	id := retail.ScheduleIdentity{GameID: 1, PlayerID: "<&>\u2028", RulesVersion: "v", RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64)}
	s, err := retail.NewSchedule(context.Background(), id, retail.AllocationInput{})
	if err != nil {
		t.Fatal(err)
	}
	r := matchingResultWire{schedule: s}
	if err := r.encode(); err != nil {
		t.Fatal(err)
	}
	raw, digest, err := retail.EncodeSchedule(s)
	if err != nil || string(raw) != r.checkpoint.raw || digest != r.digest {
		t.Fatal("not canonical", err)
	}
	if n := testing.AllocsPerRun(5, func() {
		if err := r.encode(); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Fatal("unchanged result encoded again", n)
	}
	w := newNativeSourceSchedulerWork()
	w.Matching = &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte("old")), Digest: "old"}
	if err := r.installNoActionResult(w, s.Checkpoint(), nil); err != nil || w.Matching.Checkpoint != r.checkpoint || w.Matching.Digest != digest {
		t.Fatal("failed result installation", err)
	}
	bad := matchingResultWire{}
	if err := bad.installNoActionResult(nil, retail.ScheduleCheckpoint{}, nil); err != ErrNativeSourceFrameUnavailable {
		t.Fatal("codec before work shape", err)
	}
}

func TestOpenMatchingResultOwnsOnlyAdmittedWire(t *testing.T) {
	id := retail.ScheduleIdentity{GameID: 1, PlayerID: "p", RulesVersion: "v", RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64)}
	s, err := retail.NewSchedule(context.Background(), id, retail.AllocationInput{})
	if err != nil {
		t.Fatal(err)
	}
	raw, digest, err := retail.EncodeSchedule(s)
	if err != nil {
		t.Fatal(err)
	}
	admitted := freezePassCheckpoint(raw)
	r, err := openMatchingResult(context.Background(), admitted, digest, id)
	if err != nil {
		t.Fatal(err)
	}
	raw[0] = '!'
	if r.checkpoint != admitted || r.digest != digest {
		t.Fatal("lost predecessor")
	}
	bad := freezePassCheckpoint(raw)
	sum := sha256.Sum256(raw)
	wrongID := id
	wrongID.Pass++
	wrongActor := id
	wrongActor.PlayerID += "other"
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		ctx    context.Context
		input  passCheckpoint
		digest string
		id     retail.ScheduleIdentity
	}{
		{context.Background(), bad, hex.EncodeToString(sum[:]), id},
		{context.Background(), bad, digest, id},
		{context.Background(), admitted, digest, wrongID},
		{context.Background(), admitted, digest, wrongActor},
		{cancelled, admitted, digest, id},
	} {
		_, cold := retail.OpenSchedule(tc.ctx, tc.input.raw, tc.digest, tc.id)
		got, err := openMatchingResult(tc.ctx, tc.input, tc.digest, tc.id)
		if cold == nil || err == nil || err.Error() != cold.Error() || got != (matchingResultWire{}) {
			t.Fatal("changed rejection", err, cold)
		}
		if tc.ctx == cancelled && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
	next, _, err := r.schedule.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	w := newNativeSourceSchedulerWork()
	w.Matching = &NativeSourceMatchingPass{Checkpoint: r.checkpoint, Digest: r.digest}
	if err := installNativeSourceMatchingNoActionResult(w, r.schedule.Checkpoint(), next, nil); err != nil {
		t.Fatal(err)
	}
	nextRaw, nextDigest, err := retail.EncodeSchedule(next)
	if err != nil || string(nextRaw) != w.Matching.Checkpoint.raw || nextDigest != w.Matching.Digest || nextDigest == r.digest {
		t.Fatal("successor reused predecessor", err)
	}
}

func TestMatchingResultWireBound(t *testing.T) {
	id := retail.ScheduleIdentity{GameID: 1, PlayerID: "<&>", RulesVersion: "v", RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64)}
	s, err := retail.NewSchedule(context.Background(), id, retail.AllocationInput{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := retail.EncodeSchedule(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []int{-1, 0, 1} {
		wide := id
		wide.RulesVersion += strings.Repeat("x", retail.MaxScheduleCheckpointBytes-len(raw)+d)
		wideSchedule, err := retail.NewSchedule(context.Background(), wide, retail.AllocationInput{})
		if err != nil {
			t.Fatal(err)
		}
		result := matchingResultWire{schedule: wideSchedule}
		err = result.encode()
		if (err == nil) != (d <= 0) || result.checkpoint.present != (d <= 0) {
			t.Fatal(d, err)
		}
		if d <= 0 && len(result.checkpoint.raw) != retail.MaxScheduleCheckpointBytes+d {
			t.Fatal(len(result.checkpoint.raw))
		}
	}
}
