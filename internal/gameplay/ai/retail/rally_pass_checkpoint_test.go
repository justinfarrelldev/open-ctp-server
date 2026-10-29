package retail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func TestRallyPassCheckpointPreservesPendingActionAndCurrentReciprocalAcrossRestart(t *testing.T) {
	f := rallyPassFrame()
	pass := newTestRallyPass(t, f)
	pass, step, err := pass.Next(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := EncodeRallyPass(pass)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeRallyPass(context.Background(), raw, hash, f.Identity, "goal-task", pass.Checkpoint().Grid)
	if err != nil {
		t.Fatal(err)
	}
	restored, retry, err := restored.Next(context.Background(), f)
	if err != nil || retry.Action == nil || retry.Action.ID != step.Action.ID || retry.Action.Destination != step.Action.Destination {
		t.Fatal("restart rebound pending source body", err)
	}
	f.Revision++
	f.Agents[0].Position.X = 1
	outcome := RallyActionOutcome{ActionID: step.Action.ID, Success: true}
	restored, err = restored.Resolve(context.Background(), f, outcome)
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err = EncodeRallyPass(restored)
	if err != nil {
		t.Fatal(err)
	}
	restored, err = DecodeRallyPass(context.Background(), raw, hash, f.Identity, "goal-task", pass.Checkpoint().Grid)
	if err != nil {
		t.Fatal(err)
	}
	same, err := restored.Resolve(context.Background(), f, outcome)
	if err != nil {
		t.Fatal(err)
	}
	again, _, err := EncodeRallyPass(same)
	if err != nil || !bytes.Equal(raw, again) {
		t.Fatal("duplicate body receipt advanced rally twice")
	}
	if _, err := restored.Resolve(context.Background(), f, RallyActionOutcome{ActionID: step.Action.ID, Success: false}); err == nil {
		t.Fatal("conflicting source body receipt accepted")
	}
	_, counter, err := restored.Next(context.Background(), f)
	if err != nil || counter.Action == nil || counter.Action.Kind != RallyMoveCounter || counter.Action.Destination.X != 1 {
		t.Fatal("restart resurrected stale reciprocal origin")
	}
}
func TestRallyPassCheckpointRejectsForeignGridRosterCursorAndPendingRebinding(t *testing.T) {
	f := rallyPassFrame()
	pass := newTestRallyPass(t, f)
	pass, _, err := pass.Next(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	base := pass.Checkpoint()
	for _, change := range []func(*RallyPassCheckpoint){func(c *RallyPassCheckpoint) { c.Identity.GameID++ }, func(c *RallyPassCheckpoint) { c.Grid.Width++ }, func(c *RallyPassCheckpoint) { c.TaskID = "foreign" }, func(c *RallyPassCheckpoint) { c.Order[0] = c.Order[1] }, func(c *RallyPassCheckpoint) { c.Cursor = 2 }, func(c *RallyPassCheckpoint) { c.Pending.Destination.X++ }, func(c *RallyPassCheckpoint) { c.Serial++ }, func(c *RallyPassCheckpoint) { c.Done = true }} {
		cp := pass.Checkpoint()
		change(&cp)
		raw, _ := json.Marshal(cp)
		sum := sha256.Sum256(raw)
		if _, err := DecodeRallyPass(context.Background(), raw, hex.EncodeToString(sum[:]), base.Identity, base.TaskID, base.Grid); err == nil {
			t.Fatal("malformed/foreign/rebound rally checkpoint accepted")
		}
	}
}
func TestRallyPassOwnsCheckpointsAndRejectsRegressedIncompleteOrCanceledFacts(t *testing.T) {
	f := rallyPassFrame()
	pass := newTestRallyPass(t, f)
	pass, step, err := pass.Next(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	cp := pass.Checkpoint()
	cp.Order[0] = "changed"
	cp.SourceIDs[0] = "changed"
	cp.Pending.ActorID = "changed"
	if pass.Checkpoint().Order[0] != "A" || pass.Checkpoint().Pending.ID != step.Action.ID || pass.Checkpoint().Pending.ActorID != "A" {
		t.Fatal("checkpoint aliases source pass")
	}
	bad := f
	bad.Revision = 0
	if _, _, err := pass.Next(context.Background(), bad); err == nil {
		t.Fatal("regressed rally observation accepted")
	}
	bad = f
	bad.Agents = bad.Agents[:2]
	if _, _, err := pass.Next(context.Background(), bad); err == nil {
		t.Fatal("missing source slots treated as dead")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := pass.Next(ctx, f); err == nil {
		t.Fatal("cancelled pending rally action returned")
	}
}
