package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Explicit server RECT projection of cached source size/vision flags, not raw
// skew MapPoint equivalence. Missing state is unknown, never inferred from Fog.
const NativeCitySizeVersion = "ctp2-city-size-rect-vision-v1"

type NativeCitySizeState struct {
	Version      string  `json:"version"`
	Index        int     `json:"index"`
	VisionAdded  bool    `json:"vision_added"`
	VisionRadius float64 `json:"vision_radius"`
}

func (p *NativeCitySizeState) UnmarshalJSON(raw []byte) error {
	type plain NativeCitySizeState
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	value := NativeCitySizeState(next)
	if err := validateNativeCitySizeValue(&value); err != nil {
		return err
	}
	*p = value
	return nil
}

func validateNativeCitySizeValue(p *NativeCitySizeState) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeCitySizeVersion || p.Index < 0 || p.Index > math.MaxInt32 || math.IsNaN(p.VisionRadius) || math.IsInf(p.VisionRadius, 0) || p.VisionRadius < 0 || p.VisionRadius > 64 || !p.VisionAdded && p.VisionRadius != 0 {
		return fmt.Errorf("invalid source city size/vision history")
	}
	return nil
}

// Vision::FillCircle biases the floating radius before truncating its mask.
// This is the explicit RECT projection, not raw MapPoint conversion/wrapping.
func nativeCityVisionCircle(radius float64) (int, int) { r := radius + .5; return int(r), int(r * r) }

// Sticky exploration contains owned handles only; it never reconstructs hidden
// city/stat histories. Current visible details still use the shared observer.
func addNativeCityVisionExploration(ctx context.Context, state *State, city City) error {
	if ctx == nil || state == nil || city.NativeEconomy == nil || city.NativeEconomy.Size == nil {
		return ErrNativeEconomyUnavailable
	}
	p := city.NativeEconomy.Size
	if err := validateNativeCitySizeValue(p); err != nil {
		return err
	}
	if !p.VisionAdded {
		return nil
	}
	center, ok := tileByID(*state, city.TileID)
	if !ok || state.Topology == nil {
		return ErrNativeEconomyUnavailable
	}
	geometry := *state.Topology
	radius, squared := nativeCityVisionCircle(p.VisionRadius)
	known := make(map[string]bool)
	for _, row := range state.Fog {
		if row.PlayerID == city.OwnerID {
			known[row.TileID] = true
		}
	}
	// Cancellation can invoke caller code. Prepare exploration against the
	// same owned coordinates and turn throughout, and publish no prefix.
	tiles := append([]Tile(nil), state.Tiles...)
	turn := state.Phase.Turn
	var discovered []FogObservation
	for _, tile := range tiles {
		if err := ctx.Err(); err != nil {
			return err
		}
		dx, dy := geometry.Delta(center.X, center.Y, tile.X, tile.Y)
		if dx < -radius || dx > radius || dy < -radius || dy > radius || dx*dx+dy*dy > squared {
			continue
		}
		if !known[tile.ID] {
			discovered = append(discovered, FogObservation{PlayerID: city.OwnerID, TileID: tile.ID, Turn: turn})
			known[tile.ID] = true
		}
	}
	state.Fog = append(state.Fog, discovered...)
	return nil
}

func cloneNativeCitySize(p *NativeCitySizeState) *NativeCitySizeState {
	if p == nil {
		return nil
	}
	next := *p
	return &next
}

func validateNativeCitySize(city City, runtime *rules.RuntimeRules) error {
	if city.NativeEconomy == nil || city.NativeEconomy.Size == nil {
		return nil
	}
	p := city.NativeEconomy.Size
	if err := validateNativeCitySizeValue(p); err != nil {
		return err
	}
	if runtime == nil || runtime.NativeEconomy == nil || runtime.NativeEconomy.Geometry != rules.NativeEconomyGeometry || p.Index >= len(runtime.NativeEconomy.Sizes) || city.Population < 0 || p.Index != nativeSizeIndex(runtime.NativeEconomy, city.Population) {
		return ErrNativeEconomyUnavailable
	}
	if p.VisionAdded && p.VisionRadius != runtime.NativeEconomy.Sizes[p.Index].VisionRadius {
		return fmt.Errorf("source city vision does not match retained size")
	}
	return nil
}
