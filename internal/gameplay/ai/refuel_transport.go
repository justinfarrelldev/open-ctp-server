package ai

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// carrierFits ports NumUnitsCanMoveIntoThisTransport's source-order FIRST FIT,
// not an optimal re-packing. Each member reserves one actual free slot once.
// Dynamic slices/checks replace the fixed k_MAX_ARMY_SIZE stack array; AI-002
// checks the actual requesting aircraft, not the candidate against itself.
func (p *ObservedRefuelPlanner) carrierFits(request, candidate refuelAgent, work *refuelWork) (bool, bool, error) {
	free := make([]int64, len(candidate.members))
	total := int64(0)
	for index, member := range candidate.members {
		if err := work.step(); err != nil {
			return false, false, err
		}
		if member.free < 0 || member.free > math.MaxInt32-total {
			return false, false, fmt.Errorf("invalid/overflowing owned carrier free slots")
		}
		free[index] = member.free
		total += member.free
	}
	if total < int64(len(request.members)) {
		return false, true, nil
	}
	for _, passenger := range request.members {
		placed := false
		for index, transport := range candidate.members {
			if err := work.step(); err != nil {
				return false, false, err
			}
			if free[index] <= 0 {
				continue
			}
			allowed, known, err := rules.OriginalUnitCanCarry(p.types[transport.typeID], p.types[passenger.typeID])
			if err != nil {
				return false, false, err
			}
			if !known {
				return false, false, nil
			}
			if allowed {
				free[index]--
				placed = true
				break
			}
		}
		if !placed {
			return false, true, nil
		}
	}
	return true, true, nil
}
