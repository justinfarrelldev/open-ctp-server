package retail

import (
	"context"
	"fmt"
)

// ObserveChokePoint can prove a NON-choke without certifying the whole world.
// In Grassfire8 a uniform, current interior 3x3 gives the center distance >=2
// in its terrain pass and 0 in the other pass. ClipGF/SaveGF only select 1.
// Thus no unseen coast, scan predecessor or shoreline clipping can change this
// result. All other partial observations remain UNKNOWN, not false/estimated.
// The complete-current fallback is the same corrected source kernel used by
// target generation; this does not replace it with a local choke heuristic.
func ObserveChokePoint(ctx context.Context, cfg AnalysisGridConfig, cells []ChokeObservedCell, x, y int) (bool, bool, error) {
	observed, complete, err := prepareChokeObservation(ctx, cfg, cells)
	if err != nil {
		return false, false, err
	}
	if x < 0 || y < 0 || x >= cfg.Width || y >= cfg.Height {
		return false, false, fmt.Errorf("invalid choke observation target")
	}
	center, found := observed[[2]int{x, y}]
	uniform := found && center.Current
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			nx, ny := x+dx, y+dy
			if cfg.WrapX {
				nx = (nx + cfg.Width) % cfg.Width
			}
			if cfg.WrapY {
				ny = (ny + cfg.Height) % cfg.Height
			}
			neighbor, present := observed[[2]int{nx, ny}]
			uniform = uniform && nx >= 0 && ny >= 0 && nx < cfg.Width && ny < cfg.Height && present && neighbor.Current && neighbor.Land == center.Land
		}
	}
	if uniform {
		return false, true, ctx.Err()
	}
	if !complete {
		return false, false, nil
	}
	points, known, err := computeObservedChokePoints(ctx, cfg, cells)
	if err != nil || !known {
		return false, false, err
	}
	return points[[2]int{x, y}], true, nil
}
