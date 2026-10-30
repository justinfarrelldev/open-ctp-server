package ai

import (
	"context"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// Literal independently compiled released Grassfire8/ClipGF/SaveGF trace,
// current rectangular neighbor adapter, wrapped7x5, both land and water passes.
// Rows include a one-cell land bridge and diagonally exposed corners (the FIRST
// ClipGF loop DOES write curr back; omitting it changes the complete output).
func schedulerLiteralChokeProjection(rows []string) visibility.Projection {
	p := visibility.Projection{ViewerPlayerID: "own", Turn: 76, Rules: &visibility.RulesProjection{NativeConnectivity: &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion}}, World: &visibility.WorldProjection{Width: 7, Height: 5, WrapX: true, WrapY: true}}
	for y, row := range rows {
		for x, ch := range row {
			movement := rules.NativeMoveSea
			if ch == 'L' {
				movement = rules.NativeMoveLand
			}
			p.Tiles = append(p.Tiles, visibility.TileProjection{ID: fmt.Sprintf("%d-%d", x, y), X: x, Y: y, Observed: 76, NativeConnectivity: &rules.NativeConnectivityCell{Version: rules.OriginalNativeConnectivityVersion, Movement: movement}})
		}
	}
	return p
}
func TestSchedulerChokeLiteralReleasedClipGFDiagonalThreeZeroRemoval(t *testing.T) {
	p := schedulerLiteralChokeProjection([]string{".......", "..LL...", "..L....", ".......", "......."})
	actual, known, err := observeSchedulerChokes(context.Background(), p)
	if err != nil || !known {
		t.Fatal(known, err)
	}
	// Released first ClipGF loop stores -curr for exactly THREE zero diagonals;
	// second loop clears it BEFORE transition counting. No true chokes survive.
	for point, value := range actual {
		if value {
			t.Fatal("diagonally exposed L corner became false choke", point)
		}
	}
}
func TestSchedulerChokeRejectsInvalidCurrentNativeMasks(t *testing.T) {
	for _, kind := range []string{"extension", "tunnel-without-land"} {
		p := schedulerLiteralChokeProjection([]string{".......", ".......", ".......", ".......", "......."})
		if kind == "extension" {
			p.Tiles[0].NativeConnectivity.Movement |= 1 << 20
		} else {
			p.Tiles[0].NativeConnectivity.CanalTunnel = true
		}
		if _, _, err := observeSchedulerChokes(context.Background(), p); err == nil {
			t.Fatal("malformed native cell certified choke knowledge", kind)
		}
	}
}
func TestSchedulerChokeLiteralReleasedClipGFBridgeBothPasses(t *testing.T) {
	rows := []string{".......", ".LL.LL.", ".LLLLL.", ".LL.LL.", "......."}
	expected := []string{"...X..X", "......X", "..XXX.X", "......X", "...X..."}
	p := schedulerLiteralChokeProjection(rows)
	actual, known, err := observeSchedulerChokes(context.Background(), p)
	if err != nil || !known {
		t.Fatal(known, err)
	}
	for y, row := range expected {
		for x, ch := range row {
			if actual[[2]int{x, y}] != (ch == 'X') {
				t.Fatalf("released literal choke(%d,%d)=%v want%v", x, y, actual[[2]int{x, y}], ch == 'X')
			}
		}
	}
	p.Tiles[0].Stale = true
	if _, known, err := observeSchedulerChokes(context.Background(), p); err != nil || known {
		t.Fatal("stale geography certified current choke", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := observeSchedulerChokes(ctx, p); err == nil {
		t.Fatal("canceled choke pass")
	}
}
