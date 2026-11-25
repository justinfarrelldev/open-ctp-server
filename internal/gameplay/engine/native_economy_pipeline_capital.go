package engine

import (
	"container/heap"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeCapitalCostVersion = "ctp2-source-capital-cost-v1"

type NativeCapitalCostState struct {
	Version   string `json:"version"`
	OwnerID   string `json:"owner_id"`
	CityID    string `json:"city_id"`
	RulesHash string `json:"rules_hash"`
	Turn      int    `json:"turn"`
	Cost      int    `json:"cost"`
}

func (p *NativeCapitalCostState) UnmarshalJSON(raw []byte) error {
	type plain NativeCapitalCostState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeCapitalCostState(next)
	return nil
}
func validateNativeCapitalCost(state State, city City) error {
	if city.NativeEconomy == nil || city.NativeEconomy.Capital == nil {
		return nil
	}
	p := city.NativeEconomy.Capital
	if p.Version != NativeCapitalCostVersion || p.OwnerID != city.OwnerID || p.CityID != city.ID || p.RulesHash != state.Rules.ContentHash || p.Turn < city.NativeEconomy.CreatedTurn || p.Turn > state.Phase.Turn || p.Cost < 0 || p.Cost > math.MaxInt32 {
		return fmt.Errorf("invalid native capital cost")
	}
	return nil
}

type nativeCapitalNode struct{ index, cost int }
type nativeCapitalHeap []nativeCapitalNode

func (h nativeCapitalHeap) Len() int { return len(h) }
func (h nativeCapitalHeap) Less(i, j int) bool {
	if h[i].cost != h[j].cost {
		return h[i].cost < h[j].cost
	}
	return h[i].index < h[j].index
}
func (h nativeCapitalHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *nativeCapitalHeap) Push(v any)   { *h = append(*h, v.(nativeCapitalNode)) }
func (h *nativeCapitalHeap) Pop() any {
	old := *h
	n := len(old)
	v := old[n-1]
	*h = old[:n-1]
	return v
}

func (c *nativeAnnualContext) refreshCapitalCosts() error {
	i := c.inspector
	// Optional old city history remains unknown. Preflight before publishing
	// any path so a failed live build cannot dereference/backfill a nil cache.
	for _, city := range c.state.Cities {
		if c.actor != "" && city.OwnerID != c.actor {
			continue
		}
		if city.NativeEconomy == nil {
			return ErrNativeEconomyUnavailable
		}
	}
	for _, player := range c.state.Players {
		if c.actor != "" && player.ID != c.actor {
			continue
		}
		capital := -1
		capitalID := ""
		sourceIdentity := i.runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion
		if sourceIdentity {
			nation := nationForID(c.state, player.NationID)
			if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.CapitalIdentity == nil {
				return fmt.Errorf("source capital identity unavailable")
			}
			if err := validateNativePlayerCapital(*c.state, *nation, i.runtime); err != nil {
				return err
			}
			capitalID = nation.NativeEconomy.CapitalIdentity.CityID
		}
		targets := map[int]int{}
		for n, city := range c.state.Cities {
			if city.OwnerID != player.ID {
				continue
			}
			tile, known := c.tilesByID[city.TileID]
			if !known {
				return ErrNativeEconomyUnavailable
			}
			targets[tile] = n
			nation := nationForID(c.state, player.NationID)
			if nation == nil {
				return ErrNativeEconomyUnavailable
			}
			if sourceIdentity {
				if city.ID == capitalID {
					capital = tile
				}
			} else {
				effects, err := i.cityEffects(city, *nation)
				if err != nil {
					return err
				}
				if effects.capitol || hasEffect(city.Effects, EffectCapitol) {
					capital = tile
				}
			}
		}
		if capital < 0 || len(targets) == 0 {
			continue
		}
		start, err := c.capitalCellCost(capital)
		if err != nil {
			return err
		}
		dist := map[int]int{capital: start}
		queue := &nativeCapitalHeap{{capital, start}}
		heap.Init(queue)
		for queue.Len() > 0 && len(targets) > 0 {
			if err := c.ctx.Err(); err != nil {
				return err
			}
			node := heap.Pop(queue).(nativeCapitalNode)
			if dist[node.index] != node.cost {
				continue
			}
			if n, found := targets[node.index]; found {
				city := &c.state.Cities[n]
				city.NativeEconomy = cloneNativeCityEconomy(city.NativeEconomy)
				city.NativeEconomy.Capital = &NativeCapitalCostState{Version: NativeCapitalCostVersion, OwnerID: city.OwnerID, CityID: city.ID, RulesHash: c.state.Rules.ContentHash, Turn: c.state.Phase.Turn, Cost: node.cost}
				delete(targets, node.index)
			}
			tile := c.state.Tiles[node.index]
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if dx == 0 && dy == 0 {
						continue
					}
					point, valid := c.state.coordinate(tile.X+dx, tile.Y+dy)
					if !valid {
						continue
					}
					next, known := c.tileIndices[point]
					if !known {
						continue
					}
					cost, err := c.capitalCellCost(next)
					if err != nil {
						return err
					}
					sum := int64(node.cost) + int64(cost)
					if sum > math.MaxInt32 {
						return fmt.Errorf("native capital path overflow")
					}
					old, seen := dist[next]
					if !seen || int(sum) < old {
						dist[next] = int(sum)
						heap.Push(queue, nativeCapitalNode{next, int(sum)})
					}
				}
			}
		}
		if len(targets) > 0 {
			return fmt.Errorf("native capital path disconnected")
		}
	}
	return nil
}
func (c *nativeAnnualContext) capitalCellCost(index int) (int, error) {
	tile := c.state.Tiles[index]
	if c.inspector.runtime.NativeCellObjectsVersion == rules.NativeCellObjectsVersion {
		env, err := sourceCellEnvironmentPrepared(*c.state, tile, c.inspector.runtime)
		if err != nil {
			return 0, err
		}
		if tile.NativeCellObjects == nil || env.TerrainMoveCost == nil {
			return 0, ErrNativeEconomyUnavailable
		}
		return *env.TerrainMoveCost, nil
	}
	terrain, known := c.inspector.runtime.Movement.Terrain(tile.Terrain)
	if !known {
		return 0, ErrNativeEconomyUnavailable
	}
	cost := terrain.Cost
	if _, city := c.cityTiles[tile.ID]; city && terrain.CityCost > 0 {
		cost = min(cost, terrain.CityCost)
	}
	if tile.River && terrain.RiverCost > 0 {
		cost = min(cost, terrain.RiverCost)
	}
	for _, overlay := range c.inspector.overlays[tile.ID] {
		if nativeWorldEcologyEnabled(c.inspector.runtime) {
			effect, applicable, err := nativeCurrentOverlayEffect(c.inspector.runtime, overlay, tile.Terrain)
			if err != nil {
				return 0, err
			}
			if applicable && effect.MovementCost != nil {
				cost = min(cost, *effect.MovementCost)
			}
			continue
		}
		if overlay.MovementCostDelta != 0 {
			cost = min(cost, terrain.Cost+overlay.MovementCostDelta)
		}
	}
	if cost < 0 || cost == 0 && !nativeWorldEcologyEnabled(c.inspector.runtime) || cost > math.MaxInt32 {
		return 0, fmt.Errorf("invalid native capital cell cost")
	}
	return cost, nil
}

func (i *NativeEconomicInspector) nativeEmpireDistance(city City, nation Nation, g map[string]float64, e nativeEconomicEffects) (float64, error) {
	if e.capitol || hasEffect(city.Effects, EffectCapitol) {
		return 0, nil
	}
	hasCapital := false
	if i.runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		if nation.NativeEconomy == nil || nation.NativeEconomy.CapitalIdentity == nil {
			return 0, ErrNativeEconomyUnavailable
		}
		if err := validateNativePlayerCapital(i.state, nation, i.runtime); err != nil {
			return 0, err
		}
		capital := nation.NativeEconomy.CapitalIdentity
		// Happy::CalcDistanceFromCapitol267–307 also short-circuits first_city;
		// a missing building is NOT proof that the real Player pointer is null.
		if capital.FirstCity {
			return 0, nil
		}
		hasCapital = capital.CityID != ""
	} else {
		for _, other := range i.state.Cities {
			if other.OwnerID != city.OwnerID {
				continue
			}
			effects, err := i.cityEffects(other, nation)
			if err != nil {
				return 0, err
			}
			if effects.capitol || hasEffect(other.Effects, EffectCapitol) {
				hasCapital = true
				break
			}
		}
	}
	cost := g["MaxEmpireDistance"]
	if hasCapital {
		if city.NativeEconomy == nil || city.NativeEconomy.Capital == nil {
			return 0, ErrNativeEconomyUnavailable
		}
		if err := validateNativeCapitalCost(i.state, city); err != nil {
			return 0, err
		}
		difficulty := i.runtime.DifficultyEffects()
		if difficulty == nil {
			return 0, ErrNativeEconomyUnavailable
		}
		cost = float64(city.NativeEconomy.Capital.Cost)
		if i.runtime.NativeDifficultyPolicy == nil {
			cost += difficulty.DistanceFromCapitol
		}
		cost = math.Min(cost, g["MaxEmpireDistance"])
	}
	distance := math.Max(0, cost-g["MinEmpireDistance"])
	penalty := -g["EmpireDistanceScale"] * distance
	if e.decreaseEmpireSize > 0 {
		penalty -= penalty * e.decreaseEmpireSize * .01
	}
	return penalty, nil
}
