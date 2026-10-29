package retail

import (
	"context"
	"fmt"
	"sort"
)

type AnalysisKnownCell struct {
	X, Y        int
	Land, Stale bool
	OwnerID     *string
}
type ObservedContinent struct {
	ID       int
	Land     bool
	Size     int64 // current-observation lower bound unless Complete
	Complete bool
}
type ObservedGeography struct {
	config         AnalysisGridConfig
	cells          map[[2]int]AnalysisKnownCell
	componentAt    map[[2]int]int
	components     []ObservedContinent
	territory      map[string]int64
	territoryKnown bool
}

// NewObservedGeography follows GrowLand/GrowWater's eight-neighbor connectivity
// over current known terrain only. It cannot consult hidden canonical continent
// IDs/sizes. Last-seen cells remain available to the surrounding viewer memory,
// but are not proof of a current bridge or enclosing coast here.
func NewObservedGeography(ctx context.Context, config AnalysisGridConfig, cells []AnalysisKnownCell) (*ObservedGeography, error) {
	if ctx == nil {
		return nil, fmt.Errorf("observed geography requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, _, err := analysisGridDimensions(config); err != nil {
		return nil, err
	}
	if len(cells) > MaxAnalysisGridCells {
		return nil, fmt.Errorf("observed geography exceeds cell bound")
	}
	geography := &ObservedGeography{config: config, cells: make(map[[2]int]AnalysisKnownCell, len(cells)), componentAt: make(map[[2]int]int, len(cells))}
	seen := make(map[[2]int]bool, len(cells))
	points := make([][2]int, 0, len(cells))
	for _, cell := range cells {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		point := [2]int{cell.X, cell.Y}
		if cell.X < 0 || cell.Y < 0 || cell.X >= config.Width || cell.Y >= config.Height || seen[point] {
			return nil, fmt.Errorf("invalid/duplicate known geography cell")
		}
		seen[point] = true
		if cell.Stale {
			continue
		}
		if cell.OwnerID != nil {
			owner := *cell.OwnerID
			cell.OwnerID = &owner
		}
		geography.cells[point] = cell
		points = append(points, point)
	}
	// Native continent numbering walks x then y. Use known points in that order,
	// not a hidden full-map scan or Go map iteration. IDs are observer-local and
	// disposable when new knowledge changes connectivity, never canonical IDs.
	sort.Slice(points, func(i, j int) bool {
		if points[i][0] != points[j][0] {
			return points[i][0] < points[j][0]
		}
		return points[i][1] < points[j][1]
	})
	queue := make([][2]int, 0, len(points))
	for _, start := range points {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, assigned := geography.componentAt[start]; assigned {
			continue
		}
		component := ObservedContinent{ID: len(geography.components), Land: geography.cells[start].Land, Complete: true}
		queue = queue[:0]
		queue = append(queue, start)
		geography.componentAt[start] = component.ID
		for cursor := 0; cursor < len(queue); cursor++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			point := queue[cursor]
			component.Size++
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if dx == 0 && dy == 0 {
						continue
					}
					x, xok := gridCoordinate(point[0]+dx, config.Width, config.WrapX)
					y, yok := gridCoordinate(point[1]+dy, config.Height, config.WrapY)
					if !xok || !yok {
						continue
					}
					neighbor := [2]int{x, y}
					cell, known := geography.cells[neighbor]
					if !known {
						component.Complete = false
						continue
					}
					if cell.Land != component.Land {
						continue
					}
					if _, assigned := geography.componentAt[neighbor]; assigned {
						continue
					}
					geography.componentAt[neighbor] = component.ID
					queue = append(queue, neighbor)
				}
			}
		}
		geography.components = append(geography.components, component)
	}
	geography.territory = make(map[string]int64)
	geography.territoryKnown = config.Width <= MaxAnalysisGridCells/config.Height && len(geography.cells) == config.Width*config.Height
	for _, cell := range geography.cells {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if cell.OwnerID == nil {
			geography.territoryKnown = false
			continue
		}
		if *cell.OwnerID != "" {
			geography.territory[*cell.OwnerID]++
		}
	}
	return geography, nil
}

// TerritoryArea retains source Cell::SetOwner semantics: water counts too.
// A non-complete result is only the observed current lower bound, never a global
// foreign census. Nil owner and an explicitly unowned empty ID are distinct.
func (g *ObservedGeography) TerritoryArea(playerID string) (int64, bool) {
	if g == nil || g.config.Width <= 0 || g.config.Height <= 0 || playerID == "" {
		return 0, false
	}
	return g.territory[playerID], g.territoryKnown
}
func (g *ObservedGeography) TerritoryPercent(playerID string) (float64, bool) {
	count, known := g.TerritoryArea(playerID)
	if g == nil || g.config.Width <= 0 || g.config.Height <= 0 {
		return 0, false
	}
	return float64(count) / (float64(g.config.Width) * float64(g.config.Height)), known
}
func (g *ObservedGeography) Config() AnalysisGridConfig {
	if g == nil {
		return AnalysisGridConfig{}
	}
	return g.config
}
func (g *ObservedGeography) Continent(x, y int) (ObservedContinent, bool) {
	if g == nil {
		return ObservedContinent{}, false
	}
	index, known := g.componentAt[[2]int{x, y}]
	if !known {
		return ObservedContinent{}, false
	}
	return g.components[index], true
}
func (g *ObservedGeography) landSet(points [][2]int) (map[int]bool, bool, bool) {
	result := make(map[int]bool)
	unknown, incomplete := false, false
	for _, point := range points {
		component, known := g.Continent(point[0], point[1])
		if !known {
			unknown = true
			continue
		}
		if !component.Land {
			continue
		}
		result[component.ID] = true
		incomplete = incomplete || !component.Complete
	}
	return result, unknown, incomplete
}

// ShareLand accepts own city positions and the other actor's observed city or
// military-force positions, matching source ShareContinent's asymmetric roles.
// A known connecting path proves true even on an incompletely explored landmass;
// different partial components do not prove false (an unseen bridge may exist).
// Known qualifies these supplied position sets, NOT completeness of an actor's
// roster. A player-summary producer must separately retain roster uncertainty.
func (g *ObservedGeography) ShareLand(ownCities, otherCitiesOrMilitary [][2]int) (bool, bool) {
	if g == nil || g.config.Width <= 0 || g.config.Height <= 0 || len(ownCities) > MaxAnalysisGridCells || len(otherCitiesOrMilitary) > MaxAnalysisGridCells {
		return false, false
	}
	if len(ownCities) == 0 || len(otherCitiesOrMilitary) == 0 {
		return false, true
	}
	own, ownUnknown, ownIncomplete := g.landSet(ownCities)
	other, otherUnknown, otherIncomplete := g.landSet(otherCitiesOrMilitary)
	for id := range own {
		if other[id] {
			return true, true
		}
	}
	if len(own) == 0 && !ownUnknown || len(other) == 0 && !otherUnknown {
		return false, true
	}
	if ownUnknown || otherUnknown || ownIncomplete || otherIncomplete {
		return false, false
	}
	return false, true
}

// AverageSettledContinentSize preserves size/numCities truncation BEFORE each
// addition and includes water cities in the denominator. A partial result is a
// lower bound qualified by known=false, not a hidden exact continent size.
func (g *ObservedGeography) AverageSettledContinentSize(cities [][2]int) (int64, bool) {
	if g == nil || g.config.Width <= 0 || g.config.Height <= 0 || len(cities) > MaxAnalysisGridCells {
		return 0, false
	}
	if len(cities) == 0 {
		return 0, true
	}
	sum := int64(0)
	known := true
	for _, city := range cities {
		component, exists := g.Continent(city[0], city[1])
		if !exists {
			known = false
			continue
		}
		if component.Land {
			sum += component.Size / int64(len(cities))
			known = known && component.Complete
		}
	}
	return sum, known
}
