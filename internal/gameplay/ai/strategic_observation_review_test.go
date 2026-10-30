package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"runtime"
	"testing"
)

func TestStrategicNativePortsDoNotCascadeThroughInlandCities(t *testing.T) {
	in, _ := strategicFrameFixture(t)
	p := in.Projection
	p.World.Width = 5
	p.Tiles = nil
	p.Cities = nil
	for x := 0; x < 5; x++ {
		mask := rules.NativeMoveLand
		if x == 0 || x == 4 {
			mask = rules.NativeMoveSea
		}
		id := string(rune('a' + x))
		p.Tiles = append(p.Tiles, visibility.TileProjection{ID: id, X: x, Observed: p.Turn, NativeConnectivity: &rules.NativeConnectivityCell{Version: rules.OriginalNativeConnectivityVersion, Movement: mask}})
		if x > 0 && x < 4 {
			p.Cities = append(p.Cities, visibility.CityProjection{ID: id, TileID: id, OwnerID: "own", Observed: p.Turn})
		}
	}
	g, err := ObserveStrategicGeography(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := g.Continent(0, 0)
	b, _ := g.Continent(4, 0)
	if a.ID == b.ID {
		t.Fatal("city ports cascaded through a noncoastal middle city instead of IsNextToWater actual environment")
	}
}

// Producer work/memory must be a function of observed objects, not public area.
// The full dense influence grids remain a separately bounded explicit request.
func TestStrategicForceValidationDoesNotAllocateDenseMap(t *testing.T) {
	in, _ := strategicFrameFixture(t)
	p := in.Projection
	measure := func(width int) uint64 {
		p.World.Width = width
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for n := 0; n < 3; n++ {
			if _, err := ObserveAnalysisForces(context.Background(), p, 1); err != nil {
				t.Fatal(err)
			}
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	small := measure(10)
	large := measure(1000000)
	if large > small+128*1024 {
		t.Fatalf("sparse producer allocated by map area: small=%d large=%d", small, large)
	}
}
