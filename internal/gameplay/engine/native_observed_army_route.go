package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Prepare a decision route from currently observed terrain and cities. The
// ordinary movement body still rechecks the unfiltered state under lock.
func prepareObservedArmyRoute(s State, order MovementOrder, r *rules.RuntimeRules) (*preparedMovementRoute, bool) {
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
