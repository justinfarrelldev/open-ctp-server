package ai

import (
	"cmp"
	"context"
	"math"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// SchedulerTransportCrossing retains one bounded intercontinental Settle task's
// exact resource tender. It supplements, never substitutes for, Match_Resources
// commitments. Board starts from an adjacent carrier. An inland objective
// retains a distinct reachable landing tile; disembark never claims arrival.
type SchedulerTransportCrossing struct {
	GoalID            string                    `json:"goal_id"`
	DestinationTileID string                    `json:"destination_tile_id"`
	OriginTileID      string                    `json:"origin_tile_id"`
	ApproachTileID    string                    `json:"approach_tile_id"`
	ShoreTileID       string                    `json:"shore_tile_id"`
	Reservation       OwnedTransportReservation `json:"reservation"`
	CarrierBid        retail.Utility            `json:"carrier_bid"`
}

type schedulerTransportPlanner struct {
	input     ControllerInput
	frame     ownedResourceFrame
	geography *StrategicGeography
	points    map[string][2]int
	tiles     map[[2]int]visibility.TileProjection
	agents    map[string]OwnedArmyAgent
	boards    map[string][]visibility.ActionProjection
	cityTiles map[string]bool
	route     *OwnedGoalMovementPlanner
}

func prepareSchedulerTransportPlanner(ctx context.Context, in ControllerInput, route *OwnedGoalMovementPlanner) (*schedulerTransportPlanner, error) {
	geography, err := ObserveStrategicGeography(ctx, in.Projection)
	if err != nil {
		return nil, err
	}
	frame, err := prepareOwnedResourceFrame(ctx, in.Projection)
	if err != nil {
		return nil, err
	}
	f := &schedulerTransportPlanner{input: in, frame: frame, geography: geography, points: make(map[string][2]int, len(in.Projection.Tiles)), tiles: make(map[[2]int]visibility.TileProjection, len(in.Projection.Tiles)), agents: make(map[string]OwnedArmyAgent), boards: make(map[string][]visibility.ActionProjection), cityTiles: make(map[string]bool), route: route}
	for _, tile := range in.Projection.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		point := [2]int{tile.X - in.Projection.World.MinX, tile.Y - in.Projection.World.MinY}
		f.points[tile.ID], f.tiles[point] = point, tile
	}
	for _, city := range in.Projection.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		f.cityTiles[city.TileID] = true
	}
	for _, agent := range frame.roster.Agents {
		f.agents[agent.Agent.ID] = agent
	}
	for _, ad := range in.Projection.LegalActions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if ad.Command == engine.CommandEmbark && frame.own[ad.EntityID].ID != "" && frame.own[ad.TargetID].ID != "" {
			f.boards[ad.EntityID] = append(f.boards[ad.EntityID], ad)
		}
	}
	return f, ctx.Err()
}

func (f *schedulerTransportPlanner) coast(id string, land bool) (retail.ObservedContinent, bool) {
	point, found := f.points[id]
	t := f.tiles[point]
	if !found || t.Stale || t.Observed != f.input.Projection.Turn || t.Planning == nil || !t.Planning.Accessible || t.Planning.EnemyZOC || f.cityTiles[id] {
		return retail.ObservedContinent{}, false
	}
	c, known := f.geography.Continent(point[0], point[1])
	return c, known && c.Land == land
}

func schedulerBoardManifest(ad visibility.ActionProjection) (engine.BoardingRequest, bool) {
	var req engine.BoardingRequest
	err := decodeStrictControllerJSON(ad.Payload, &req)
	return req, err == nil && req.Version == engine.ArmyBoardingVersion && len(req.PassengerIDs) == 1 && req.PassengerIDs[0] == ad.EntityID && len(req.TransportIDs) == 1 && req.TransportIDs[0] == ad.TargetID
}

func (f *schedulerTransportPlanner) choose(ctx context.Context, taskID, goalID, passengerAgent, destination string, eligible func(string) bool) (*SchedulerTransportCrossing, error) {
	passenger := f.agents[passengerAgent]
	if passenger.Kind != "unit" || len(passenger.UnitIDs) != 1 || len(passenger.CargoIDs) != 0 {
		return nil, nil
	}
	u := f.frame.own[passenger.UnitIDs[0]]
	origin, fromKnown := f.coast(u.TileID, true)
	shore, shoreKnown := f.coast(destination, true)
	// Disconnected observed fragments of the same unknown island are not proof.
	if !fromKnown || !shoreKnown || !origin.Complete || !shore.Complete || origin.ID == shore.ID || u.Domain != engine.DomainLand || u.InSpace || u.Fuel != nil {
		return nil, nil
	}
	land := f.tiles[f.points[destination]].Planning
	fresh := true
	if _, affordable := engine.MovementRemaining(u.MaxMovement, engine.UnitStepCost(1, u.Domain, land.Cost), &fresh); !affordable || !slices.Contains(land.Domains, engine.DomainLand) {
		return nil, nil
	}
	var best *SchedulerTransportCrossing
	for _, ad := range f.boards[u.ID] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		req, exact := schedulerBoardManifest(ad)
		if !exact || req.UnitID != u.ID || req.ArmyID != "" {
			continue
		}
		carrier := f.frame.own[ad.TargetID]
		carrierAgentID, _, _ := ownAgentKey(carrier)
		deck := f.agents[carrierAgentID]
		if deck.Agent.Class&retail.ClassTransport == 0 || len(deck.CargoIDs) != 0 || carrier.InSpace || !eligible(carrierAgentID) {
			continue
		}
		seaMembers := 0
		for _, id := range deck.UnitIDs {
			member := f.frame.own[id]
			mobility := f.frame.definitions[member.TypeID].Mobility
			if mobility == nil || member.Domain != engine.DomainSea || mobility.Movement&(rules.NativeMoveSea|rules.NativeMoveShallowWater) == 0 {
				seaMembers = 0
				break
			}
			if mobility.Movement&rules.NativeMoveSea != 0 {
				seaMembers++
			}
		}
		if seaMembers == 0 {
			continue
		}
		water, known := f.coast(carrier.TileID, false)
		if !known {
			continue
		}
		// CTPAgent::EstimateTransportUtility for a carrier already adjacent:
		// sea member bonus, then rounds and squared distance penalty.
		distance := schedulerSquared(f.geography.config, f.points[u.TileID], f.points[carrier.TileID])
		if distance <= 0 || distance > 2 || u.Movement <= 0 {
			continue
		}
		bid := retail.Utility(float64(seaMembers)*1000 - math.Ceil(100*math.Sqrt(float64(distance))/float64(u.Movement))*100 - float64(distance))
		if best != nil && bid <= best.CarrierBid {
			continue
		}
		reserved, err := reserveOwnedTransport(ctx, f.input, f.frame, taskID, passengerAgent, carrierAgentID)
		if err != nil {
			return nil, err
		}
		if reserved.Reservation == nil || reserved.Reservation.Assignments[0].TransportID != carrier.ID {
			continue
		}
		landing, approach, err := f.landing(ctx, deck.Agent.ID, destination, water.ID, u.MaxMovement)
		if err != nil {
			return nil, err
		}
		if approach != "" {
			best = &SchedulerTransportCrossing{GoalID: goalID, OriginTileID: u.TileID, ApproachTileID: approach, ShoreTileID: landing, DestinationTileID: destination, Reservation: *reserved.Reservation, CarrierBid: bid}
		}
	}
	return best, nil
}

// Walk outwards from the objective through currently traversable land. Ties
// favor shorter geometric displacement, then a stable tile identity.
func (f *schedulerTransportPlanner) landing(ctx context.Context, carrier, destination string, waterID, movement int) (string, string, error) {
	start := f.points[destination]
	seen := map[string]bool{destination: true}
	front := []string{destination}
	for len(front) != 0 {
		slices.SortFunc(front, func(a, b string) int {
			if order := cmp.Compare(schedulerSquared(f.geography.config, start, f.points[a]), schedulerSquared(f.geography.config, start, f.points[b])); order != 0 {
				return order
			}
			return cmp.Compare(a, b)
		})
		var next []string
		for _, tile := range front {
			if err := ctx.Err(); err != nil {
				return "", "", err
			}
			approach, err := f.approach(ctx, carrier, tile, waterID)
			if err != nil || approach != "" {
				return tile, approach, err
			}
			f.geography.neighbors(f.points[tile], func(point [2]int) {
				t := f.tiles[point]
				if seen[t.ID] {
					return
				}
				seen[t.ID] = true
				if _, ok := f.coast(t.ID, true); !ok || !slices.Contains(t.Planning.Domains, engine.DomainLand) {
					return
				}
				fresh := true
				if _, ok := engine.MovementRemaining(movement, engine.UnitStepCost(1, engine.DomainLand, t.Planning.Cost), &fresh); ok {
					next = append(next, t.ID)
				}
			})
		}
		front = next
	}
	return "", "", nil
}

// Prefer fewer confirmed water steps among the eight observed shore approaches.
// A route can use no unknown tiles or alternative inland city/canal shortcuts.
func (f *schedulerTransportPlanner) approach(ctx context.Context, carrier, shore string, waterID int) (string, error) {
	var endpoints []string
	f.geography.neighbors(f.points[shore], func(point [2]int) {
		id := f.tiles[point].ID
		if c, known := f.coast(id, false); known && c.ID == waterID && !slices.Contains(endpoints, id) {
			endpoints = append(endpoints, id)
		}
	})
	best, steps := "", 0
	for _, id := range endpoints {
		route, err := f.route.Plan(ctx, carrier, id, nil)
		if err != nil {
			return "", err
		}
		if !route.Known || route.Status == retail.TaskFailed || len(route.Path) == 0 && !route.Arrives {
			continue
		}
		valid := true
		for _, step := range route.Path {
			if c, known := f.coast(step, false); !known || c.ID != waterID {
				valid = false
				break
			}
		}
		if valid && (best == "" || len(route.Path) < steps) {
			best, steps = id, len(route.Path)
		}
	}
	return best, nil
}

func (f *settlementSchedulerBids) canBidForCoastalTransport(ctx context.Context, g OriginalGoalPolicy, passenger, shore string, move OwnedGoalMovementDecision) (bool, error) {
	if g.NoTransport || g.RallyFirst || len(move.Path) != 0 || f.input.Projection.Rules.NativeConnectivity == nil {
		return false, nil
	}
	if f.transport == nil {
		var err error
		f.transport, err = prepareSchedulerTransportPlanner(ctx, f.input, f.route)
		if err != nil {
			return false, err
		}
	}
	plan, err := f.transport.choose(ctx, "settlement-bid", "settlement-bid", passenger, shore, func(string) bool { return true })
	return plan != nil, err
}
