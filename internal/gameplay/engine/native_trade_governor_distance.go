package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// SourceTradePolicyDistance implements tradeutil's APPROXIMATE freight quote
// on an EXPLICITLY selected source-direction RECT projection. It is NOT an A*
// path quote, a permission to trade, or a raw MapPoint coordinate conversion.
// Native ScreenPoint wrap geometry is deliberately NOT inferred from old pins.
func SourceTradePolicyDistance(s State, sourceID, destinationID string) (int32, error) {
	r, err := runtimeRulesForState(s)
	if err != nil {
		return 0, err
	}
	if r == nil || r.NativeTradeRoutes == nil || r.NativeTradeRoutes.GovernorDistanceVersion != rules.NativeTradeGovernorDistanceVersion {
		return 0, ErrNativeEconomyUnavailable
	}
	source, known := cityByID(s, sourceID)
	if !known {
		return 0, ErrNativeEconomyUnavailable
	}
	destination, known := cityByID(s, destinationID)
	if !known {
		return 0, ErrNativeEconomyUnavailable
	}
	from, known := tileByID(s, source.TileID)
	if !known {
		return 0, ErrNativeEconomyUnavailable
	}
	to, known := tileByID(s, destination.TileID)
	if !known {
		return 0, ErrNativeEconomyUnavailable
	}
	distance, err := nativeProjectedTradeNormalizedDistance(s.Topology, from, to)
	if err != nil {
		return 0, err
	}
	return nativeTradePolicyFreightDistance(distance, r.NativeTradeRoutes.CaravanCoefficient)
}

// In source ScreenPoint lattice coordinates, (|u+v|+|u-v|)/2=max(|u|,|v|).
// The declared RECT compatibility projection uses its own unit-hop lattice and
// public wrap axes. This is a versioned geometric policy boundary, NOT a claim
// that native MapPoint rectangles/parity/wrap axes are the same as server RECT.
func nativeProjectedTradeNormalizedDistance(g *topology.Grid, from, to Tile) (int32, error) {
	if g == nil {
		return 0, ErrNativeEconomyUnavailable
	}
	if err := g.Validate(); err != nil {
		return 0, err
	}
	if g.Width > math.MaxInt32 || g.Height > math.MaxInt32 {
		return 0, fmt.Errorf("projected normalized geometry exceeds source SINT32")
	}
	for _, tile := range []Tile{from, to} {
		if tile.X < 0 || tile.Y < 0 || tile.X >= g.Width || tile.Y >= g.Height {
			return 0, fmt.Errorf("projected quote endpoint outside actual public geometry")
		}
	}
	x, y := g.Delta(from.X, from.Y, to.X, to.Y)
	dx, dy := int64(x), int64(y)
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	return int32(max(dx, dy)), nil
}

// Preserve each source FLOAT assignment around the double constant/getter and
// +.5. Do NOT round with math.Round or replace with the accurate route cost.
func nativeTradePolicyFreightDistance(distance int32, coefficient float64) (int32, error) {
	if distance < 0 || coefficient < 0 || math.IsNaN(coefficient) || math.IsInf(coefficient, 0) {
		return 0, fmt.Errorf("invalid source approximate freight inputs")
	}
	cost := float32(distance)
	cost = float32(float64(cost) * 5) // World::CalcTerrainFreightCost is literally5.
	cost = float32(float64(cost)*coefficient + .5)
	if cost < 1 {
		cost = 1
	}
	amount := float64(cost)
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount > math.MaxInt32 {
		return 0, fmt.Errorf("source approximate freight overflows SINT32")
	}
	return int32(cost), nil
}
