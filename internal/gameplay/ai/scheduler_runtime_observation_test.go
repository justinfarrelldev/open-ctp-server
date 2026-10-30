package ai

import (
	"context"
	"errors"
	"runtime"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// WrldCont::Grassfire8/ClipGF/SaveGF, all-land wrapped3x3, turn76/no RNG:
// no shoreline ring -> literal false at every cell, not a guessed default.
func TestSchedulerObservedGrassfireCompleteAndUnknown(t *testing.T) {
	p := visibility.Projection{ViewerPlayerID: "own", Turn: 76, Rules: &visibility.RulesProjection{NativeConnectivity: &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion}}, World: &visibility.WorldProjection{Width: 3, Height: 3, WrapX: true, WrapY: true}}
	for x := 0; x < 3; x++ {
		for y := 0; y < 3; y++ {
			p.Tiles = append(p.Tiles, visibility.TileProjection{ID: string(rune('a' + x*3 + y)), X: x, Y: y, Observed: 76, NativeConnectivity: &rules.NativeConnectivityCell{Version: rules.OriginalNativeConnectivityVersion, Movement: rules.NativeMoveLand}})
		}
	}
	choke, known, err := observeSchedulerChokes(context.Background(), p)
	if err != nil || !known || len(choke) != 9 {
		t.Fatal(choke, known, err)
	}
	for _, v := range choke {
		if v {
			t.Fatal("uniform land falsely choked")
		}
	}
	p.Tiles = p.Tiles[:8]
	_, known, err = observeSchedulerChokes(context.Background(), p)
	if err != nil || known {
		t.Fatal("unknown cell became no choke", err)
	}
}

func TestSettlementRuntimeBaselineValidationIsSparseOnMillionCellWorld(t *testing.T) {
	state, _ := schedulerRuntimeFixture(t)
	in := ownedRallyPassInput(t, state)
	measure := func(width int) uint64 {
		in.Projection.World.Width = width
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for n := 0; n < 3; n++ {
			if _, err := PlanObservedSettlement(context.Background(), in, nil, retail.SettlementPolicy{}); err != nil {
				t.Fatal(err)
			}
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	small, large := measure(9), measure(200000)
	t.Logf("three baseline plans allocated small=%d million-public-cells=%d", small, large)
	if large > small+256*1024 {
		t.Fatalf("validation allocated by public area instead of observed objects: %d vs %d", small, large)
	}
}

func TestSettlementRuntimeGeometryAdmissionErrorsAndCancellationRemainExact(t *testing.T) {
	state, _ := schedulerRuntimeFixture(t)
	in := ownedRallyPassInput(t, state)
	for _, config := range []retail.AnalysisGridConfig{{Width: 0, Height: 5, Resolution: 1}, {Width: 9, Height: -1, Resolution: 1}, {Width: 9, Height: 5, Resolution: 0}, {Width: retail.MaxAnalysisGridCells + 1, Height: 1, Resolution: 1}, {Width: 1 << 30, Height: 1 << 30, Resolution: 1}} {
		in.Projection.World.Width, in.Projection.World.Height = config.Width, config.Height
		_, expected := retail.NewAnalysisGrid(config, nil)
		_, actual := ObserveSettlement(context.Background(), in.Projection, config.Resolution)
		if expected == nil || actual == nil || expected.Error() != actual.Error() {
			t.Fatalf("geometry errors changed: %v vs %v", actual, expected)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ObserveSettlement(ctx, in.Projection, 1); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled geometry observation", err)
	}
}

func TestSchedulerChokeCannotCertifyUnpinnedNativeCells(t *testing.T) {
	p := visibility.Projection{ViewerPlayerID: "own", World: &visibility.WorldProjection{Width: 1, Height: 1}, Tiles: []visibility.TileProjection{{ID: "a", NativeConnectivity: &rules.NativeConnectivityCell{Version: rules.OriginalNativeConnectivityVersion, Movement: rules.NativeMoveLand}}}}
	if _, known, err := observeSchedulerChokes(context.Background(), p); err != nil || known {
		t.Fatal("legacy absent topology pin became complete choke data", err)
	}
}
