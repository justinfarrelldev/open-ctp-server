package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A pure physical scheduling calculation, NOT a source admission/token, actual
// queued event, or historical authority. The future owning NukeCity handler must
// bind immutable constants, validate real history and insert via its ONE session.
// insertionOrder is AddEvent CALL order; repeated AfterCurrent insertion executes
// it in reverse before older successors. Never deduplicate repeated cell targets.
type nativeNuclearPollutionPlan struct {
	insertionOrder []string
	nextRNG        *ctp2rng.State
	pollution      int32
}

func planNativeNuclearPollution(ctx context.Context, state State, centerID string, constants *rules.NativeNuclearPollution) (nativeNuclearPollutionPlan, error) {
	var out nativeNuclearPollutionPlan
	if ctx == nil || state.NativeSourcePreflight {
		return out, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if err := rules.ValidateNativeNuclearPollution(constants); err != nil {
		return out, err
	}
	if state.Topology == nil || constants.KillTileAttempts > 0 && state.RetailRNG == nil {
		return out, ErrNativeEconomyUnavailable
	}
	if state.RetailRNG != nil {
		if err := state.RetailRNG.Validate(); err != nil {
			return out, err
		}
		if uint64(constants.KillTileAttempts) > math.MaxUint64-state.RetailRNG.Calls {
			return out, fmt.Errorf("source nuclear RNG call count exhausted")
		}
	}
	grid := state.Topology
	if err := grid.Validate(); err != nil {
		return out, err
	}
	if grid.Height > len(state.Tiles) || grid.Width > len(state.Tiles)/grid.Height || grid.Width*grid.Height != len(state.Tiles) {
		return out, fmt.Errorf("nuclear source geometry is incomplete")
	}
	cells := make(map[[2]int]string, len(state.Tiles))
	ids := make(map[string]bool, len(state.Tiles))
	var center Tile
	found := false
	for _, tile := range state.Tiles {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		position := [2]int{tile.X, tile.Y}
		if tile.ID == "" || ids[tile.ID] || cells[position] != "" || tile.X < 0 || tile.X >= grid.Width || tile.Y < 0 || tile.Y >= grid.Height {
			return out, fmt.Errorf("invalid source nuclear cell geometry")
		}
		cells[position] = tile.ID
		ids[tile.ID] = true
		if tile.ID == centerID {
			center = tile
			found = true
		}
	}
	if !found {
		return out, ErrNativeEconomyUnavailable
	}
	hasCity := false
	for _, city := range state.Cities {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if city.TileID != centerID {
			continue
		}
		if hasCity || city.ID == "" {
			return out, fmt.Errorf("invalid nuclear center city")
		}
		hasCity = true
	}
	out.insertionOrder = make([]string, 0, int(constants.KillTileAttempts)+1)
	if !hasCity {
		out.insertionOrder = append(out.insertionOrder, centerID)
	}
	if state.RetailRNG != nil {
		rng := *state.RetailRNG
		out.nextRNG = &rng
	}
	out.pollution = constants.Pollution
	for attempt := int32(0); attempt < constants.KillTileAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nativeNuclearPollutionPlan{}, err
		}
		// Pollution.cpp647 calls Next(NOWHERE) BEFORE GetNeighborPosition, including
		// failed edges. WORLD_DIRECTION has the same explicit source-to-RECT offsets
		// as source trade; Grid.Neighbors would incorrectly uniquify tiny wraps.
		direction := out.nextRNG.Next(len(sourceRouteOffsets))
		step := sourceRouteOffsets[direction]
		x, y, valid := grid.Normalize(center.X+step[0], center.Y+step[1])
		if valid {
			out.insertionOrder = append(out.insertionOrder, cells[[2]int{x, y}])
		}
	}
	if err := ctx.Err(); err != nil {
		return nativeNuclearPollutionPlan{}, err
	}
	return out, nil
}
