package engine

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const ArmyBoardingVersion = "ctp2-army-boarding-v1"
const sourceBoardingMoveCost = 100 // MoveFlags.h k_MOVE_ENTER_TRANSPORT_COST

// Army OR independent unit, exact passenger roster, and explicitly selected
// co-located carriers. The server allocates slots atomically; the client never
// splits an army or performs an otherwise illegal intermediate water move.
type BoardingRequest struct {
	Version      string   `json:"boarding_version"`
	ArmyID       string   `json:"army_id,omitempty"`
	UnitID       string   `json:"unit_id,omitempty"`
	PassengerIDs []string `json:"passenger_unit_ids"`
	TransportIDs []string `json:"transport_ids"`
}
type boardingAssignment struct {
	passenger, carrier string
	after              Unit
}
type boardingPlan struct{ assignments []boardingAssignment }

func hasExactBoardingFields(raw json.RawMessage) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return false
	}
	for key := range fields {
		switch strings.ToLower(key) {
		case "boarding_version", "army_id", "passenger_unit_ids", "transport_ids":
			return true
		}
	}
	return false
}

func decodeBoardingRequest(raw json.RawMessage) (BoardingRequest, error) {
	var p BoardingRequest
	if err := decodeNativeGenesisObject(raw, &p); err != nil || p.Version != ArmyBoardingVersion || (p.ArmyID == "") == (p.UnitID == "") || len(p.PassengerIDs) == 0 || len(p.PassengerIDs) > maxArmySize || len(p.TransportIDs) == 0 || len(p.TransportIDs) > maxArmySize {
		return p, ErrObstructed
	}
	return p, nil
}
func boardingMovementAllowed(unit Unit) bool {
	if unit.NativeMovement != nil {
		current, err := CurrentUnitMovement(unit)
		return err == nil && (current > 0 || current == 0 && unit.FirstMove != nil && *unit.FirstMove)
	}
	return HasMovementAllowance(unit.Movement, unit.FirstMove)
}

func prepareBoarding(ctx context.Context, state State, actor string, p BoardingRequest, runtime *rules.RuntimeRules) (*boardingPlan, error) {
	if ctx == nil {
		return nil, ErrObstructed
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	frame, err := prepareBoardingFrame(state, runtime)
	if err != nil {
		return nil, err
	}
	return frame.prepare(ctx, actor, p)
}

func (f *boardingFrame) prepare(ctx context.Context, actor string, p BoardingRequest) (*boardingPlan, error) {
	state, runtime := f.state, f.runtime
	if ctx == nil {
		return nil, ErrObstructed
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.Version != ArmyBoardingVersion || (p.ArmyID == "") == (p.UnitID == "") || len(p.PassengerIDs) == 0 || len(p.PassengerIDs) > maxArmySize || len(p.TransportIDs) == 0 || len(p.TransportIDs) > maxArmySize {
		return nil, ErrObstructed
	}
	if p.ArmyID != "" {
		army, known := f.army(p.ArmyID)
		if !known || army.OwnerID != actor || !slices.Equal(army.UnitIDs, p.PassengerIDs) {
			return nil, ErrObstructed
		}
	} else if p.PassengerIDs[0] != p.UnitID {
		return nil, ErrObstructed
	}
	passengers := make([]Unit, 0, len(p.PassengerIDs))
	carriers := make([]Unit, 0, len(p.TransportIDs))
	seen := map[string]bool{}
	origin := ""
	destination := ""
	for _, id := range p.PassengerIDs {
		u, known := f.unit(id)
		if !known || seen[id] || u.OwnerID != actor || u.TransportID != "" || u.InSpace || u.TileID == "" || (u.ArmyID != p.ArmyID && !(p.ArmyID == "" && nativeSingletonSource(&state, *u))) || f.cargo[id] != 0 || !boardingMovementAllowed(*u) {
			return nil, ErrObstructed
		}
		seen[id] = true
		if origin == "" {
			origin = u.TileID
		}
		if u.TileID != origin {
			return nil, ErrObstructed
		}
		passengers = append(passengers, *u)
	}
	capacities := make([]int, 0, len(p.TransportIDs))
	for _, id := range p.TransportIDs {
		u, known := f.unit(id)
		if !known || seen[id] || u.OwnerID != actor || u.TransportID != "" || u.InSpace || u.TileID == "" {
			return nil, ErrObstructed
		}
		seen[id] = true
		if destination == "" {
			destination = u.TileID
		}
		if u.TileID != destination {
			return nil, ErrObstructed
		}
		free := f.freeBerths(*u)
		if free <= 0 {
			return nil, ErrObstructed
		}
		capacities = append(capacities, min(free, len(passengers)))
		carriers = append(carriers, *u)
	}
	from, known := f.tile(origin)
	to, targetKnown := f.tile(destination)
	if !known || !targetKnown || origin != destination && !state.adjacent(from, to) {
		return nil, ErrObstructed
	}
	if origin != destination && f.cities[destination] {
		return nil, ErrObstructed
	} // released FinishMove5346 excludes city move-and-board
	compatible := make([][]bool, len(passengers))
	for i, u := range passengers {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if runtime != nil {
			if def, known := runtime.Unit(u.TypeID); known && def.Movement == 0 {
				return nil, ErrObstructed
			}
		}
		compatible[i] = make([]bool, len(carriers))
		for j, carrier := range carriers {
			allowed := transportCanCarryUnit(carrier, u)
			if runtime != nil {
				cd, ck := runtime.Unit(carrier.TypeID)
				ud, uk := runtime.Unit(u.TypeID)
				if ck && cd.Mobility != nil || uk && ud.Mobility != nil {
					var known bool
					var err error
					allowed, known, err = rules.OriginalUnitCanCarry(cd, ud)
					if err != nil || !known {
						return nil, ErrObstructed
					}
				}
			}
			compatible[i][j] = allowed
		}
	}
	allocation, ok := allocateBoardingSlots(compatible, capacities)
	if !ok {
		return nil, ErrObstructed
	}
	plan := &boardingPlan{assignments: make([]boardingAssignment, 0, len(passengers))}
	for i, u := range passengers {
		fuelCost := 0
		if hasEffect(u.Effects, EffectNoFuelThenCrash) {
			if runtime == nil {
				return nil, ErrNativeEconomyUnavailable
			}
			if runtime.Constants.NonSpaceFuelCost != nil {
				fuelCost = *runtime.Constants.NonSpaceFuelCost
			} else if runtime.NativeNuclearAttack != nil {
				fuelCost = int(runtime.NativeNuclearAttack.NonSpaceFuelCost)
			} else {
				return nil, ErrNativeEconomyUnavailable
			}
			if fuelCost < 0 || int64(fuelCost) > 1<<31-1 {
				return nil, ErrNativeEconomyUnavailable
			}
		}
		// SetIsInTransport precedes the debit: source CheckForRefuel observes cargo.
		after, crashed, err := nativeUnitMoveBudget(u, sourceBoardingMoveCost, fuelCost, true)
		if err != nil || crashed {
			return nil, ErrObstructed
		}
		plan.assignments = append(plan.assignments, boardingAssignment{passenger: u.ID, carrier: carriers[allocation[i]].ID, after: after})
	}
	return plan, nil
}

// Deterministic bounded bipartite matching: fixes the released forward-check /
// reverse-load mismatch and avoids false insufficiency from greedy allocation.
// At most12passengers×144slots; no factorial search or partial execution.
func allocateBoardingSlots(compatible [][]bool, capacities []int) ([]int, bool) {
	slots := []int{}
	for carrier, capacity := range capacities {
		for n := 0; n < min(capacity, len(compatible)); n++ {
			slots = append(slots, carrier)
		}
	}
	owners := make([]int, len(slots))
	for n := range owners {
		owners[n] = -1
	}
	var place func(int, []bool) bool
	place = func(passenger int, seen []bool) bool {
		for slot, carrier := range slots {
			if seen[slot] || !compatible[passenger][carrier] {
				continue
			}
			seen[slot] = true
			if owners[slot] < 0 || place(owners[slot], seen) {
				owners[slot] = passenger
				return true
			}
		}
		return false
	}
	for passenger := range compatible {
		if !place(passenger, make([]bool, len(slots))) {
			return nil, false
		}
	}
	result := make([]int, len(compatible))
	for slot, passenger := range owners {
		if passenger >= 0 {
			result[passenger] = slots[slot]
		}
	}
	return result, true
}

// BoardingRequests derives complete current owner-only manifests. A proposal is
// not authority: execution prepares again after all normal callback/admission
// boundaries. One canonical leader advertises each whole-army operation.
func (i *Inspector) BoardingRequests(actor, unitID string) []BoardingRequest {
	if i == nil {
		return nil
	}
	i.boardingOnce.Do(func() { i.boarding, i.boardingErr = prepareBoardingFrame(i.state, i.runtime) })
	if i.boardingErr != nil {
		return nil
	}
	frame := i.boarding
	unit, known := frame.unit(unitID)
	if !known || unit.OwnerID != actor || unit.TransportID != "" || !boardingMovementAllowed(*unit) || len(frame.carriers[actor]) == 0 {
		return nil
	}
	request := BoardingRequest{Version: ArmyBoardingVersion, UnitID: unit.ID, PassengerIDs: []string{unit.ID}}
	if unit.ArmyID != "" {
		army, known := frame.army(unit.ArmyID)
		if !known || len(army.UnitIDs) == 0 || army.UnitIDs[0] != unit.ID {
			return nil
		}
		request.UnitID = ""
		request.ArmyID = army.ID
		request.PassengerIDs = append([]string(nil), army.UnitIDs...)
	}
	groups := map[string][]string{}
	selected := map[string]bool{}
	for _, id := range request.PassengerIDs {
		selected[id] = true
	}
	origin, known := frame.tile(unit.TileID)
	if !known {
		return nil
	}
	visited := map[[2]int]bool{}
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			point, valid := i.state.coordinate(origin.X+dx, origin.Y+dy)
			if !valid || visited[point] {
				continue
			}
			visited[point] = true
			for _, id := range frame.carriers[actor][point] {
				carrier, _ := frame.unit(id)
				if !selected[id] {
					groups[carrier.TileID] = append(groups[carrier.TileID], id)
				}
			}
		}
	}
	tiles := make([]string, 0, len(groups))
	for tile := range groups {
		tiles = append(tiles, tile)
	}
	slices.Sort(tiles)
	out := []BoardingRequest{}
	for _, tile := range tiles {
		candidate := request
		candidate.TransportIDs = append([]string(nil), groups[tile]...)
		if _, err := frame.prepare(context.Background(), actor, candidate); err == nil {
			out = append(out, candidate)
		}
	}
	return out
}

func applyBoarding(ctx context.Context, state *State, actor string, p BoardingRequest, runtime *rules.RuntimeRules) error {
	plan, err := prepareBoarding(ctx, *state, actor, p, runtime)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// All capacity/compatibility/geometry/budgets precede any membership mutation.
	// The ordinary Apply trial is discarded on any callback/admission failure.
	for n := len(plan.assignments) - 1; n >= 0; n-- {
		if err := ctx.Err(); err != nil {
			return err
		}
		assignment := plan.assignments[n]
		unit, _ := unitByID(*state, assignment.passenger)
		if unit.ArmyID != "" {
			leaveUnitArmy(state, unit.ID)
			if state.NativePhysicalOrderError != nil {
				return state.NativePhysicalOrderError
			}
		}
		before := *unit
		unit.Movement, unit.NativeMovement, unit.FirstMove, unit.Fuel = assignment.after.Movement, assignment.after.NativeMovement, assignment.after.FirstMove, assignment.after.Fuel
		unit.TransportID, unit.TileID, unit.Fortified, unit.Asleep = assignment.carrier, "", false, false
		if err := nativePhysicalUnitMutated(ctx, state, before, nil, true); err != nil {
			return err
		}
		carrier, _ := unitByID(*state, assignment.carrier)
		// CtpAi_TransportLoaded clears the actual carrier army's old orders.
		// A retained MovementOrder includes every group member, not just its lead.
		cancelMovementForUnit(state, carrier.ID)
		carrier.Asleep = false
		if carrier.ArmyID != "" {
			for n := range state.Units {
				if state.Units[n].ArmyID == carrier.ArmyID {
					state.Units[n].Asleep = false
				}
			}
		}
	}
	return nil
}
