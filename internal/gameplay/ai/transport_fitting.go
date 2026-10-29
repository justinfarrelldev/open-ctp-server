package ai

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type ownedTransportMember struct {
	id, typeID string
	free       int64
}

// reserveNativeCargo is the ONE forward first-fit policy shared by source
// refuel qualification and ordinary transport execution. AI-038 carries these
// explicit identities into loading instead of reversing/re-packing later.
func reserveNativeCargo(passengers, carriers []ownedTransportMember, types map[string]rules.RuntimeUnitDefinition, step func() error) ([]OwnedTransportAssignment, bool, error) {
	if len(passengers) == 0 {
		return nil, false, fmt.Errorf("empty passenger resource")
	}
	free := make([]int64, len(carriers))
	total := int64(0)
	for index, member := range carriers {
		if err := step(); err != nil {
			return nil, false, err
		}
		if member.free < 0 || member.free > math.MaxInt32-total {
			return nil, false, fmt.Errorf("invalid/overflowing owned carrier free slots")
		}
		free[index] = member.free
		total += member.free
	}
	if total < int64(len(passengers)) {
		return nil, true, nil
	}
	assignments := make([]OwnedTransportAssignment, 0, len(passengers))
	for _, passenger := range passengers {
		placed := false
		for index, carrier := range carriers {
			if err := step(); err != nil {
				return nil, false, err
			}
			if free[index] <= 0 {
				continue
			}
			allowed, known, err := rules.OriginalUnitCanCarry(types[carrier.typeID], types[passenger.typeID])
			if err != nil {
				return nil, false, err
			}
			if !known {
				return nil, false, nil
			}
			if allowed {
				free[index]--
				assignments = append(assignments, OwnedTransportAssignment{UnitID: passenger.id, TransportID: carrier.id})
				placed = true
				break
			}
		}
		if !placed {
			return nil, true, nil
		}
	}
	return assignments, true, nil
}
func (p *ObservedRefuelPlanner) carrierFits(request, candidate refuelAgent, work *observerDecisionWork) (bool, bool, error) {
	assignments, known, err := reserveNativeCargo(request.members, candidate.members, p.types, work.step)
	return known && len(assignments) == len(request.members), known, err
}
