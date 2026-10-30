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
	land := make([]bool, len(p.Tiles))
	seen := make([]bool, len(p.Tiles))
	for _, t := range p.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		x, xok := observerCoordinate(t.X, w.MinX, w.Width)
		y, yok := observerCoordinate(t.Y, w.MinY, w.Height)
		if !xok || !yok || seen[x*w.Height+y] {
			return nil, false, fmt.Errorf("duplicate choke geometry")
		}
		i := x*w.Height + y
		seen[i] = true
		if t.Stale || t.Observed != p.Turn || t.NativeConnectivity == nil {
			return nil, false, nil
		}
		f := t.NativeConnectivity
		if f.Version != rules.OriginalNativeConnectivityVersion || f.Movement & ^(rules.NativeMoveLand|rules.NativeMoveSea|rules.NativeMoveAir|rules.NativeMoveMountain|rules.NativeMoveTrade|rules.NativeMoveShallowWater|rules.NativeMoveSpace) != 0 || f.CanalTunnel && f.Movement&rules.NativeMoveLand == 0 {
			return nil, false, fmt.Errorf("unsupported choke environment")
		}
		land[i] = f.Movement&(rules.NativeMoveLand|rules.NativeMoveMountain) != 0
	}
	at := func(x, y, dx, dy int) (int, bool) {
		x += dx
		y += dy
		if w.WrapX {
			x = (x + w.Width) % w.Width
		}
		if w.WrapY {
			y = (y + w.Height) % w.Height
		}
		return x*w.Height + y, x >= 0 && y >= 0 && x < w.Width && y < w.Height
	}
	directions := [][2]int{{1, 1}, {1, 0}, {1, -1}, {0, -1}, {-1, -1}, {-1, 0}, {-1, 1}, {0, 1}}
	result := make(map[[2]int]bool, len(land))
	for _, landPass := range []bool{false, true} {
		grid := make([]int, len(land))
		for i, v := range land {
			if v == landPass {
				grid[i] = 9999
			}
		}
		for x := 0; x < w.Width; x++ {
			for y := 0; y < w.Height; y++ {
				if err := ctx.Err(); err != nil {
					return nil, false, err
				}
				i := x*w.Height + y
				if land[i] != landPass {
					continue
				}
				minimum := 9999
				// Preserve native NW comparison then unconditional WEST replacement.
				for j, d := range [][2]int{{-1, -1}, {-1, 0}, {-1, 1}, {0, 1}} {
					if n, ok := at(x, y, d[0], d[1]); ok {
						if j == 1 {
							minimum = grid[n]
						} else {
							minimum = min(minimum, grid[n])
						}
					}
				}
				grid[i] = min(9999, minimum+1)
			}
		}
		for x := w.Width - 1; x >= 0; x-- {
			for y := w.Height - 1; y >= 0; y-- {
				if err := ctx.Err(); err != nil {
					return nil, false, err
				}
				i := x*w.Height + y
				if land[i] != landPass {
					continue
				}
				minimum := 9999
				for _, d := range [][2]int{{1, 1}, {1, 0}, {1, -1}, {0, -1}} {
					if n, ok := at(x, y, d[0], d[1]); ok {
						minimum = min(minimum, grid[n])
					}
				}
				if minimum < grid[i] {
					grid[i] = min(9999, minimum+1)
				}
			}
		}
		// ClipGF first removes exactly-three-zero-diagonal shoreline corners,
		// then clears those negative entries BEFORE ring transition counting.
		for x := 0; x < w.Width; x++ {
			for y := 0; y < w.Height; y++ {
				if err := ctx.Err(); err != nil {
					return nil, false, err
				}
				i := x*w.Height + y
				if grid[i] != 1 {
					continue
				}
				count := 0
				for _, d := range [][2]int{{1, -1}, {-1, -1}, {-1, 1}, {1, 1}} {
					if n, ok := at(x, y, d[0], d[1]); ok && grid[n] == 0 {
						count++
					}
				}
				if count == 3 {
					grid[i] = -grid[i]
				}
			}
		}
		for i, v := range grid {
			if err := ctx.Err(); err != nil {
				return nil, false, err
			}
			if v < 0 {
				grid[i] = 0
			}
		}
		for x := 0; x < w.Width; x++ {
			for y := 0; y < w.Height; y++ {
				if err := ctx.Err(); err != nil {
					return nil, false, err
				}
				i := x*w.Height + y
				if grid[i] != 1 {
					grid[i] = -grid[i]
					continue
				}
				count := 0
				previous := 0
				// Safety correction: initialize count/state when SE is off-map instead of
				// reading indeterminate locals. Missing public edges are outside, not hidden.
				if n, ok := at(x, y, 1, 1); ok {
					previous = grid[n]
				}
				up := previous < 1
				for _, d := range directions[1:] {
					if n, ok := at(x, y, d[0], d[1]); ok {
						v := grid[n]
						if v < 0 {
							v = -v
						}
						if up && v >= 1 {
							up = false
							count++
						} else if !up && v < 1 {
							up = true
							count++
						}
					}
				}
				if count < 3 {
					grid[i] = -grid[i]
				}
			}
		}
		for x := 0; x < w.Width; x++ {
			for y := 0; y < w.Height; y++ {
				point := [2]int{x, y}
				result[point] = result[point] || grid[x*w.Height+y] == 1
			}
		}
	}
	return result, true, nil
}
