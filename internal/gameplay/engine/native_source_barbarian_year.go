package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// BeginYear173 returns before FirstTurn; otherwise it consumes one shared
// Next(10000) before inspecting the map. LastTurn gates AddBarbarians only.
func nativeSourceBarbarianYearRoll(round int32, before ctp2rng.State, risk *rules.RuntimeRisk) (ctp2rng.State, bool, error) {
	if round < 0 || risk == nil || risk.FirstTurn < 0 || risk.BarbarianChanceBPS < 0 || risk.BarbarianChanceBPS > 10000 || before.Validate() != nil || before.Calls == math.MaxUint64 {
		return before, false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if int64(round) < int64(risk.FirstTurn) {
		return before, false, nil
	}
	after := before
	hit := after.Next(10000) < risk.BarbarianChanceBPS
	return after, hit, nil
}

// BeginYear193–255. This uses the server's wrapped rectangular map and current
// sight projection, not raw MapPoint storage coordinates or explored fog.
// The source's single-human loop continued instead of breaking on a visible
// normal empire. Apply the same all-normal-player visibility guard in both
// branches. Unsuccessful placement at the chosen center never retries search.
func nativeSourceAnnualBarbarianSite(ctx context.Context, state *State, risk *rules.RuntimeRisk) (string, error) {
	grid := state.Topology
	if grid == nil || grid.Validate() != nil || grid.Width > math.MaxInt16 || grid.Height > math.MaxInt16 || len(state.Tiles) == 0 || risk.MinimumDistance < 0 || risk.MinimumDistance > math.MaxInt32 {
		return "", ErrNativeSourceTurnCallbacksUnavailable
	}
	var human string
	humans := 0
	for _, p := range state.Players {
		if p.Lifecycle == PlayerActive && p.Controller == ControllerHuman && !isBarbarianPlayer(*state, p.ID) {
			human = p.ID
			humans++
		}
	}
	visible := make(map[string]bool)
	for _, p := range state.Players {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if p.Lifecycle == PlayerActive && !isBarbarianPlayer(*state, p.ID) {
			for id := range movementSightCache.query(*state, p.ID, false) {
				visible[id] = true
			}
		}
	}
	index := barbarianTileIndex(*state)
	rng := state.RetailRNG // owned by the current StartNewYear trial
	check := func(draws uint64) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if rng == nil || draws > math.MaxUint64-rng.Calls {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		return nil
	}
	if humans != 1 {
		for tries := 0; tries < 400; tries++ {
			if err := check(2); err != nil {
				return "", err
			}
			point := [2]int{rng.Next(grid.Width), rng.Next(grid.Height)}
			if tile, known := index[point]; known && !visible[tile.ID] {
				return tile.ID, nil
			}
		}
		return "", nil
	}
	// m_all_cities order is encounter order for the single origin draw; the
	// canonical city slice is not that array. Resolve all its positions once.
	ids, err := SourceActorCityRoster(*state, human)
	if err != nil || len(ids) == 0 {
		return "", err
	}
	cities := make([]Tile, 0, len(ids))
	for _, id := range ids {
		city, known := cityByID(*state, id)
		if !known {
			return "", ErrNativeSourceTurnCallbacksUnavailable
		}
		tile, known := tileByID(*state, city.TileID)
		if !known {
			return "", ErrNativeSourceTurnCallbacksUnavailable
		}
		cities = append(cities, tile)
	}
	if err := check(1); err != nil {
		return "", err
	}
	current := cities[rng.Next(len(cities))]
	visited := map[string]bool{current.ID: true}
	minSquared := int64(risk.MinimumDistance) * int64(risk.MinimumDistance)
	for step := 0; step < 4000; step++ {
		if err := check(1); err != nil {
			return "", err
		}
		neighbors := barbarianNeighbors(*state, current, index)
		candidate := neighbors[rng.Next(len(neighbors))]
		if candidate.ID == "" || visited[candidate.ID] {
			continue
		}
		current = candidate
		visited[current.ID] = true
		if isWaterTerrain(EffectiveTerrain(*state, current.ID)) || visible[current.ID] {
			continue
		}
		close := false
		for _, city := range cities {
			// Player::GetNearestCity uses sqrt(MapPoint::GetSquaredDistance).
			// Compare squared distances in the server's rectangular projection.
			dx, dy := state.TileDelta(current, city)
			if int64(dx)*int64(dx)+int64(dy)*int64(dy) < minSquared {
				close = true
				break
			}
		}
		if !close {
			return current.ID, nil
		}
	}
	return "", nil
}

func (s *nativeSourceResolutionSession) runNativeSourceBarbarianYear(ref NativeSourceCallbackReference) error {
	rng, hit, err := nativeSourceBarbarianYearRoll(ref.PlayerRound, *s.state.RetailRNG, s.runtime.Risk)
	if err != nil {
		return err
	}
	s.state.RetailRNG = &rng
	if !hit {
		return nil
	}
	// Source slot 0 is selected BEFORE StartNewYear. Only the legacy annual
	// simulator/hut path may create a dormant player or change active order.
	if s.state.Barbarians == nil || s.state.Barbarians.PlayerID != ref.Actor {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	center, err := nativeSourceAnnualBarbarianSite(s.ctx, s.state, s.runtime.Risk)
	if err != nil || center == "" {
		return err
	}
	_, err = addBarbariansAtRound(s.state, center, false, int(ref.PlayerRound), s.runtime, s)
	return err
}
