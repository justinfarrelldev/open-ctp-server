package ai

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// Complete-current admission is deliberate: a hidden coast can change both
// directional grassfire passes. No unseen cell is substituted with land/water.
// The source kernel is shared with the sole native scheduler, not another brain.
func observeSchedulerChokes(ctx context.Context, p visibility.Projection) (map[[2]int]bool, bool, error) {
	if ctx == nil || p.World == nil {
		return nil, false, fmt.Errorf("choke observation requires context/world")
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	w := p.World
	if p.Rules == nil || p.Rules.NativeConnectivity == nil {
		return nil, false, nil
	}
	if p.Rules.NativeConnectivity.Version != rules.OriginalNativeConnectivityVersion {
		return nil, false, fmt.Errorf("unsupported native choke pin")
	}
	if w.Width < 1 || w.Height < 1 || w.Width > retail.MaxAnalysisGridCells/w.Height || len(p.Tiles) > retail.MaxAnalysisGridCells {
		return nil, false, fmt.Errorf("choke observation exceeds geometry bound")
	}
	if len(p.Tiles) != w.Width*w.Height {
		return nil, false, nil
	}
	cells := make([]retail.ChokeObservedCell, 0, len(p.Tiles))
	seen := make([]bool, len(p.Tiles))
	for _, tile := range p.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		x, xok := observerCoordinate(tile.X, w.MinX, w.Width)
		y, yok := observerCoordinate(tile.Y, w.MinY, w.Height)
		if !xok || !yok || seen[x*w.Height+y] {
			return nil, false, fmt.Errorf("duplicate choke geometry")
		}
		seen[x*w.Height+y] = true
		if tile.Stale || tile.Observed != p.Turn || tile.NativeConnectivity == nil {
			return nil, false, nil
		}
		f := tile.NativeConnectivity
		if f.Version != rules.OriginalNativeConnectivityVersion || f.Movement & ^(rules.NativeMoveLand|rules.NativeMoveSea|rules.NativeMoveAir|rules.NativeMoveMountain|rules.NativeMoveTrade|rules.NativeMoveShallowWater|rules.NativeMoveSpace) != 0 || f.CanalTunnel && f.Movement&rules.NativeMoveLand == 0 {
			return nil, false, fmt.Errorf("unsupported choke environment")
		}
		cells = append(cells, retail.ChokeObservedCell{X: x, Y: y, Land: f.Movement&(rules.NativeMoveLand|rules.NativeMoveMountain) != 0, Current: true})
	}
	return retail.ObserveChokePoints(ctx, retail.AnalysisGridConfig{Width: w.Width, Height: w.Height, Resolution: 1, WrapX: w.WrapX, WrapY: w.WrapY}, cells)
}
