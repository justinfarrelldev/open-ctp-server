package engine

import (
	"bytes"
	"context"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A supplemental tender is made only after ordinary land matching exhausted
// its plan list. The original, independently selected passenger and recruited
// carrier remain named in the pending checkpoint even after Board retires the
// passenger army. A new turn cannot substitute another ship or passenger.
type NativeSourceCoastalMission struct {
	Callback    NativeSourceCallbackReference `json:"callback"`
	Checkpoint  []byte                        `json:"checkpoint"`
	Digest      string                        `json:"digest"`
	Passenger   string                        `json:"passenger"`
	Ship        string                        `json:"ship"`
	Destination string                        `json:"destination"`
}

func cloneNativeSourceCoastalMission(m *NativeSourceCoastalMission) *NativeSourceCoastalMission {
	if m == nil {
		return nil
	}
	c := *m
	c.Checkpoint = slices.Clone(m.Checkpoint)
	return &c
}

func nativeSourceCoastalTender(ctx context.Context, id retail.ScheduleIdentity, input retail.AllocationInput, goal, passenger, ship string) (*retail.Schedule, error) {
	s, e := retail.NewSchedule(ctx, id, input)
	if e != nil {
		return nil, e
	}
	s, t, e := s.Next(ctx)
	if e != nil || !nativeSourceTaskCanAct(t) || t.GoalID != goal || !slices.Equal(t.AgentIDs, []string{passenger}) {
		return nil, e
	}
	needed := t.Needed
	needed.Transport = 1
	s, e = s.Resolve(ctx, retail.ExecutionOutcome{TaskID: t.ID, Status: retail.TaskNeedsTransport, Needed: &needed, TransportBids: []retail.AllocationBid{{GoalID: goal, AgentID: ship, Value: 1}}})
	if e != nil {
		return nil, e
	}
	s, t, e = s.Next(ctx)
	if e != nil || !nativeSourceTaskCanAct(t) || t.GoalID != goal || t.SquadID != ship || !slices.Equal(t.AgentIDs, []string{passenger, ship}) {
		return nil, e
	}
	return s, nil
}

// Check only owned physical identities and the original goal. Temporary loss
// of sight can defer routing but does not by itself destroy a reservation.
func coastalAssignmentLive(s State, actor string, m NativeSourceCoastalMission, goals []NativeSourceGoal, goalID, carrierArmy string) bool {
	passenger, up := unitByID(s, m.Passenger)
	ship, vp := unitByID(s, m.Ship)
	dest, dp := tileByID(s, m.Destination)
	return up && vp && dp && passenger.OwnerID == actor && ship.OwnerID == actor && passenger.TransportID == ship.ID && ship.ArmyID == carrierArmy && slices.ContainsFunc(goals, func(g NativeSourceGoal) bool {
		return g.TypeID == "GOAL_SETTLE_LAND" && nativeSourceGoalAllocationID(g) == goalID && g.X == dest.X && g.Y == dest.Y
	})
}

func nativeSourceCoastalOffer(ctx context.Context, s State, actor string, w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference, r *rules.RuntimeRules) (*NativeSourceMatchingTask, *NativeSourceCoastalMission, error) {
	cycles, e := nativeSourceMatchingCycles(r)
	if e != nil {
		return nil, nil, e
	}
	if ref.MatchCycle != cycles-1 || w == nil || w.CommittedAgents != 0 || len(w.Matches) != 0 || (w.Matching != nil && (!w.Matching.NoMatch || w.Matching.Callback != ref)) {
		return nil, nil, nil
	}
	player, ok := playerByIDValue(s, actor)
	if !ok || player.Controller != ControllerAI || player.NativeIndex == nil {
		return nil, nil, nil
	}
	goals := s.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Goals
	makeTask := func(t *retail.ExecutionTask, o NativeStrategicOpportunity) *NativeSourceMatchingTask {
		return &NativeSourceMatchingTask{TaskID: t.ID, GoalID: t.GoalID, GoalTypeID: "GOAL_SETTLE_LAND", OrderID: "ORDER_SETTLE", UnitID: o.UnitID, SupportAction: &o}
	}
	if m := w.Coastal; m != nil {
		prior, err := replayNativeSourceCoastalTender(ctx, m, nativeSourceMatchingIdentity(s, actor, m.Callback))
		if err != nil {
			return nil, nil, err
		}
		t := prior.Checkpoint().Pending
		if !coastalAssignmentLive(s, actor, *m, goals, t.GoalID, t.AgentIDs[1]) {
			return nil, nil, nil
		}
		passenger, _ := unitByID(s, m.Passenger)
		ship, _ := unitByID(s, m.Ship)
		dest, _ := tileByID(s, m.Destination)
		o, err := nativeSourceCoastalLeg(ctx, s, *ship, *passenger, dest, r)
		if err != nil || o == nil {
			return nil, nil, err
		}
		return makeTask(t, *o), m, nil
	}
	if w.Matching == nil || len(w.Squads) < 2 {
		return nil, nil, nil
	}
	schedule, err := nativeSourceMatchingSchedule(ctx, s, actor, w.Matching, r)
	if err != nil {
		return nil, nil, err
	}
	cp := schedule.Checkpoint()
	program, err := r.NativeController.Program()
	if err != nil {
		return nil, nil, err
	}
	goalPolicy, known := program.Record("Goal", "GOAL_SETTLE_LAND")
	if !known || goalPolicy.Record.FirstValue("Execute") != "ORDER_SETTLE" || goalPolicy.Record.HasFlag("NoTransport") {
		return nil, nil, nil
	}
	visible := MovementSight(s, actor, false)
	for _, gid := range cp.Allocation.PrunedGoalIDs {
		for _, g := range goals {
			if g.TypeID != "GOAL_SETTLE_LAND" || nativeSourceGoalAllocationID(g) != gid {
				continue
			}
			dest, ok := nativeSourceSettlementPosition(s, g)
			if !ok || !visible[dest.ID] || dest.OwnerID != "" || !nativeObservedFoundingSite(s, visible, actor, dest) {
				continue
			}
			for _, ps := range w.Squads {
				pa, ok := armyByID(&s, ps.ID)
				if !ok || len(pa.UnitIDs) != 1 || !nativeArmyOrdersKnownEmpty(*pa) {
					continue
				}
				p, ok := unitByID(s, pa.UnitIDs[0])
				if !ok || p.OwnerID != actor || p.Domain != DomainLand || !foundingUnitEligiblePrepared(&s, *p, r, pa) {
					continue
				}
				d, ok := r.Unit(p.TypeID)
				if !ok || !nativeSourceSettlementCapability(d.NativeSettlement, retail.GoalTargetSettleLand) {
					continue
				}
				from, ok := tileByID(s, p.TileID)
				if !ok || from.ID == dest.ID {
					continue
				}
				for _, cs := range w.Squads {
					if len(cs.Agents) != 1 || cs.Agents[0].Class&retail.ClassTransport == 0 || !cs.Agents[0].Executable {
						continue
					}
					ca, ok := armyByID(&s, cs.ID)
					if !ok || len(ca.UnitIDs) != 1 || !nativeArmyOrdersKnownEmpty(*ca) {
						continue
					}
					ship, ok := unitByID(s, ca.UnitIDs[0])
					if !ok || ship.Domain != DomainSea || ship.OwnerID != actor || ship.CargoCapacity < 1 || slices.ContainsFunc(s.Units, func(u Unit) bool { return u.OwnerID == actor && u.TransportID == ship.ID }) {
						continue
					}
					water, ok := tileByID(s, ship.TileID)
					if !ok || !s.adjacent(from, water) {
						continue
					}
					req := BoardingRequest{Version: ArmyBoardingVersion, UnitID: p.ID, PassengerIDs: []string{p.ID}, TransportIDs: []string{ship.ID}}
					if _, err := prepareBoarding(ctx, s, actor, req, r); err != nil {
						if ctx.Err() != nil {
							return nil, nil, ctx.Err()
						}
						continue
					}
					leg, err := nativeSourceCoastalLeg(ctx, s, *ship, *p, dest, r)
					if err != nil {
						return nil, nil, err
					}
					if leg == nil {
						continue
					}
					input := cp.Input
					input.Previous = nil
					input.Initial = nil

					strength, err := nativeSourceArmyRawStrength(ctx, s, actor, ps.ID, r)
					if err != nil {
						return nil, nil, err
					}
					strength.Agents = 1
					input.FreshStrengths = []retail.AllocationStrength{{AgentID: ps.ID, Strength: strength}, {AgentID: cs.ID, Strength: retail.Strength{Agents: 1, Transport: int64(ship.CargoCapacity)}}}
					input.Bids = []retail.AllocationBid{{GoalID: gid, AgentID: ps.ID, Value: 1}}
					tender, err := nativeSourceCoastalTender(ctx, cp.Identity, input, gid, ps.ID, cs.ID)
					if err != nil {
						return nil, nil, err
					}
					if tender == nil {
						continue
					}
					raw, digest, err := retail.EncodeSchedule(tender)
					if err != nil {
						return nil, nil, err
					}
					m := &NativeSourceCoastalMission{Callback: ref, Checkpoint: raw, Digest: digest, Passenger: p.ID, Ship: ship.ID, Destination: dest.ID}
					return makeTask(tender.Checkpoint().Pending, NativeStrategicOpportunity{CommandEmbark, p.ID, ship.ID, ship.TileID}), m, nil
				}
			}
		}
	}
	return nil, nil, nil
}

// Use currently visible shore and sea cells only. The chosen water approach
// must have a complete route and an affordable first step. Never disembark by
// moving a passenger onto water or count arrival as founding a city.
func nativeSourceCoastalLeg(ctx context.Context, s State, ship, p Unit, dest Tile, r *rules.RuntimeRules) (*NativeStrategicOpportunity, error) {
	visible := MovementSight(s, ship.OwnerID, false)
	water, ok := tileByID(s, ship.TileID)
	if !ok || !visible[dest.ID] || !visible[water.ID] || dest.OwnerID != "" || !nativeObservedFoundingSite(s, visible, p.OwnerID, dest) {
		return nil, nil
	}
	known := s
	known.Cities = nil
	for _, c := range s.Cities {
		if observedPhysicalCity(s, ship.OwnerID, visible, c) {
			known.Cities = append(known.Cities, c)
		}
	}
	known.Units = nil
	for _, u := range s.Units {
		if u.OwnerID == ship.OwnerID || visible[u.TileID] && MovementUnitVisible(s, ship.OwnerID, visible, u) {
			known.Units = append(known.Units, u)
		}
	}
	if !canEnterMovementTile(known, r, p.OwnerID, []*Unit{&p}, []string{DomainLand}, dest) {
		return nil, nil
	}
	// Walk outward from the inland objective through observed, enterable land.
	// At each distance prefer a shorter sea route, then stable tile identity.
	army, ok := armyByID(&s, ship.ArmyID)
	if !ok || !nativeSingletonMember(ship, army) || !nativeArmyOrdersKnownEmpty(*army) {
		return nil, nil
	}
	order := MovementOrder{PlayerID: ship.OwnerID, UnitID: ship.ID, ArmyID: army.ID, UnitIDs: []string{ship.ID}, TileID: water.ID}
	route, ok := prepareMovementRoute(known, order, r, nil)
	if !ok {
		return nil, nil
	}
	route.visible = visible
	route.avoidForeignTerritory = true
	coords := map[[2]int]Tile{}
	for _, t := range s.Tiles {
		if visible[t.ID] {
			coords[[2]int{t.X, t.Y}] = t
		}
	}
	seen := map[string]bool{dest.ID: true}
	evaluated := map[string]bool{}
	front := []Tile{dest}
	for len(front) > 0 {
		var next []Tile
		var best *NativeStrategicOpportunity
		bestLen := 0
		for _, land := range front {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if s.adjacent(water, land) {
				return &NativeStrategicOpportunity{CommandDisembark, p.ID, ship.ID, land.ID}, nil
			}
			for dx := -1; dx <= 1; dx++ {
				for dy := -1; dy <= 1; dy++ {
					point, ok := s.coordinate(land.X+dx, land.Y+dy)
					to := coords[point]
					if !ok || to.ID == "" || to.OwnerID != "" && to.OwnerID != ship.OwnerID {
						continue
					}
					if _, city := cityByTile(known, to.ID); city {
						continue
					}
					if canEnterMovementTile(known, r, p.OwnerID, []*Unit{&p}, []string{DomainLand}, to) {
						if !seen[to.ID] {
							cost, ok := terrainCostAtTile(known, r, to)
							first := true
							_, afford := MovementRemaining(p.MaxMovement, UnitStepCost(r.Movement.RetailMovementVersion, p.Domain, cost), &first)
							if ok && afford {
								next = append(next, to)
							}
							seen[to.ID] = true
						}
						continue
					}
					if evaluated[to.ID] {
						continue
					}
					evaluated[to.ID] = true
					route.order.TargetX, route.order.TargetY = to.X, to.Y
					step, ready := route.search()
					if !ready || len(route.path) == 0 || route.path[len(route.path)-1] != to.ID || slices.ContainsFunc(route.path, func(id string) bool { return !visible[id] }) {
						continue
					}
					allowed, err := nativeExploreStepAllowed(s, r, ship, step)
					if err != nil {
						return nil, err
					}
					if allowed && (best == nil || len(route.path) < bestLen || len(route.path) == bestLen && step.ID < best.TileID) {
						best = &NativeStrategicOpportunity{CommandMoveUnit, ship.ID, p.ID, step.ID}
						bestLen = len(route.path)
					}
				}
			}
		}
		if best != nil {
			return best, nil
		}
		front = next
	}
	return nil, nil
}

func nativeSourceSupportProposalMatches(a *NativeParticipantProgressAdmission, t *NativeSourceMatchingTask, ref NativeSourceCallbackReference) bool {
	return a != nil && a.disposition == NativeParticipantPolicyProposeBody && a.proposal != nil && t != nil && t.SupportAction != nil && a.proposal.ID == NativeSourceMatchingCommandID(t.TaskID, ref) && a.proposal.Type == t.SupportAction.Kind && bytes.Equal(a.proposal.Payload, t.SupportAction.Payload())
}

// Recreate the two actual Next calls and the intervening NeedsTransport
// Resolve. A serialized pending task or a self-consistent digest alone is
// not a reservation.
func replayNativeSourceCoastalTender(ctx context.Context, m *NativeSourceCoastalMission, id retail.ScheduleIdentity) (*retail.Schedule, error) {
	if !physicalBodyToken(m.Passenger) || !physicalBodyToken(m.Ship) || m.Passenger == m.Ship || !physicalBodyToken(m.Destination) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	prior, err := retail.DecodeSchedule(ctx, m.Checkpoint, m.Digest, id)
	if err != nil {
		return nil, err
	}
	cp := prior.Checkpoint()
	t := cp.Pending
	if t == nil || len(t.AgentIDs) != 2 || !nativeSourceScheduleGoal(cp, t.GoalID, "GOAL_SETTLE_LAND") || t.Needed.Transport != 1 {
		return nil, ErrNativeSourceFrameUnavailable
	}
	input := cp.Input
	input.Bids = nil
	for _, bid := range cp.Input.Bids {
		if bid.GoalID == t.GoalID && bid.AgentID == t.AgentIDs[0] {
			input.Bids = []retail.AllocationBid{bid}
			break
		}
	}
	for i := range input.Goals {
		if input.Goals[i].ID == t.GoalID {
			input.Goals[i].Needed.Transport = 0
		}
	}
	verified, err := nativeSourceCoastalTender(ctx, id, input, t.GoalID, t.AgentIDs[0], t.AgentIDs[1])
	if err != nil {
		return nil, err
	}
	if verified == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	_, digest, err := retail.EncodeSchedule(verified)
	if err != nil {
		return nil, err
	}
	if digest != m.Digest {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return verified, nil
}

func validateNativeSourceCoastalMission(s State, actor string, w *NativeSourceSchedulerWork, r *rules.RuntimeRules) error {
	m := w.Coastal
	if m == nil {
		return nil
	}
	if !strategicCargoFrame(m.Callback) {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeSourceMatchingReference(s, actor, &NativeSourceMatchingPass{Callback: m.Callback}, r); err != nil {
		return err
	}
	verified, err := replayNativeSourceCoastalTender(context.Background(), m, nativeSourceMatchingIdentity(s, actor, m.Callback))
	if err != nil {
		return err
	}
	t := verified.Checkpoint().Pending
	for _, death := range w.AgentDeaths {
		if death.Callback == m.Callback && death.ArmyID == t.AgentIDs[0] && death.UnitID == m.Passenger {
			return nil
		}
	}
	return ErrNativeSourceFrameUnavailable
}
