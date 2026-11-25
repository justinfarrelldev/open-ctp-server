package engine

import (
	"context"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func (s *nativeSourceResolutionSession) makeRoomForGovernorProduction(ids []string) error {
	for _, id := range ids {
		c, ok := cityByID(*s.state, id)
		if !ok || c.OwnerID != s.actor {
			return ErrNativeSourceFrameUnavailable
		}
		if !nativeSourceUnitWaitsForStack(*s.state, *c, s.runtime) {
			continue
		}
		roster, err := SourceCellUnitRoster(*s.state, c.TileID)
		if err != nil {
			return err
		}
		if err := governorMoveCrowdedArmy(s.ctx, s.state, *c, roster, s.runtime); err != nil {
			return err
		}
	}
	return nil
}

// Prefer the smallest movable army, breaking ties by cell roster order. An
// exhausted small army does not pin a mobile larger army inside the city.
func governorMoveCrowdedArmy(ctx context.Context, s *State, c City, roster []string, r *rules.RuntimeRules) error {
	if len(roster) < maxArmySize {
		return nil
	}
	from, ok := tileByID(*s, c.TileID)
	if !ok {
		return ErrNativeSourceFrameUnavailable
	}
	skip := map[string]bool{}
	for _, o := range s.MovementOrders {
		if o.PlayerID == c.OwnerID {
			skip[o.ArmyID] = true
		}
	}
	var armies []*Army
	for _, id := range roster {
		u, ok := unitByID(*s, id)
		if !ok || u.OwnerID != c.OwnerID {
			return ErrNativeSourceFrameUnavailable
		}
		if skip[u.ArmyID] {
			continue
		}
		skip[u.ArmyID] = true
		a, ok := armyByID(s, u.ArmyID)
		if !ok || a.OwnerID != c.OwnerID || !nativeArmyOrdersKnownEmpty(*a) || a.NativeBegin == nil || a.NativeBegin.ExecutedThisTurn || a.NativeBegin.Pirating || a.NativeBegin.InSpace || len(a.UnitIDs) == 0 {
			continue
		}
		armies = append(armies, a)
	}
	sort.SliceStable(armies, func(i, j int) bool { return len(armies[i].UnitIDs) < len(armies[j].UnitIDs) })
	for _, a := range armies {
		p, ok := prepareGovernorRoomRoute(*s, MovementOrder{UnitID: a.UnitIDs[0], PlayerID: c.OwnerID, UnitIDs: a.UnitIDs}, r)
		if !ok {
			return ErrNativeSourceFrameUnavailable
		}
		idle := true
		for _, u := range p.group.movers {
			if u.OwnerID != c.OwnerID || u.ArmyID != a.ID || u.TileID != from.ID || !physicalOnMap(*u) || u.MaxFuel != 0 || u.CargoCapacity != 0 {
				idle = false
				break
			}
		}
		if !idle {
			continue
		}
		to, found, err := governorRoomDestination(ctx, p, from)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		// A concealed occupant vetoes the chosen step; do not search for a
		// different move using information unavailable to the player.
		if _, occupied := cityByTile(*s, to.ID); occupied {
			return nil
		}
		if !canEnterMovementTile(*s, r, c.OwnerID, p.group.movers, p.group.domains, to) {
			return nil
		}
		if err := moveUnitContext(ctx, s, c.OwnerID, moveUnitPayload{UnitID: a.UnitIDs[0], Path: []string{to.ID}}, r); err != nil {
			return err
		}
		a.NativeBegin.ExecutedThisTurn = true
		return nil
	}
	return nil
}

func prepareGovernorRoomRoute(s State, order MovementOrder, r *rules.RuntimeRules) (*preparedMovementRoute, bool) {
	visible := MovementSight(s, order.PlayerID, false)
	known := s
	known.Cities = nil
	for _, c := range s.Cities {
		if observedPhysicalCity(s, order.PlayerID, visible, c) {
			known.Cities = append(known.Cities, c)
		}
	}
	p, ok := prepareMovementRoute(known, order, r, nil)
	if ok {
		p.visible = visible
	}
	return p, ok
}

// Choose from the owner's visible, peaceful neighbors without consulting
// concealed occupants. The caller rechecks the chosen edge on the live map.
func governorRoomDestination(ctx context.Context, p *preparedMovementRoute, from Tile) (Tile, bool, error) {
	r := p.runtime
	for _, to := range p.state.Tiles {
		if err := ctx.Err(); err != nil {
			return Tile{}, false, err
		}
		if !p.state.adjacent(from, to) || !p.visible[to.ID] || to.Ruin != nil || to.OwnerID != "" && to.OwnerID != p.order.PlayerID {
			continue
		}
		// Never export crowding to another city.
		if _, city := p.spatial.cityOwners[to.ID]; city {
			continue
		}
		if p.spatial.occupants[to.ID]+len(p.group.movers) > maxArmySize || !p.spatial.canEnter(p.known, r, p.order.PlayerID, p.group.movers, p.group.domains, to) || p.spatial.inEnemyZOC(p.known, r, p.order.PlayerID, to, p.group.domains) {
			continue
		}
		cost, ok := terrainCostAtTile(p.state, r, to)
		if !ok {
			continue
		}
		affordable := true
		for _, u := range p.group.movers {
			first := u.FirstMove
			if r.Movement.RetailMovementVersion != 1 {
				first = nil
			}
			_, admitted, err := unitMovementRemaining(*u, UnitStepCost(r.Movement.RetailMovementVersion, u.Domain, cost), first)
			if err != nil {
				return Tile{}, false, err
			}
			if !admitted {
				affordable = false
				break
			}
		}
		if !affordable {
			continue
		}
		return to, true, nil
	}
	return Tile{}, false, nil
}
