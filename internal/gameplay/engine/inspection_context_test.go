package engine

import (
	"context"
	"errors"
	"testing"
)

type inspectorCancelContext struct {
	context.Context
	calls int
}

func (c *inspectorCancelContext) Err() error {
	c.calls++
	if c.calls >= 2 {
		return context.Canceled
	}
	return nil
}

func TestInspectorContextCancellationDuringPreparation(t *testing.T) {
	state := fixtureState()
	state.Tiles = []Tile{{ID: "one", Terrain: TerrainPlains}}
	ctx := &inspectorCancelContext{Context: context.Background()}
	if inspector, err := NewInspectorContext(ctx, state); !errors.Is(err, context.Canceled) || inspector != nil {
		t.Fatalf("canceled preparation published index=%v err=%v", inspector, err)
	}
	if inspector, err := NewInspectorContext(nil, state); err == nil || inspector != nil {
		t.Fatal("nil context admitted")
	}
}
