package ai

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type RefuelTargetKind string

const (
	RefuelCity     RefuelTargetKind = "city"
	RefuelCarrier  RefuelTargetKind = "carrier"
	RefuelAirfield RefuelTargetKind = "airfield"
)

type RefuelDestination struct {
	Kind            RefuelTargetKind
	ID, TileID      string
	X, Y            int
	SquaredDistance float64
	Distance        int64 // native truncated geometric tiles, NOT path/command cost
}
type RefuelSelection struct {
	Destination *RefuelDestination
	Known       bool
	Work        uint64
}

// BidDistance preserves the native bid input distinction: nil means missing
// intelligence, -1 known no facility (AI-034 rejects it), otherwise source
// truncated return distance. It is not a path cost or execution permission.
func (s RefuelSelection) BidDistance() *int64 {
	if !s.Known {
		return nil
	}
	distance := int64(-1)
	if s.Destination != nil {
		distance = s.Destination.Distance
	}
	return &distance
}

type refuelPoint struct {
	id, tile string
	x, y     int
	known    bool
}
type refuelAgent struct {
	id        string
	point     refuelPoint
	space     bool
	members   []ownedTransportMember
	remaining *int64
}

// ObservedRefuelPlanner owns one immutable viewer/revision's OWN objects and
// public type masks. Queries never inspect unknown terrain or foreign pools.
// Geometry is the existing pinned rectangular map, not a skew migration.
type ObservedRefuelPlanner struct {
	width, height                     int
	wrapX, wrapY                      bool
	types                             map[string]rules.RuntimeUnitDefinition
	agents                            []refuelAgent
	carrierIndices                    []int
	byID                              map[string]int
	cities, airfields                 []refuelPoint
	citiesComplete, airfieldsComplete bool
}

func NewObservedRefuelPlanner(ctx context.Context, projection visibility.Projection) (*ObservedRefuelPlanner, error) {
	frame, err := prepareOwnedResourceFrame(ctx, projection)
	if err != nil {
		return nil, err
	}
	return newObservedRefuelPlanner(ctx, projection, frame)
}
func newObservedRefuelPlanner(ctx context.Context, projection visibility.Projection, frame ownedResourceFrame) (*ObservedRefuelPlanner, error) {
	fuel, err := observeOwnedArmyFuel(ctx, frame)
	if err != nil {
		return nil, err
	}
	return newObservedRefuelPlannerWithFuel(ctx, projection, frame, fuel)
}

// The private variant reuses already produced SAME-frame fuel; validate the
// pairing so a later caller cannot attach another agent's range or panic on a
// truncated memoized slice. It does not admit independent fuel authority.
func newObservedRefuelPlannerWithFuel(ctx context.Context, projection visibility.Projection, frame ownedResourceFrame, fuel OwnedFuelObservation) (*ObservedRefuelPlanner, error) {
	if len(fuel.Armies) != len(frame.roster.Agents) {
		return nil, fmt.Errorf("prepared refuel fuel/agent roster mismatch")
	}
	for index, agent := range frame.roster.Agents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if fuel.Armies[index].AgentID != agent.Agent.ID {
			return nil, fmt.Errorf("prepared refuel fuel/agent identity mismatch")
		}
	}
	world := projection.World
	if world == nil || world.Width <= 0 || world.Height <= 0 || world.Width > retail.MaxAnalysisGridCells/world.Height || len(projection.Tiles) > retail.MaxAnalysisGridCells || len(projection.Cities) > retail.MaxAnalysisGridCells || len(projection.Installations) > retail.MaxAnalysisGridCells {
		return nil, fmt.Errorf("refuel planner requires bounded public geometry/objects")
	}
	p := &ObservedRefuelPlanner{width: world.Width, height: world.Height, wrapX: world.WrapX, wrapY: world.WrapY, types: make(map[string]rules.RuntimeUnitDefinition), byID: make(map[string]int), citiesComplete: true, airfieldsComplete: true}
	positions := make(map[string]refuelPoint)
	for _, agent := range frame.roster.Agents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		positions[agent.TileID] = refuelPoint{}
	}
	for _, city := range projection.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if city.OwnerID == projection.ViewerPlayerID {
			positions[city.TileID] = refuelPoint{}
		}
	}
	for _, tile := range projection.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if previous, wanted := positions[tile.ID]; wanted {
			x, okx := observerCoordinate(tile.X, world.MinX, world.Width)
			y, oky := observerCoordinate(tile.Y, world.MinY, world.Height)
			if !okx || !oky || previous.known {
				return nil, fmt.Errorf("duplicate/out-of-bounds owned refuel position")
			}
			positions[tile.ID] = refuelPoint{tile: tile.ID, x: x, y: y, known: true}
		}
	}
	loaded := make(map[string]int64)
	for _, unit := range frame.own {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if unit.TransportID != "" {
			loaded[unit.TransportID]++
		}
	}
	for index, agent := range frame.roster.Agents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		owned := refuelAgent{id: agent.Agent.ID, point: positions[agent.TileID], space: agent.InSpace}
		owned.point.tile = agent.TileID
		if fuel.Armies[index].Remaining != nil {
			value := *fuel.Armies[index].Remaining
			owned.remaining = &value
		}
		for _, id := range agent.UnitIDs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			unit := frame.own[id]
			definition := frame.definitions[unit.TypeID]
			if _, present := p.types[definition.ID]; !present {
				copied := rules.RuntimeUnitDefinition{ID: definition.ID, TransportCapacity: definition.TransportCapacity}
				if definition.Mobility != nil {
					profile := *definition.Mobility
					copied.Mobility = &profile
				}
				p.types[definition.ID] = copied
			}
			owned.members = append(owned.members, ownedTransportMember{id: id, typeID: definition.ID, free: int64(definition.TransportCapacity) - loaded[id]})
		}
		p.byID[owned.id] = len(p.agents)
		if agent.Agent.Strength.Transport > 0 && !agent.InSpace {
			p.carrierIndices = append(p.carrierIndices, len(p.agents))
		}
		p.agents = append(p.agents, owned)
	}
	seenCities := make(map[string]bool)
	for _, city := range projection.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if city.OwnerID != projection.ViewerPlayerID {
			continue
		}
		if !ownObservationID(city.ID) || seenCities[city.ID] {
			return nil, fmt.Errorf("invalid/duplicate owned refuel city")
		}
		seenCities[city.ID] = true
		point := positions[city.TileID]
		if city.Stale || !point.known {
			p.citiesComplete = false
			continue
		}
		point.id = city.ID
		p.cities = append(p.cities, point)
	}
	seenFields := make(map[string]bool)
	for _, field := range projection.Installations {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !ownObservationID(field.ID) || seenFields[field.ID] || field.Remaining < 0 || !field.PositionKnown && (field.X != 0 || field.Y != 0) {
			return nil, fmt.Errorf("invalid/duplicate own installation refuel facts")
		}
		seenFields[field.ID] = true
		if !field.Airport || field.Remaining > 0 {
			continue
		}
		if !field.PositionKnown {
			p.airfieldsComplete = false
			continue
		}
		x, okx := observerCoordinate(field.X, world.MinX, world.Width)
		y, oky := observerCoordinate(field.Y, world.MinY, world.Height)
		if !okx || !oky || !ownObservationID(field.TileID) {
			return nil, fmt.Errorf("invalid owned airfield position")
		}
		p.airfields = append(p.airfields, refuelPoint{id: field.ID, tile: field.TileID, x: x, y: y, known: true})
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return p, nil
}

type observerDecisionWork struct {
	ctx  context.Context
	used uint64
}

func (w *observerDecisionWork) step() error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	if w.used >= uint64(retail.MaxAnalysisGridWork) {
		return fmt.Errorf("observer decision exceeds bounded work")
	}
	w.used++
	return nil
}
func (p *ObservedRefuelPlanner) squared(x, y int, point refuelPoint) float64 {
	dx, dy := int64(x)-int64(point.x), int64(y)-int64(point.y)
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if p.wrapX {
		dx = min(dx, int64(p.width)-dx)
	}
	if p.wrapY {
		dy = min(dy, int64(p.height)-dy)
	}
	return float64(dx*dx + dy*dy)
}
func (p *ObservedRefuelPlanner) nearest(points []refuelPoint, x, y int, kind RefuelTargetKind, work *observerDecisionWork) (*RefuelDestination, error) {
	var result *RefuelDestination
	for _, point := range points {
		if err := work.step(); err != nil {
			return nil, err
		}
		distance := p.squared(x, y, point)
		if result == nil || distance < result.SquaredDistance {
			result = &RefuelDestination{Kind: kind, ID: point.id, TileID: point.tile, X: point.x, Y: point.y, SquaredDistance: distance, Distance: int64(math.Sqrt(distance))}
		}
	}
	return result, nil
}

// Find retains native city -> carrier -> airfield phases and strict source
// reachable-city/carrier short circuits. AI-002 initializes carrier distance,
// checks the actual requester and measures from this query origin. AI-034 no
// facility is an explicit known absence, never an asserted/discounted -1 path.
func (p *ObservedRefuelPlanner) Find(ctx context.Context, agentID string, x, y int) (RefuelSelection, error) {
	if ctx == nil {
		return RefuelSelection{}, fmt.Errorf("refuel query requires context")
	}
	if err := ctx.Err(); err != nil {
		return RefuelSelection{}, err
	}
	if p == nil || x < 0 || y < 0 || x >= p.width || y >= p.height {
		return RefuelSelection{}, fmt.Errorf("invalid refuel planner/query position")
	}
	index, known := p.byID[agentID]
	if !known {
		return RefuelSelection{}, fmt.Errorf("refuel requester is not an owned source agent")
	}
	request := p.agents[index]
	work := &observerDecisionWork{ctx: ctx}
	result := func(destination *RefuelDestination, known bool) (RefuelSelection, error) {
		if err := ctx.Err(); err != nil {
			return RefuelSelection{}, err
		}
		return RefuelSelection{Destination: destination, Known: known, Work: work.used}, nil
	}
	if request.remaining == nil || request.space || !p.citiesComplete {
		return result(nil, false)
	}
	fuelTiles := *request.remaining / 100
	selected, err := p.nearest(p.cities, x, y, RefuelCity, work)
	if err != nil {
		return RefuelSelection{}, err
	}
	if selected != nil && selected.Distance < fuelTiles {
		return result(selected, true)
	}
	var carrier *RefuelDestination
	carriersComplete := true
	for _, candidateIndex := range p.carrierIndices {
		candidate := p.agents[candidateIndex]
		if err := work.step(); err != nil {
			return RefuelSelection{}, err
		}
		if candidate.id == request.id || candidate.space {
			continue
		}
		fits, known, err := p.carrierFits(request, candidate, work)
		if err != nil {
			return RefuelSelection{}, err
		}
		if !known {
			carriersComplete = false
			continue
		}
		if !fits {
			continue
		}
		if !candidate.point.known {
			carriersComplete = false
			continue
		}
		distance := p.squared(x, y, candidate.point)
		if carrier == nil || distance < carrier.SquaredDistance {
			carrier = &RefuelDestination{Kind: RefuelCarrier, ID: candidate.id, TileID: candidate.point.tile, X: candidate.point.x, Y: candidate.point.y, SquaredDistance: distance, Distance: int64(math.Sqrt(distance))}
		}
	}
	if !carriersComplete {
		return result(nil, false)
	}
	if carrier != nil && (selected == nil || math.Sqrt(carrier.SquaredDistance) < float64(selected.Distance)) {
		selected = carrier
		if selected.Distance < fuelTiles {
			return result(selected, true)
		}
	}
	if !p.airfieldsComplete {
		return result(nil, false)
	}
	airfield, err := p.nearest(p.airfields, x, y, RefuelAirfield, work)
	if err != nil {
		return RefuelSelection{}, err
	}
	if airfield != nil && (selected == nil || math.Sqrt(airfield.SquaredDistance) < float64(selected.Distance)) {
		selected = airfield
	}
	return result(selected, true)
}
