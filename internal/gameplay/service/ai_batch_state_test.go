package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

func TestPrivateBatchReadsTypedRevisionWithoutSerializedWorld(t *testing.T) {
	s := testState()
	s.Revision = 9
	frontier, err := engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	b := &aiCommandBatch{aggregate: store.Aggregate{GameID: 44, Revision: 9}, frontier: frontier}
	g := NewAIGateway(&Service{store: store.New(nil), batch: b})
	got, e := g.readAIState(context.Background(), 44, "account-7")
	if e != nil {
		t.Fatal(e)
	}
	if got.Revision != 9 {
		t.Fatal("wrong revision")
	}
	got.Players[0].ID = "changed"
	second, err := b.readOwned(44)
	if err != nil {
		t.Fatal(err)
	}
	if second.Players[0].ID == "changed" {
		t.Fatal("borrowed authoritative state")
	}
	b.aggregate.Revision++
	if _, err := g.readAIState(context.Background(), 44, "account-7"); err == nil {
		t.Fatal("stale typed frontier")
	}
}

func TestBatchFrontierChecksIdentitySequenceAndCancellation(t *testing.T) {
	s := privateWorkState()
	s.EventSequence = 7
	snap, err := engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	b := aiCommandBatch{frontier: snap, aggregate: store.Aggregate{GameID: 44, LastEventSequence: 7}}
	if _, err = b.readOwned(45); err == nil {
		t.Fatal("accepted foreign request")
	}
	b.aggregate.GameID = 45
	if _, err = b.readOwned(45); err == nil {
		t.Fatal("accepted foreign controller")
	}
	b.aggregate.GameID = 44
	b.aggregate.LastEventSequence--
	if _, err = b.readOwned(44); err == nil {
		t.Fatal("accepted stale event sequence")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	g := NewAIGateway(&Service{store: store.New(nil), batch: &b})
	if _, err = g.readAIState(ctx, 44, "account-7"); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost", err)
	}
}

// Compare the service reader, not just the engine copier: inserting another
// admission pass anywhere in readOwned must not silently reclaim this saving.
func TestBatchFrontierReadAvoidsWholeValidation(t *testing.T) {
	s := testState()
	for i := 0; i < 256; i++ {
		s.Tiles = append(s.Tiles, engine.Tile{ID: fmt.Sprint(i), X: i, Terrain: engine.TerrainPlains})
	}
	snap, err := engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	b := aiCommandBatch{frontier: snap, aggregate: store.Aggregate{GameID: 44}}
	measure := func(f func() error) float64 {
		return testing.AllocsPerRun(5, func() {
			if err := f(); err != nil {
				t.Fatal(err)
			}
		})
	}
	validation := measure(func() error { return engine.ValidateState(s) })
	old := measure(func() error { _, err := engine.CloneCanonicalState(s); return err })
	batch := measure(func() error { _, err := b.readOwned(44); return err })
	if old-batch < validation/2 {
		t.Fatalf("batch read %.0f allocations vs validating clone %.0f (validation alone %.0f)", batch, old, validation)
	}
}

func TestBatchSubmissionTakesOriginalOnce(t *testing.T) {
	s := privateWorkState()
	snap, err := engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	b := aiCommandBatch{frontier: snap, aggregate: store.Aggregate{GameID: 44}}
	original, err := b.readOwned(44)
	if err != nil {
		t.Fatal(err)
	}
	hint := new(engine.NativeCommandPrefix)
	b.submissionRead = &batchFrontierRead{frontier: snap, state: original, prefix: hint}
	got, prefix, err := b.takeSubmissionRead(44)
	if err != nil || prefix != hint || &got.Players[0] != &original.Players[0] {
		t.Fatal("copied original submission read", err)
	}
	got.Players[0].ID = "changed"
	again, prefix, err := b.takeSubmissionRead(44)
	if err != nil || prefix != nil || again.Players[0].ID == "changed" {
		t.Fatal("reused consumed read", err)
	}
	b.submissionRead = &batchFrontierRead{frontier: snap, state: original, prefix: hint}
	b.frontier, err = engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	again, prefix, err = b.takeSubmissionRead(44)
	if err != nil || prefix != nil || again.Players[0].ID == "changed" {
		t.Fatal("same revision but different frontier", err)
	}
	b.submissionRead = &batchFrontierRead{frontier: b.frontier, state: again}
	if _, _, err = b.takeSubmissionRead(45); err == nil {
		t.Fatal("foreign scope")
	}
	b.submissionRead = &batchFrontierRead{frontier: b.frontier, state: again}
	b.aggregate.LastEventSequence++
	if _, _, err = b.takeSubmissionRead(44); err == nil {
		t.Fatal("stale frontier")
	}
	b.aggregate.LastEventSequence--
	b.frontier = nil
	b.submissionRead = &batchFrontierRead{state: again}
	if _, _, err = b.takeSubmissionRead(44); err == nil {
		t.Fatal("execution without an admitted frontier")
	}
}

// Supply a captured canonical frontier with a due native AI, not a synthetic
// planner witness. In particular, dispatch may change the trial's scheduler
// and RNG without advancing its public revision or event cursor.
func TestCapturedNativeBatchSubmissionRead(t *testing.T) {
	path := os.Getenv("CTP_NATIVE_BATCH_CAPTURE")
	if path == "" {
		t.Skip("set CTP_NATIVE_BATCH_CAPTURE to a due native AI frontier")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := engine.DecodeBatchStateSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	want, err := snap.ReadOwned()
	if err != nil {
		t.Fatal(err)
	}
	gameID := want.AIControl.GameID
	due := dueAIPlayersForState(gameID, want)
	if len(due) != 1 {
		t.Fatalf("expected one due AI, got %v", due)
	}
	b := &aiCommandBatch{aggregate: store.Aggregate{GameID: gameID, Revision: want.Revision, LastEventSequence: want.EventSequence}, frontier: snap}
	svc, _ := newMockService(t)
	svc.batch = b
	input, err := NewAIGateway(svc).ControllerInput(context.Background(), gameID, due[0].PlayerID)
	if err != nil {
		t.Fatal(err)
	}
	if b.submissionRead == nil {
		t.Fatal("successful native plan discarded the original read")
	}
	input.Projection.Players[0].ID = "changed"
	input.Projection.OwnNativeParticipant.PlayerID = "changed"
	if input.Work != nil {
		input.Work.Data[0] ^= 0xff
	}
	got, _, err := b.takeSubmissionRead(gameID)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("planning or returned input changed the execution root", err)
	}
}
