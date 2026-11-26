package service

import (
	"context"
	"errors"
	"fmt"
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
