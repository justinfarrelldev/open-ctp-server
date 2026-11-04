package engine

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestInspectorDoesNotIndexWholeMapForNonspatialRequests(t *testing.T) {
	state := fixtureState()
	state.Tiles = nil
	for i := 0; i < 9800; i++ {
		state.Tiles = append(state.Tiles, Tile{ID: fmt.Sprint(i), X: i % 100, Y: i / 100, Terrain: TerrainPlains})
	}
	inspector, err := NewInspectorContext(context.Background(), state)
	if err != nil {
		t.Fatal(err)
	}
	if inspector.coordinates != nil {
		t.Fatal("nonspatial inspector eagerly indexed the entire world")
	}
	// Plain non-river tile inspection has no neighbor geometry dependency either.
	if inspector.Tile("0") == nil || inspector.coordinates != nil {
		t.Fatal("plain tile read unnecessarily prepared whole-map coordinates")
	}
}
func TestUnavailableNativeEconomicInspectionDoesNotBuildCoordinates(t *testing.T) {
	inspector, err := NewInspectorContext(context.Background(), fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := inspector.preparedNativeEconomy(context.Background()); !errors.Is(err, ErrNativeEconomyUnavailable) || inspector.coordinates != nil {
		t.Fatal("unavailable native forecast unnecessarily indexed whole map", err)
	}
}

func TestLazyInspectorCoordinatesCancellationDoesNotPublishPartialIndex(t *testing.T) {
	state := fixtureState()
	inspector, err := NewInspectorContext(context.Background(), state)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := inspector.coordinateIndex(ctx); !errors.Is(err, context.Canceled) || inspector.coordinates != nil {
		t.Fatal("cancelled lazy indexing published partial state", err)
	}
	coordinates, err := inspector.coordinateIndex(context.Background())
	if err != nil || len(coordinates) != len(state.Tiles) {
		t.Fatal("cancelled preparation poisoned later query", coordinates, err)
	}
}
