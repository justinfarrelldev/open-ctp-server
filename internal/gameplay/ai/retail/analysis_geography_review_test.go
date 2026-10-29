package retail

import (
	"context"
	"sync"
	"testing"
)

func TestObservedGeographySparsePublicMapDoesNotAllocateOrScanUnknownCells(t *testing.T) {
	// Public dimensions can be much larger than the observed set. Resolution is
	// a separate influence-grid concern; geography stores only supplied cells.
	config := AnalysisGridConfig{Width: 1000000, Height: 1000000, Resolution: 1000000}
	geo, err := NewObservedGeography(context.Background(), config, []AnalysisKnownCell{{X: 0, Y: 0, Land: true}, {X: 999999, Y: 999999, Land: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(geo.cells) != 2 || len(geo.components) != 2 || len(geo.componentAt) != 2 {
		t.Fatal("sparse observation expanded into a hidden full-map census")
	}
	if _, known := geo.TerritoryArea("own"); known {
		t.Fatal("sparse observation claimed complete ownership")
	}
}
func TestObservedGeographyConcurrentQueriesOwnNoMutableScratch(t *testing.T) {
	geo, err := NewObservedGeography(context.Background(), AnalysisGridConfig{Width: 2, Height: 1, Resolution: 1}, []AnalysisKnownCell{{X: 0, Land: true}, {X: 1, Land: true}})
	if err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for worker := 0; worker < 10; worker++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for i := 0; i < 100; i++ {
				if shared, known := geo.ShareLand([][2]int{{0, 0}}, [][2]int{{1, 0}}); !shared || !known {
					t.Error("concurrent geography changed connectivity")
				}
				if continent, ok := geo.Continent(0, 0); !ok || continent.Size != 2 {
					t.Error("concurrent geography changed size")
				}
			}
		}()
	}
	wait.Wait()
}
