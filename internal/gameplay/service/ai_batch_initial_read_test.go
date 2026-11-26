package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

func TestBatchInitialPlanningRead(t *testing.T) {
	state := controllerInputState(t)
	state.Tiles = []engine.Tile{{ID: "forest", Terrain: engine.TerrainForest, Open: true}}
	snap, err := engine.PrepareBatchStateSnapshot(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"same", "replaced", "wrong game", "wrong sequence"} {
		t.Run(kind, func(t *testing.T) {
			original, err := snap.ReadOwned()
			if err != nil {
				t.Fatal(err)
			}
			b := &aiCommandBatch{
				aggregate:   store.Aggregate{GameID: 44, Revision: original.Revision, LastEventSequence: original.EventSequence},
				frontier:    snap,
				initialRead: &batchFrontierRead{frontier: snap, state: original},
			}
			baseline, err := snap.ReadOwned()
			if err != nil {
				t.Fatal(err)
			}
			b.due = dueAIPlayersForState(44, original)
			if !reflect.DeepEqual(original, baseline) {
				t.Fatal("due computation mutated initial read")
			}
			gameID := int64(44)
			want := baseline
			switch kind {
			case "replaced":
				want.Tiles[0].Terrain = engine.TerrainPlains
				want.RNG[0].State++
				want.AIControl.Players[0] = privateWork(t, "account-7", 1, "other-history")
				b.frontier, err = engine.PrepareBatchStateSnapshot(want)
				if err != nil {
					t.Fatal(err)
				}
			case "wrong game":
				gameID++
			case "wrong sequence":
				b.aggregate.LastEventSequence++
			}
			g := NewAIGateway(&Service{store: store.New(nil), batch: b})
			got, err := g.readAIState(context.Background(), gameID, "account-7")
			if b.initialRead != nil {
				t.Fatal("initial read was not consumed")
			}
			if kind == "wrong game" || kind == "wrong sequence" {
				if err == nil {
					t.Fatal("missing frontier rejection")
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("wrong planning read", err)
			}
			if (&got.Tiles[0] == &original.Tiles[0]) != (kind == "same") {
				t.Fatal("unexpected ownership transfer")
			}
			got.Tiles[0].Terrain = "mutated"
			again, err := g.readAIState(context.Background(), gameID, "account-7")
			if err != nil || !reflect.DeepEqual(again, want) {
				t.Fatal("second read did not use unchanged private frontier", err)
			}
		})
	}
}
