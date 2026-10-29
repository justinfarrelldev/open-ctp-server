package retail

import (
	"fmt"
	"math"
)

type DiplomaticHistoryFacts struct {
	WarActive, PeaceActive, CeasefireActive bool
	// Nil is unknown, -1 is a known source absent/ongoing sentinel. These are
	// own treaty/attack observations, not a query of another diplomat's history.
	WarStart, WarEnd                              *int64
	LastHotwarAttackRound, LastColdwarAttackRound *int64
}
type DiplomaticClocks struct {
	TurnsAtPeace, TurnsAtWar                  *int64
	LastHotwarAttackAge, LastColdwarAttackAge *int64
}

// ObserveDiplomaticClocks retains source durations/sentinels without AI-025
// signed16 timestamps/elapsed-age wrap. It derives owned values only; producing
// the complete actor-authorized durable event/history feed remains separate.
func ObserveDiplomaticClocks(round int64, history DiplomaticHistoryFacts) (DiplomaticClocks, error) {
	if round < 0 || round > math.MaxInt32 {
		return DiplomaticClocks{}, fmt.Errorf("invalid diplomatic clock round")
	}
	for _, stamp := range []*int64{history.WarStart, history.WarEnd, history.LastHotwarAttackRound, history.LastColdwarAttackRound} {
		if stamp != nil && (*stamp < -1 || *stamp > round) {
			return DiplomaticClocks{}, fmt.Errorf("invalid/future own diplomatic timestamp")
		}
	}
	if history.WarActive && (history.PeaceActive || history.CeasefireActive || history.WarStart != nil && *history.WarStart == -1 || history.WarEnd != nil && *history.WarEnd != -1) {
		return DiplomaticClocks{}, fmt.Errorf("contradictory active war history")
	}
	if history.WarStart != nil && history.WarEnd != nil {
		start, end := *history.WarStart, *history.WarEnd
		if start == -1 && end != -1 || start >= 0 && end >= 0 && end < start || !history.WarActive && start >= 0 && end == -1 {
			return DiplomaticClocks{}, fmt.Errorf("contradictory/inverted prior war history")
		}
	}
	result := DiplomaticClocks{}
	inactive := int64(-1)
	result.TurnsAtWar = &inactive
	if history.WarActive {
		peace := int64(0)
		result.TurnsAtPeace = &peace
		if history.WarStart == nil {
			result.TurnsAtWar = nil
		} else {
			age := round - *history.WarStart
			result.TurnsAtWar = &age
		}
	} else if history.WarStart != nil {
		if *history.WarStart == -1 {
			never := int64(-1)
			result.TurnsAtPeace = &never
		} else if history.WarEnd != nil {
			age := round - *history.WarEnd
			result.TurnsAtPeace = &age
		}
	}
	result.LastHotwarAttackAge = diplomaticAttackAge(round, history.LastHotwarAttackRound)
	result.LastColdwarAttackAge = diplomaticAttackAge(round, history.LastColdwarAttackRound)
	return result, nil
}
func diplomaticAttackAge(round int64, observedRound *int64) *int64 {
	if observedRound == nil {
		return nil
	}
	age := int64(9999)
	if *observedRound >= 0 {
		age = round - *observedRound
	}
	return &age
}
