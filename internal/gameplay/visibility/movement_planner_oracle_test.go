package visibility

import (
	"errors"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// referenceMovement independently scans/sorts target-specific search, without
// the production index/heap or cost/preference helpers. AI ties stay compatible;
// human ties follow the selected policy: classic pins have no secondary tie,
// while retail uses corrected square-coordinate backtracking preferences.
// This is a server navigation oracle, NOT a full retail-AI reference harness.
func referenceMovement(projection Projection, unitID, targetTileID string, pretty bool) ([]string, error) {
	var mover UnitProjection
	foundMover := false
	occupied := make(map[string]bool)
	for _, unit := range projection.Units {
		if unit.ID == unitID {
			mover, foundMover = unit, true
		}
	}
	if !foundMover || mover.Domain == "" || mover.TileID == "" || mover.Movement < 0 || targetTileID == "" {
		return nil, errors.New("planner inputs are unavailable")
	}
	for _, unit := range projection.Units {
		if unit.OwnerID != mover.OwnerID && unit.ID != unitID {
			occupied[unit.TileID] = true
		}
	}
	tiles := make(map[string]TileProjection, len(projection.Tiles))
	for _, tile := range projection.Tiles {
		if tile.Stale || tile.Planning == nil || tile.Planning.Cost < 1 || !projectedDomainAllows(tile.Planning.Domains, mover.Domain) {
			continue
		}
		tiles[tile.ID] = tile
	}
	if _, ok := tiles[mover.TileID]; !ok {
		return nil, errors.New("planner origin is not currently visible")
	}
	if _, ok := tiles[targetTileID]; !ok {
		return nil, errors.New("planner target is not currently visible")
	}
	armyMax, allAir := int(^uint(0)>>1), true
	for _, member := range projectedMovers(projection, mover) {
		allowance := member.MaxMovement
		if allowance < 1 {
			allowance = max(1, member.Movement)
		}
		armyMax = min(armyMax, allowance)
		allAir = allAir && member.Domain == engine.DomainAir
	}
	corrected := projection.Rules != nil && projection.Rules.Movement != nil && projection.Rules.Movement.RetailMovementVersion == 1
	minimum := int(^uint(0) >> 1)
	ordered := make([]TileProjection, 0, len(tiles))
	for _, tile := range tiles {
		ordered = append(ordered, tile)
		entry := min(tile.Planning.Cost, armyMax)
		if allAir {
			entry = 100
		}
		minimum = min(minimum, max(1, entry)*100)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	positions := movementPositionIndex(ordered)
	if allAir {
		minimum = min(minimum, 9000)
	}
	if !corrected {
		minimum = 0
	}
	estimate := func(tile TileProjection) int {
		dx, dy := projection.tileDelta(tile, tiles[targetTileID])
		return max(abs(dx), abs(dy)) * minimum
	}
	type node struct {
		tileID                      string
		spent, estimate, preference int
		path                        []string
	}
	queue := []node{{tileID: mover.TileID, estimate: estimate(tiles[mover.TileID])}}
	best := map[string]int{mover.TileID: 0}
	bestPreference := map[string]int{mover.TileID: 0}
	for len(queue) > 0 {
		sort.Slice(queue, func(i, j int) bool {
			if queue[i].estimate != queue[j].estimate {
				return queue[i].estimate < queue[j].estimate
			}
			if queue[i].preference != queue[j].preference {
				return queue[i].preference < queue[j].preference
			}
			if queue[i].spent == queue[j].spent {
				return queue[i].tileID < queue[j].tileID
			}
			return queue[i].spent < queue[j].spent
		})
		current := queue[0]
		queue = queue[1:]
		if current.tileID == targetTileID {
			return current.path, nil
		}
		if best[current.tileID] != current.spent || bestPreference[current.tileID] != current.preference {
			continue
		}
		from := tiles[current.tileID]
		for _, neighbor := range movementNeighborIndices(from, positions, projection.World.Geometry()) {
			to := ordered[neighbor]
			if !to.Planning.Accessible || occupied[to.ID] || !projectedCanEnter(projection, mover, to) {
				continue
			}
			dx, dy := projection.tileDelta(from, to)
			entry := min(to.Planning.Cost, armyMax)
			if allAir {
				entry = 100
			}
			cost := max(1, entry) * 100
			preference := current.preference
			if pretty && corrected {
				preference += abs(dx) + abs(dy)
			}
			if !corrected {
				cost = to.Planning.Cost * 100
			}
			spent := current.spent + cost
			if !projectedStepAffordable(projection, mover, to.Planning.Cost, current.path) || (to.Planning.EnemyZOC && to.ID != targetTileID) {
				continue
			}
			if previous, seen := best[to.ID]; seen && (previous < spent || previous == spent && bestPreference[to.ID] <= preference) {
				continue
			}
			best[to.ID] = spent
			bestPreference[to.ID] = preference
			path := append(append([]string(nil), current.path...), to.ID)
			queue = append(queue, node{tileID: to.ID, spent: spent, preference: preference, estimate: spent + estimate(to), path: path})
		}
	}
	return nil, errors.New("no legal visible route")
}
