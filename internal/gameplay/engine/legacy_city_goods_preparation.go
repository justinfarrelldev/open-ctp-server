package engine

import (
	"math"
	"sort"
)

// One legacy annual city pass, AFTER terraform. Only tile identity/coordinates
// and public topology are immutable in that pass; GoodID is ALWAYS read from
// the current tile. Never retain across commands, callbacks or geometry edits.
// Native annual collection and one-off founding/ruin queries are unchanged.
type legacyCityGoods struct {
	state       State
	legacy      bool
	centers     map[string]int // FIRST referenced center ID, -1 means absent
	coordinates map[[2]int]int
}

func prepareLegacyCityGoods(s State) *legacyCityGoods {
	// Two small scalar loops beat a full index for a single/few city empire.
	if len(s.Cities) < 16 {
		return nil
	}
	p := &legacyCityGoods{state: s, centers: make(map[string]int, len(s.Cities))}
	if s.Topology != nil {
		owned := *s.Topology
		p.state.Topology = &owned
	}
	if s.Topology != nil && (s.Topology.Validate() != nil || s.Topology.Width > math.MaxInt/4 || s.Topology.Height > math.MaxInt/4) {
		p.legacy = true
		return p
	}
	for _, city := range s.Cities {
		p.centers[city.TileID] = -1
	}
	p.coordinates = make(map[[2]int]int, len(s.Tiles))
	for n, tile := range s.Tiles {
		// Preserve pathological legacy subtraction/abs overflow by falling back,
		// rather than "fixing" its predicate inside a performance-only change.
		if tile.X < math.MinInt/4 || tile.X > math.MaxInt/4 || tile.Y < math.MinInt/4 || tile.Y > math.MaxInt/4 {
			p.legacy = true
			return p
		}
		if s.Topology != nil && (tile.X < 0 || tile.Y < 0 || tile.X >= s.Topology.Width || tile.Y >= s.Topology.Height) {
			p.legacy = true
			return p
		}
		if previous, needed := p.centers[tile.ID]; needed {
			if previous != -1 {
				p.legacy = true
				return p
			}
			p.centers[tile.ID] = n
		}
		key := [2]int{tile.X, tile.Y}
		if _, duplicate := p.coordinates[key]; duplicate {
			p.legacy = true
			return p
		}
		p.coordinates[key] = n
	}
	return p
}

// At most nine actual coordinate handles, deduplicated before examining goods.
// The final old adjacency predicate remains authoritative, including tiny wraps.
func (p *legacyCityGoods) neighbors(center Tile) ([9]int, int) {
	var result [9]int
	count := 0
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			point, valid := p.state.coordinate(center.X+dx, center.Y+dy)
			if !valid {
				continue
			}
			n, known := p.coordinates[point]
			if !known {
				continue
			}
			duplicate := false
			for _, existing := range result[:count] {
				if existing == n {
					duplicate = true
					break
				}
			}
			if duplicate {
				continue
			}
			result[count] = n
			count++
		}
	}
	return result, count
}
func (p *legacyCityGoods) goods(current State, id string) []string {
	// Native birth/death operations can replace the entire canonical root even
	// during a legacy annual pass. Never read an earlier tile backing afterward.
	sameTiles := len(current.Tiles) == len(p.state.Tiles) && (len(current.Tiles) == 0 || &current.Tiles[0] == &p.state.Tiles[0])
	sameTopology := (current.Topology == nil) == (p.state.Topology == nil)
	if sameTopology && current.Topology != nil {
		sameTopology = *current.Topology == *p.state.Topology
	}
	if p.legacy || !sameTiles || !sameTopology {
		return cityGoodsInRadius(current, id)
	}
	n, referenced := p.centers[id]
	if !referenced {
		return cityGoodsInRadius(current, id)
	}
	if n < 0 {
		return nil
	}
	center := p.state.Tiles[n]
	goods := make([]string, 0)
	seen := make(map[string]bool)
	neighbors, count := p.neighbors(center)
	for _, n := range neighbors[:count] {
		tile := p.state.Tiles[n]
		if tile.GoodID == "" || tile.ID != center.ID && !p.state.adjacent(center, tile) || seen[tile.GoodID] {
			continue
		}
		goods = append(goods, tile.GoodID)
		seen[tile.GoodID] = true
	}
	sort.Strings(goods)
	return goods
}
