package engine

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeWorldEcologyTrial(ctx context.Context, state *State) (State, *rules.RuntimeRules, error) {
	if ctx == nil || state == nil {
		return State{}, nil, fmt.Errorf("native world callback requires context/state")
	}
	if err := ctx.Err(); err != nil {
		return State{}, nil, err
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return State{}, nil, err
	}
	if !nativeWorldEcologyEnabled(runtime) || state.Pollution == nil || state.Pollution.Native == nil {
		return State{}, nil, ErrNativeEconomyUnavailable
	}
	if err := validateNativeWorldEcologyCache(*state, runtime); err != nil {
		return State{}, nil, err
	}
	next, err := canonicalClone(*state)
	if err != nil {
		return State{}, nil, err
	}
	copyAIObservationTrace(&next, *state)
	if err := ctx.Err(); err != nil {
		return State{}, nil, err
	}
	return next, runtime, nil
}
func nativeRetainedPlayerPollution(ctx context.Context, state State) (int64, error) {
	total := int64(0)
	for _, player := range state.Players {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		nation := nationForID(&state, player.NationID)
		if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.Ecology == nil {
			return 0, ErrNativeEconomyUnavailable
		}
		p := nation.NativeEconomy.Ecology
		if err := validateNativePlayerEcology(state, p, player.ID); err != nil {
			return 0, err
		}
		total += p.PollutionHistory[0]
		if total > math.MaxInt32 {
			return 0, fmt.Errorf("native global player pollution exceeds sint32")
		}
	}
	return total, nil
}
func nativeWorldPollutionReduction(state State, runtime *rules.RuntimeRules) (int64, error) {
	assets := map[string]rules.NativeEconomyAsset{}
	for _, asset := range runtime.NativeEconomy.Wonders {
		assets[asset.ID] = asset
	}
	total := int64(0)
	for _, built := range state.Wonders {
		if built.Destroyed {
			continue
		}
		asset, known := assets[built.ID]
		if !known {
			return 0, ErrNativeEconomyUnavailable
		}
		fields, err := asset.Fields()
		if err != nil {
			return 0, err
		}
		for _, f := range fields {
			if f.Key != "ReduceWorldPollution" {
				continue
			}
			if len(f.Values) != 1 || len(f.Fields) != 0 {
				return 0, ErrNativeEconomyUnavailable
			}
			value, err := strconv.ParseInt(f.Values[0], 10, 32)
			if err != nil || value < 0 {
				return 0, ErrNativeEconomyUnavailable
			}
			total += int64(value)
			if total > math.MaxInt32 {
				return 0, fmt.Errorf("native world pollution reduction overflow")
			}
		}
	}
	return total, nil
}

// BeginNativeEconomyWorldEcology is Pollution::BeginTurn, after the actual
// player's BeginTurnAllCities. It does NOT shift the global history array.
// The ordinary versioned phase driver owns when this canonical hook may run.
func BeginNativeEconomyWorldEcology(ctx context.Context, state *State, actor string) error {
	next, runtime, err := nativeWorldEcologyTrial(ctx, state)
	if err != nil {
		return err
	}
	if _, known := playerByIDValue(next, actor); !known {
		return ErrNativeEconomyUnavailable
	}
	p := next.Pollution.Native
	if p.EndTurn >= next.Phase.Turn {
		return fmt.Errorf("native world round already ended")
	}
	if p.BeginTurn != next.Phase.Turn {
		if next.Phase.Turn-p.BeginTurn != 1 || p.EndTurn != p.BeginTurn {
			return fmt.Errorf("native world pollution missing round")
		}
		p.BeginTurn = next.Phase.Turn
		p.BeginActors = []string{}
	}
	for _, old := range p.BeginActors {
		if old == actor {
			return fmt.Errorf("native world pollution begin repeated")
		}
	}
	if !runtime.PollutionDisabled {
		levels, err := nativeRetainedPlayerPollution(ctx, next)
		if err != nil {
			return err
		}
		reduction, err := nativeWorldPollutionReduction(next, runtime)
		if err != nil {
			return err
		}
		level := next.Pollution.History[0] + levels - reduction
		if level < math.MinInt32 || level > math.MaxInt32 {
			return fmt.Errorf("native global pollution level exceeds sint32")
		}
		next.Pollution.LastPollutionLevel = level
		trigger := runtimePollutionTrigger(next, runtime.PollutionTriggers)
		phase := next.Pollution.Phase
		if phase < 0 || phase >= len(trigger.TriggerLevels) || len(trigger.DisasterTypes) != len(trigger.TriggerLevels) {
			return ErrNativeEconomyUnavailable
		}
		if reduction == 0 && level > trigger.TriggerLevels[phase] {
			kind := trigger.DisasterTypes[phase]
			switch kind {
			case "POLLUTION_OZONE_DISASTER":
				if err := applyNativeOzone(ctx, &next, runtime); err != nil {
					return err
				}
			case "POLLUTION_WARNING_DISASTER":
			case "POLLUTION_FLOOD_DISASTER":
				if next.Pollution.GWPhase == math.MaxInt32 {
					return fmt.Errorf("native warming phase overflow")
				}
				if err := applyNativeGlobalWarming(ctx, &next, runtime, next.Pollution.GWPhase); err != nil {
					return err
				}
				next.Pollution.GWPhase++
			default:
				return fmt.Errorf("unknown native pollution disaster %s", kind)
			}
			next.Pollution.LastDisaster = kind
			next.Pollution.LastTriggerLevel = trigger.TriggerLevels[phase]
			if phase < len(trigger.TriggerLevels)-1 {
				next.Pollution.Phase++
			}
			p.EventTriggered = true
			p.EventTriggerNextRound = 0
		} else {
			if p.EventTriggerNextRound == math.MinInt32 {
				return fmt.Errorf("native pollution event counter overflow")
			}
			p.EventTriggerNextRound--
		}
	}
	p.BeginActors = append(p.BeginActors, actor)
	if err := ctx.Err(); err != nil {
		return err
	}
	*state = next
	return nil
}

// EndNativeEconomyWorldEcology is actual Pollution::EndRound. Player end-turn
// histories must already reflect their actual source callbacks; no tile proxy.
func EndNativeEconomyWorldEcology(ctx context.Context, state *State) error {
	next, _, err := nativeWorldEcologyTrial(ctx, state)
	if err != nil {
		return err
	}
	p := next.Pollution.Native
	if p.EndTurn == next.Phase.Turn {
		return fmt.Errorf("native global pollution end repeated")
	}
	if p.EndTurn != next.Phase.Turn-1 || p.BeginTurn != next.Phase.Turn || len(next.Players) > 0 && len(p.BeginActors) == 0 {
		return fmt.Errorf("native global pollution missing round/begin")
	}
	levels, err := nativeRetainedPlayerPollution(ctx, next)
	if err != nil {
		return err
	}
	total := next.Pollution.History[0] + levels
	if total < math.MinInt32 || total > math.MaxInt32 {
		return fmt.Errorf("native global pollution history overflow")
	}
	copy(next.Pollution.History[1:], next.Pollution.History[:4])
	next.Pollution.History[0] = total
	next.Pollution.Trend = rules.RetailPollutionTrend(next.Pollution.History)
	p.EndTurn = next.Phase.Turn
	if err := ctx.Err(); err != nil {
		return err
	}
	*state = next
	return nil
}

type nativeWorldGrid struct {
	state         *State
	runtime       *rules.RuntimeRules
	indices       map[[2]int]int
	tileIDs       map[string]int
	occupiedTiles map[string]bool
	width, height int
}

func newNativeWorldGrid(ctx context.Context, state *State, runtime *rules.RuntimeRules) (*nativeWorldGrid, error) {
	if state.Topology == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	w, h := state.Topology.Width, state.Topology.Height
	if w <= 0 || h <= 0 || h > len(state.Tiles) || w > len(state.Tiles)/h || w*h != len(state.Tiles) {
		return nil, fmt.Errorf("native world event requires complete pinned grid")
	}
	g := &nativeWorldGrid{state: state, runtime: runtime, indices: map[[2]int]int{}, tileIDs: map[string]int{}, occupiedTiles: map[string]bool{}, width: w, height: h}
	for n, tile := range state.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if tile.X < 0 || tile.X >= w || tile.Y < 0 || tile.Y >= h {
			return nil, ErrNativeEconomyUnavailable
		}
		key := [2]int{tile.X, tile.Y}
		if _, dup := g.indices[key]; dup {
			return nil, fmt.Errorf("duplicate native world cell")
		}
		if _, known := runtime.Movement.Terrain(tile.Terrain); !known {
			return nil, ErrNativeEconomyUnavailable
		}
		g.indices[key] = n
		if _, dup := g.tileIDs[tile.ID]; dup {
			return nil, fmt.Errorf("duplicate native world tile identity")
		}
		g.tileIDs[tile.ID] = n
	}
	for _, unit := range state.Units {
		if unit.TransportID == "" && unit.TileID != "" {
			g.occupiedTiles[unit.TileID] = true
		}
	}
	return g, nil
}
func (g *nativeWorldGrid) water(index int) bool {
	terrain, _ := g.runtime.Movement.Terrain(g.state.Tiles[index].Terrain)
	return terrain.Allows(DomainSea)
}
func (g *nativeWorldGrid) neighbors(index int) []int {
	tile := g.state.Tiles[index]
	out := []int{}
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			point, valid := g.state.coordinate(tile.X+dx, tile.Y+dy)
			if !valid {
				continue
			}
			if n, known := g.indices[point]; known {
				out = append(out, n)
			}
		}
	}
	return out
}
func (g *nativeWorldGrid) removeBeaches() error {
	for n := range g.state.Tiles {
		if g.state.Tiles[n].Terrain == "TERRAIN_WATER_BEACH" {
			if _, known := g.runtime.Movement.Terrain("TERRAIN_WATER_SHALLOW"); !known {
				return ErrNativeEconomyUnavailable
			}
			g.state.Tiles[n].Terrain = "TERRAIN_WATER_SHALLOW"
		}
	}
	return nil
}
func (g *nativeWorldGrid) makeBeaches(ctx context.Context) error {
	for y := 0; y < g.height; y++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		for x := 0; x < g.width; x++ {
			n := g.indices[[2]int{x, y}]
			if !g.water(n) {
				continue
			}
			surrounded := true
			for _, other := range g.neighbors(n) {
				surrounded = surrounded && g.water(other)
			}
			if !surrounded {
				if _, known := g.runtime.Movement.Terrain("TERRAIN_WATER_BEACH"); !known {
					return ErrNativeEconomyUnavailable
				}
				g.state.Tiles[n].Terrain = "TERRAIN_WATER_BEACH"
				g.state.Tiles[n].River = false
			}
		}
	}
	return nil
}
func applyNativeOzone(ctx context.Context, state *State, runtime *rules.RuntimeRules) error {
	if state.RetailRNG == nil {
		return fmt.Errorf("native ozone requires actual global RNG")
	}
	g, err := newNativeWorldGrid(ctx, state, runtime)
	if err != nil {
		return err
	}
	if _, known := runtime.Movement.Terrain("TERRAIN_DEAD"); !known {
		return ErrNativeEconomyUnavailable
	}
	if err := g.removeBeaches(); err != nil {
		return err
	}
	profile := runtime.NativeEconomy.WorldEcology
	for y := 0; y < g.height; y++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		band := len(profile.Meridians)
		for n, fraction := range profile.Meridians {
			if y < int(fraction*float64(g.height)) {
				band = n
				break
			}
		}
		probability := profile.Ozone[band].Probability
		for x := 0; x < g.width; x++ {
			n := g.indices[[2]int{x, y}]
			tile := &state.Tiles[n]
			terrain, _ := runtime.Movement.Terrain(tile.Terrain)
			if !terrain.Allows(DomainLand) {
				continue
			}
			if float64(state.RetailRNG.Raw())*(1.0/1000000000.0) < probability {
				tile.Terrain = "TERRAIN_DEAD"
				tile.GoodID = ""
				removeOverlaysOnTile(state, tile.ID)
			}
		}
	}
	return g.makeBeaches(ctx)
}
