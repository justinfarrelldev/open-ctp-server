package retail

import (
	"context"
	"fmt"
)

// ChokeObservedCell is authorized CURRENT native land/mountain classification,
// not a canonical hidden map handle. Current=false is unknown/stale, not water.
type ChokeObservedCell struct {
	X, Y          int
	Land, Current bool
}

type observedChokeClass struct{ Land, Current bool }

func prepareChokeObservation(ctx context.Context, cfg AnalysisGridConfig, cells []ChokeObservedCell) (map[[2]int]observedChokeClass, bool, error) {
	if ctx == nil {
		return nil, false, fmt.Errorf("choke observation requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if cfg.Resolution != 1 {
		return nil, false, fmt.Errorf("choke observation requires cell resolution")
	}
	if _, _, err := analysisGridDimensions(cfg); err != nil {
		return nil, false, err
	}
	if cfg.Width > MaxAnalysisGridCells/cfg.Height || len(cells) > MaxAnalysisGridCells {
		return nil, false, fmt.Errorf("choke observation exceeds geometry bound")
	}
	seen := make(map[[2]int]observedChokeClass, len(cells))
	current := true
	for _, cell := range cells {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		p := [2]int{cell.X, cell.Y}
		if _, duplicate := seen[p]; cell.X < 0 || cell.Y < 0 || cell.X >= cfg.Width || cell.Y >= cfg.Height || duplicate {
			return nil, false, fmt.Errorf("invalid/duplicate choke cell")
		}
		seen[p] = observedChokeClass{Land: cell.Land, Current: cell.Current}
		current = current && cell.Current
	}
	return seen, len(cells) == cfg.Width*cfg.Height && current, nil
}

// ObserveChokePoints is the shared corrected Grassfire8/ClipGF/SaveGF kernel.
// Complete-current admission is deliberate: an unseen coast changes directional
// propagation. AI070 initializes scan state/saturates distance; preserves WEST
// replacement, source scan/ring order and the initial negative-mark/clear pass.
// Public off-map edges are not hidden cells. No partial result certifies absence.
func ObserveChokePoints(ctx context.Context, cfg AnalysisGridConfig, cells []ChokeObservedCell) (map[[2]int]bool, bool, error) {
	_, complete, err := prepareChokeObservation(ctx, cfg, cells)
	if err != nil || !complete {
		return nil, false, err
	}
	return computeObservedChokePoints(ctx, cfg, cells)
}

// Both public entry points validate before entering this complete-input kernel.
func computeObservedChokePoints(ctx context.Context, cfg AnalysisGridConfig, cells []ChokeObservedCell) (map[[2]int]bool, bool, error) {
	land := make([]bool, len(cells))
	for _, cell := range cells {
		land[cell.X*cfg.Height+cell.Y] = cell.Land
	}
	at := func(x, y, dx, dy int) (int, bool) {
		x += dx
		y += dy
		if cfg.WrapX {
			x = (x + cfg.Width) % cfg.Width
		}
		if cfg.WrapY {
			y = (y + cfg.Height) % cfg.Height
		}
		return x*cfg.Height + y, x >= 0 && y >= 0 && x < cfg.Width && y < cfg.Height
	}
	directions := [...][2]int{{1, 1}, {1, 0}, {1, -1}, {0, -1}, {-1, -1}, {-1, 0}, {-1, 1}, {0, 1}}
	result := make(map[[2]int]bool, len(land))
	for _, landPass := range []bool{false, true} {
		grid := make([]int, len(land))
		for i, v := range land {
			if v == landPass {
				grid[i] = 9999
			}
		}
		for x := 0; x < cfg.Width; x++ {
			for y := 0; y < cfg.Height; y++ {
				if err := ctx.Err(); err != nil {
					return nil, false, err
				}
				i := x*cfg.Height + y
				if land[i] != landPass {
					continue
				}
				minimum := 9999
				for j, d := range [...][2]int{{-1, -1}, {-1, 0}, {-1, 1}, {0, 1}} {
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
		for x := cfg.Width - 1; x >= 0; x-- {
			for y := cfg.Height - 1; y >= 0; y-- {
				if err := ctx.Err(); err != nil {
					return nil, false, err
				}
				i := x*cfg.Height + y
				if land[i] != landPass {
					continue
				}
				minimum := 9999
				for _, d := range [...][2]int{{1, 1}, {1, 0}, {1, -1}, {0, -1}} {
					if n, ok := at(x, y, d[0], d[1]); ok {
						minimum = min(minimum, grid[n])
					}
				}
				if minimum < grid[i] {
					grid[i] = min(9999, minimum+1)
				}
			}
		}
		// Mark exactly-three-zero-diagonal shoreline corners, then CLEAR marked
		// cells before ring transitions. Omitting this pass invents L-corner chokes.
		for x := 0; x < cfg.Width; x++ {
			for y := 0; y < cfg.Height; y++ {
				if err := ctx.Err(); err != nil {
					return nil, false, err
				}
				i := x*cfg.Height + y
				if grid[i] != 1 {
					continue
				}
				count := 0
				for _, d := range [...][2]int{{1, -1}, {-1, -1}, {-1, 1}, {1, 1}} {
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
		for x := 0; x < cfg.Width; x++ {
			for y := 0; y < cfg.Height; y++ {
				if err := ctx.Err(); err != nil {
					return nil, false, err
				}
				i := x*cfg.Height + y
				if grid[i] != 1 {
					grid[i] = -grid[i]
					continue
				}
				count, previous := 0, 0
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
		for x := 0; x < cfg.Width; x++ {
			for y := 0; y < cfg.Height; y++ {
				p := [2]int{x, y}
				result[p] = result[p] || grid[x*cfg.Height+y] == 1
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	return result, true, nil
}
