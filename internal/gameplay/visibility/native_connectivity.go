package visibility

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// ProjectNativeConnectivity derives current public environment facts in one
// sparse pass from already-authorized DTOs. It never reads canonical geography.
// Old remembered cells deliberately acquire no fresh connectivity information.
func ProjectNativeConnectivity(ctx context.Context, tiles []TileProjection, turn int, profile *rules.RuntimeNativeConnectivity) error {
	if ctx == nil {
		return fmt.Errorf("native connectivity requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(tiles) > 1<<20 {
		return fmt.Errorf("native connectivity tile bound")
	}
	prepared, err := rules.PrepareNativeConnectivity(profile)
	if err != nil {
		return err
	}
	for index := range tiles {
		if err := ctx.Err(); err != nil {
			return err
		}
		tile := &tiles[index]
		tile.NativeConnectivity = nil
		if tile.Stale || tile.Observed != turn || prepared == nil {
			continue
		}
		ids := []string{}
		known := true
		if len(tile.Overlays) > 1<<20 {
			return fmt.Errorf("native connectivity overlay bound")
		}
		for _, o := range tile.Overlays {
			if err := ctx.Err(); err != nil {
				return err
			}
			if o.Remaining > 0 {
				continue
			}
			if o.Kind == "improvement" && o.ImprovementID != "" {
				ids = append(ids, o.ImprovementID)
			} else {
				known = false
				break
			}
		}
		if !known {
			continue
		}
		if cell, ok := prepared.Cell(tile.Terrain, ids); ok {
			tile.NativeConnectivity = &cell
		}
	}
	return nil
}
