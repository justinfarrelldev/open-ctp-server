package retail

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestObservedGeographyConnectionsKnownAndUnknown(t *testing.T) {
	// Source: World::GrowLand/GrowWater uses all eight directions. AI-001:
	// continent identity/size cannot come from unknown canonical terrain.
	for _, tc := range []struct {
		name          string
		config        AnalysisGridConfig
		cells         []AnalysisKnownCell
		shared, known bool
	}{
		{"unknown-gap", AnalysisGridConfig{Width: 3, Height: 1, Resolution: 1}, []AnalysisKnownCell{{X: 0, Land: true}, {X: 2, Land: true}}, false, false},
		{"known-water-separation", AnalysisGridConfig{Width: 3, Height: 1, Resolution: 1}, []AnalysisKnownCell{{X: 0, Land: true}, {X: 1, Land: false}, {X: 2, Land: true}}, false, true},
		{"earth-seam", AnalysisGridConfig{Width: 3, Height: 1, Resolution: 1, WrapX: true}, []AnalysisKnownCell{{X: 0, Land: true}, {X: 2, Land: true}}, true, true},
		{"last-seen-is-not-current-bridge", AnalysisGridConfig{Width: 3, Height: 1, Resolution: 1}, []AnalysisKnownCell{{X: 0, Land: true}, {X: 1, Land: true, Stale: true}, {X: 2, Land: true}}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			geo, err := NewObservedGeography(context.Background(), tc.config, tc.cells)
			if err != nil {
				t.Fatal(err)
			}
			shared, known := geo.ShareLand([][2]int{{0, 0}}, [][2]int{{2, 0}})
			if shared != tc.shared || known != tc.known {
				t.Fatalf("shared continent=%v known=%v", shared, known)
			}
		})
	}
	diagonal, err := NewObservedGeography(context.Background(), AnalysisGridConfig{Width: 2, Height: 2, Resolution: 1}, []AnalysisKnownCell{{X: 0, Y: 0, Land: true}, {X: 1, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1, Land: true}})
	if err != nil {
		t.Fatal(err)
	}
	if shared, known := diagonal.ShareLand([][2]int{{0, 0}}, [][2]int{{1, 1}}); !shared || !known {
		t.Fatal("source diagonal connection missing")
	}
}
func TestObservedGeographySizeAveragesAndOwnership(t *testing.T) {
	// Source AverageSettledContinentSize sums size/numCities for EACH city;
	// integer truncation occurs before adding, not floor after a combined sum.
	owner := "own"
	cells := []AnalysisKnownCell{{X: 0, Land: true, OwnerID: &owner}, {X: 1, Land: true}, {X: 2, Land: true}, {X: 3}, {X: 4, Land: true}}
	geo, err := NewObservedGeography(context.Background(), AnalysisGridConfig{Width: 5, Height: 1, Resolution: 1}, cells)
	if err != nil {
		t.Fatal(err)
	}
	component, ok := geo.Continent(0, 0)
	if !ok || !component.Land || !component.Complete || component.Size != 3 {
		t.Fatalf("continent=%+v", component)
	}
	// Two cities on size3: floor(3/2)+floor(3/2)=2, not3.
	average, known := geo.AverageSettledContinentSize([][2]int{{0, 0}, {2, 0}})
	if !known || average != 2 {
		t.Fatalf("source average=%d %v", average, known)
	}
	// Ocean cities remain in the source denominator, but do not add land size.
	average, known = geo.AverageSettledContinentSize([][2]int{{0, 0}, {3, 0}})
	if !known || average != 1 {
		t.Fatalf("water-city denominator=%d %v", average, known)
	}
	owner = "changed"
	cells[0].Land = false
	again, _ := geo.Continent(0, 0)
	if again != component {
		t.Fatal("geography aliases input")
	}
	if shared, known := geo.ShareLand(nil, [][2]int{{4, 0}}); shared || !known {
		t.Fatal("known empty own city roster invented shared land")
	}
	rebuilt, err := NewObservedGeography(context.Background(), geo.Config(), []AnalysisKnownCell{{X: 4, Land: true}, {X: 3}, {X: 2, Land: true}, {X: 1, Land: true}, {X: 0, Land: true}})
	if err != nil {
		t.Fatal(err)
	}
	for x := 0; x < 5; x++ {
		a, _ := geo.Continent(x, 0)
		b, _ := rebuilt.Continent(x, 0)
		if a != b {
			t.Fatal("component identity depends on observation insertion order")
		}
	}
}
func TestObservedGeographyPartialSizeDoesNotClaimCompleteContinent(t *testing.T) {
	cells := []AnalysisKnownCell{{X: 0, Land: true}, {X: 1, Land: true}}
	geo, err := NewObservedGeography(context.Background(), AnalysisGridConfig{Width: 3, Height: 1, Resolution: 1}, cells)
	if err != nil {
		t.Fatal(err)
	}
	c, ok := geo.Continent(0, 0)
	if !ok || c.Complete || c.Size != 2 {
		t.Fatalf("partial land=%+v", c)
	}
	average, known := geo.AverageSettledContinentSize([][2]int{{0, 0}})
	if known || average != 2 {
		t.Fatalf("lower-bound average=%d %v", average, known)
	}
	if _, ok := geo.Continent(2, 0); ok {
		t.Fatal("unknown cell acquired a continent")
	}
	if _, known := geo.AverageSettledContinentSize([][2]int{{2, 0}}); known {
		t.Fatal("unknown city continent treated as known")
	}
}
func TestObservedGeographyTerritoryIncludesWaterAndPreservesUnknownOwnership(t *testing.T) {
	// Source Player::GetLandArea -> Cell::PlayerLandArea/SetOwner counts all
	// owned cells, including water. Do not accidentally count only land terrain.
	own, other, unowned := "own", "other", ""
	cells := []AnalysisKnownCell{{X: 0, Land: true, OwnerID: &own}, {X: 1, Land: false, OwnerID: &own}, {X: 2, Land: true, OwnerID: &other}, {X: 3, OwnerID: &unowned}}
	geo, err := NewObservedGeography(context.Background(), AnalysisGridConfig{Width: 4, Height: 1, Resolution: 1}, cells)
	if err != nil {
		t.Fatal(err)
	}
	count, known := geo.TerritoryArea("own")
	if !known || count != 2 {
		t.Fatalf("source territory count=%d %v", count, known)
	}
	fraction, known := geo.TerritoryPercent("own")
	if !known || fraction != .5 {
		t.Fatalf("source territory percent=%v %v", fraction, known)
	}
	cells[2].OwnerID = nil
	geo, err = NewObservedGeography(context.Background(), geo.Config(), cells)
	if err != nil {
		t.Fatal(err)
	}
	count, known = geo.TerritoryArea("own")
	if known || count != 2 {
		t.Fatalf("unknown owner became census: %d %v", count, known)
	}
	cells[1].Stale = true
	geo, err = NewObservedGeography(context.Background(), geo.Config(), cells)
	if err != nil {
		t.Fatal(err)
	}
	count, known = geo.TerritoryArea("own")
	if known || count != 1 {
		t.Fatalf("stale ownership counted current: %d %v", count, known)
	}
}

func TestObservedGeographyZeroValueDoesNotCertifyKnowledge(t *testing.T) {
	var geography ObservedGeography
	if _, known := geography.ShareLand(nil, nil); known {
		t.Fatal("zero-value geography claimed a known world")
	}
	if _, known := geography.AverageSettledContinentSize(nil); known {
		t.Fatal("zero-value geography claimed a known average")
	}
}

func TestObservedGeographyAdmissionAndCancellation(t *testing.T) {
	config := AnalysisGridConfig{Width: 2, Height: 2, Resolution: 1}
	for _, cells := range [][]AnalysisKnownCell{{{X: -1}}, {{X: 2}}, {{X: 0, Y: 0}, {X: 0, Y: 0}}} {
		if _, err := NewObservedGeography(context.Background(), config, cells); err == nil {
			t.Fatal("invalid geography admitted")
		}
	}
	ctx := &cancelAfterFirstCheck{Context: context.Background()}
	if _, err := NewObservedGeography(ctx, config, []AnalysisKnownCell{{Land: true}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation=%v", err)
	}
	geo, err := NewObservedGeography(context.Background(), config, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(geo.Config(), config) {
		t.Fatal("public geometry changed")
	}
	if _, known := geo.ShareLand([][2]int{{9, 0}}, [][2]int{{0, 0}}); known {
		t.Fatal("out-of-bounds query admitted")
	}
}
