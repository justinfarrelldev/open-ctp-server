package engine

import (
	"fmt"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Only positive authorized contributions cross this numeric boundary. Unknown
// partial/stale choke geography is NOT a complete all-false world certificate.
// Huts may be sticky own memory; choke masks require COMPLETE CURRENT sight.
func (s *nativeSourceResolutionSession) observedMiscTargets(chokes, huts bool) ([]retail.MapGoalMiscObservation, error) {
	if s.state.Topology == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if err := s.state.Topology.Validate(); err != nil {
		return nil, err
	}
	cfg := retail.AnalysisGridConfig{Width: s.state.Topology.Width, Height: s.state.Topology.Height, Resolution: 1, WrapX: s.state.Topology.WrapX(), WrapY: s.state.Topology.WrapY()}
	if err := retail.ValidateAnalysisGridConfig(cfg); err != nil {
		return nil, err
	}
	visible := MovementSight(*s.state, s.actor, true)
	remembered := map[string]bool{}
	if huts {
		for _, seen := range s.state.Fog {
			if err := s.pollContext(); err != nil {
				return nil, err
			}
			if seen.PlayerID != s.actor || visible[seen.TileID] || seen.Ruin == nil || !*seen.Ruin {
				continue
			}
			if seen.Turn < 1 || seen.Turn > s.state.Phase.Turn {
				return nil, fmt.Errorf("invalid own remembered hut date")
			}
			remembered[seen.TileID] = true
		}
	}
	var prepared *rules.PreparedNativeConnectivity
	var err error
	if chokes {
		prepared, err = rules.PrepareNativeConnectivity(s.runtime.NativeConnectivity)
		if err != nil {
			return nil, err
		}
	}
	// Group only completed CURRENT visible improvements, matching the public
	// environment projection. No hidden installation identity supplies a mask.
	improvements := map[string][]string{}
	unknown := map[string]bool{}
	sensitive := map[string]bool{}
	needsActual := map[string]bool{}
	if prepared != nil {
		for _, definition := range s.runtime.NativeConnectivity.Improvements {
			sensitive[definition.ID] = definition.AddsLand || definition.CanalTunnel
		}
	}
	if prepared != nil {
		for _, overlay := range s.state.Overlays {
			if err := s.pollContext(); err != nil {
				return nil, err
			}
			if !visible[overlay.TileID] || overlay.Remaining > 0 {
				continue
			}
			if overlay.Kind != "improvement" || overlay.ImprovementID == "" {
				unknown[overlay.TileID] = true
				continue
			}
			improvements[overlay.TileID] = append(improvements[overlay.TileID], overlay.ImprovementID)
			needsActual[overlay.TileID] = needsActual[overlay.TileID] || sensitive[overlay.ImprovementID]
		}
	}
	cells := []retail.ChokeObservedCell{}
	facts := map[[2]int]retail.MapGoalMiscObservation{}
	for _, tile := range s.state.Tiles {
		if err := s.pollContext(); err != nil {
			return nil, err
		}
		current := visible[tile.ID]
		if !current && !remembered[tile.ID] {
			continue
		}
		point := [2]int{tile.X, tile.Y}
		if tile.X < 0 || tile.Y < 0 || tile.X >= cfg.Width || tile.Y >= cfg.Height {
			return nil, fmt.Errorf("invalid authorized misc handle geometry")
		}
		if huts && (current && tile.Ruin != nil || !current && remembered[tile.ID]) {
			facts[point] = retail.MapGoalMiscObservation{X: tile.X, Y: tile.Y, Hut: true, BasedOnMemory: !current}
		}
		if remembered[tile.ID] {
			delete(remembered, tile.ID)
		}
		if current && prepared != nil && !unknown[tile.ID] {
			if cell, known := prepared.Cell(effectiveTerrainAtTile(*s.state, tile), improvements[tile.ID]); known {
				// AI088: retained road/canal identity cannot reconstruct
				// historical terrain conversion/category mutations. Prefer the
				// actual owned current environment; missing history stays unknown.
				if tile.NativeEnvironment != nil {
					environment, err := sourceCellEnvironmentPrepared(*s.state, tile, s.runtime)
					if err == ErrNativeEconomyUnavailable {
						continue
					}
					if err != nil {
						return nil, err
					}
					cell.Movement = environment.Movement
				} else if needsActual[tile.ID] {
					continue
				}
				cells = append(cells, retail.ChokeObservedCell{X: tile.X, Y: tile.Y, Land: cell.Movement&(rules.NativeMoveLand|rules.NativeMoveMountain) != 0, Current: true})
			}
		}
	}
	if len(remembered) > 0 {
		return nil, fmt.Errorf("remembered own hut handle unknown")
	}
	if prepared != nil {
		points, known, err := retail.ObserveChokePoints(s.ctx, cfg, cells)
		if err != nil {
			return nil, err
		}
		if known {
			for point, positive := range points {
				if positive {
					fact := facts[point]
					fact.X, fact.Y, fact.Choke = point[0], point[1], true
					facts[point] = fact
				}
			}
		}
	}
	result := make([]retail.MapGoalMiscObservation, 0, len(facts))
	for _, fact := range facts {
		result = append(result, fact)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].X != result[j].X {
			return result[i].X < result[j].X
		}
		return result[i].Y < result[j].Y
	})
	if err := s.pollContext(); err != nil {
		return nil, err
	}
	return result, nil
}
