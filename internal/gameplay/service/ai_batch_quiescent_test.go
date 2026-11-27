package service

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

func TestBatchQuiescentInputTransfersOnlyToObservation(t *testing.T) {
	t.Run("hit", func(t *testing.T) { checkQuiescentObservation(t, true) })
	t.Run("miss", func(t *testing.T) { checkQuiescentObservation(t, false) })
}

func checkQuiescentObservation(t *testing.T, hit bool) {
	t.Helper()
	raw, err := os.ReadFile("testdata/native-fiscal-science.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	h := s.NativeSourceTurn
	actor := h.Actor
	h.Stage = engine.NativeSourceStageDispatch
	h.Events.Current = nil
	h.Events.Consumed = 1
	f, err := engine.PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	game := s.AIControl.GameID
	ctx := context.Background()
	svc, _ := newMockService(t)
	b := &aiCommandBatch{frontier: f, aggregate: store.Aggregate{GameID: game, Revision: s.Revision, LastEventSequence: s.EventSequence}}
	svc.batch = b
	g := NewAIGateway(svc)
	_, submitted, err := b.decideAndSubmit(ctx, g, game, actor, nil)
	if err != nil || submitted {
		t.Fatal(submitted, err)
	}
	if b.initialRead == nil || b.initialRead.quiescent == nil {
		t.Fatal("discarded quiescent planning read")
	}
	if b.quiescentFor(struct{ context.Context }{ctx}, game, actor) != nil || b.quiescentFor(ctx, game+1, actor) != nil || b.quiescentFor(ctx, game, "another") != nil {
		t.Fatal("lent projection to a different reader")
	}
	other := *b
	other.frontier = &engine.BatchStateSnapshot{}
	if other.quiescentFor(ctx, game, actor) != nil {
		t.Fatal("lent stale observation")
	}
	orig := b.initialRead.state.NativeSourceTurn
	prepared := b.initialRead.quiescent.NativeSourceTurn
	if prepared == orig {
		t.Fatal("planning world aliases submission root")
	}
	want, err := controllerInputFromSnapshot(ctx, *b.initialRead.quiescent, game, actor)
	if err != nil {
		t.Fatal(err)
	}
	if !hit {
		b.initialRead.quiescent = nil
	}
	got, err := g.ControllerInput(ctx, game, actor)
	if err != nil || !reflect.DeepEqual(got.Projection, want.Projection) {
		t.Fatal("changed quiescent projection", err)
	}
	if b.initialRead != nil || b.submissionRead == nil || b.submissionRead.state.NativeSourceTurn != orig {
		t.Fatal("projection trial became submission authority")
	}
}
