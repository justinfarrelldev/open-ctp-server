package engine

import (
	"errors"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Actual OWN MapAnalysis producer. Complete retained outgoing source lists may
// prove that this map pass adds no piracy loss; a current route census cannot
// replace missing endpoint history. Nonempty cohorts require currently visible
// endpoints and detected pirates.
func nativeSourceMapOwnPiracyLoss(state State, actor string, r *rules.RuntimeRules) (*int64, error) {
	cities, err := SourceActorCityRoster(state, actor)
	if err != nil {
		if errors.Is(err, ErrNativeEconomyUnavailable) {
			return nil, nil
		} // old missing city order stays UNKNOWN
		return nil, err
	}
	zero := int64(0)
	if len(cities) == 0 {
		return &zero, nil
	}
	if !nativeRouteLifecycleSelected(r) {
		return nil, nil
	}
	if err = nativeTradeHeader(state, r); err != nil {
		return nil, err
	}
	outgoing := map[string]string{}
	for _, id := range cities {
		at, known := nativeTradeCity(state.NativeTradeRoutes, id)
		if !known {
			return nil, ErrNativeEconomyUnavailable
		}
		row := state.NativeTradeRoutes.Cities[at]
		if row.SourceRouteIDs == nil {
			return nil, ErrNativeEconomyUnavailable
		}
		for _, route := range row.SourceRouteIDs {
			if _, duplicate := outgoing[route]; duplicate {
				return nil, ErrNativeEconomyUnavailable
			}
			outgoing[route] = id
		}
	}
	if len(outgoing) == 0 {
		return &zero, nil
	}
	return observedOutgoingPiracyLoss(state, actor, outgoing, MovementSight(state, actor, true))
}

// Only touch economic fields AFTER proving both endpoints are current and the
// route belongs to the owner's actual outgoing list. An unseen row or pirate
// prevents certifying even a zero total. No global foreign army census.
func observedOutgoingPiracyLoss(s State, actor string, outgoing map[string]string, visible map[string]bool) (*int64, error) {
	cityOwners := map[string]string{}
	for _, c := range s.Cities {
		if visible[c.TileID] {
			cityOwners[c.ID] = c.OwnerID
		}
	}
	pirates := map[string]bool{}
	seen := map[string]bool{}
	var observedGold []int
	for _, r := range s.TradeRoutes {
		sourceID, own := outgoing[r.ID]
		if !own {
			continue
		}
		sourceOwner, ok := cityOwners[sourceID]
		_, current := cityOwners[r.DestinationCityID]
		if !ok || !current {
			return nil, nil
		}
		if seen[r.ID] || sourceOwner != actor || sourceID != r.SourceCityID || r.Native == nil || r.Native.Version != rules.NativeTradeLifecycleVersion || r.Native.OwnerID != actor {
			return nil, ErrNativeEconomyUnavailable
		}
		seen[r.ID] = true
		if r.PiratingArmyID == "" {
			// No disclosed pirate is not proof of a pirate-free corridor.
			// Only an empty authenticated outgoing list proves zero this way.
			return nil, nil
		}
		observedGold = append(observedGold, r.Gold)
		pirates[r.PiratingArmyID] = true
	}
	if len(seen) != len(outgoing) {
		return nil, ErrNativeEconomyUnavailable
	}
	if len(pirates) > 0 {
		for _, u := range s.Units {
			if pirates[u.ArmyID] && u.TransportID == "" && visible[u.TileID] && MovementUnitVisible(s, actor, visible, u) {
				delete(pirates, u.ArmyID)
				if len(pirates) == 0 {
					break
				}
			}
		}
	}
	if len(pirates) > 0 {
		return nil, nil
	}
	var loss int64
	for _, gold := range observedGold {
		if gold < 0 || int64(gold) > math.MaxInt32-loss {
			return nil, ErrNativeEconomyUnavailable
		}
		loss += int64(gold)
	}
	return &loss, nil
}
