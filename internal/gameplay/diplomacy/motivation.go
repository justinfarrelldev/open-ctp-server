package diplomacy

import (
	"context"
	"fmt"
	"math"
	"sort"
)

type DiplomaticMotivationKind string

const (
	MotivationFearCityDefense    DiplomaticMotivationKind = "fear-city-defense"
	MotivationDesireGold         DiplomaticMotivationKind = "desire-gold"
	MotivationDesireMakeFriend   DiplomaticMotivationKind = "desire-make-friend"
	MotivationFearPiracy         DiplomaticMotivationKind = "fear-piracy"
	MotivationDesireEnlistFriend DiplomaticMotivationKind = "desire-enlist-friend"
	MotivationDesireAttack       DiplomaticMotivationKind = "desire-attack"
	MotivationFearScienceRank    DiplomaticMotivationKind = "fear-science-rank"
	MotivationFearMilitaryRank   DiplomaticMotivationKind = "fear-military-rank"
	MotivationFearTradeRank      DiplomaticMotivationKind = "fear-trade-rank"
	MotivationFearPollution      DiplomaticMotivationKind = "fear-pollution"
)

// Priorities come from the actual current country strategy, not a second DIP
// strategy. Nil is an unavailable getter; an explicit source0 is legitimate.
type DiplomaticMotivationPriorities struct {
	FearCityDefense, DesireGold, DesireMakeFriend, FearPiracy, DesireEnlistFriend, DesireAttack *int64
	FearScienceRank, FearMilitaryRank, FearTradeRank, FearPollution                             *int64
}

// Pure arithmetic input, never canonical/source-callback authority. Producers
// may supply only OWN caches and authorized observations, not global rank or a
// hidden foreign census. Missing estimates/arguments are not source zeroes.
type DiplomaticMotivationFacts struct {
	CityDefenseAtRisk, OwnTotalValue       *int64
	DefenseCityID                          *string
	GoldRank, Income, Gold                 *int64
	Friends, Enemies, AtWarCount           *int64
	FriendPower, OwnPower, EnemyThreat     *int64
	PiracyLoss                             *int64
	KnowledgeRank, MilitaryRank, TradeRank *int64
	RoundsToDisaster                       *int64
	// CTP-POLLUTION-001: known no-disaster is neither an unknown forecast nor
	// zero rounds (imminent). Never collapse these distinct states.
	PollutionDisasterInactive                                          bool
	RanksEstimated, PowerEstimated, CityRiskEstimated, PiracyEstimated bool
}

type DiplomaticMotivation struct {
	Kind      DiplomaticMotivationKind `json:"kind"`
	Priority  int64                    `json:"priority"`
	Gold      *int64                   `json:"gold,omitempty"`
	CityID    *string                  `json:"city_id,omitempty"`
	Estimated bool                     `json:"estimated"`
}

type DiplomaticMotivationComputation struct {
	PolicyVersion string                          `json:"policy_version,omitempty"`
	Exclusions    []DiplomaticMotivationExclusion `json:"exclusions,omitempty"`
	Motivations   []DiplomaticMotivation
	Unavailable   []DiplomaticMotivationKind
	// Complete means all policy-enabled predicates/arguments were decidable.
	// Recorded exclusions are not known-false raw facts. This is neither full
	// original motivation behavior, foreign intelligence nor callback completion.
	Complete bool
}

func validateDiplomaticMotivationFacts(f DiplomaticMotivationFacts) error {
	if f.PollutionDisasterInactive && f.RoundsToDisaster != nil {
		return fmt.Errorf("contradictory motivation pollution forecast")
	}
	for _, n := range []*int64{f.CityDefenseAtRisk, f.OwnTotalValue, f.Gold, f.FriendPower, f.OwnPower, f.EnemyThreat, f.PiracyLoss} {
		if n != nil && (*n < 0 || *n > math.MaxInt32) {
			return fmt.Errorf("invalid diplomatic motivation amount")
		}
	}
	for _, n := range []*int64{f.GoldRank, f.KnowledgeRank, f.MilitaryRank, f.TradeRank} {
		if n != nil && (*n < 0 || *n > 100) {
			return fmt.Errorf("invalid authorized motivation rank")
		}
	}
	for _, n := range []*int64{f.Friends, f.Enemies, f.AtWarCount} {
		if n != nil && (*n < 0 || *n > 31) {
			return fmt.Errorf("invalid motivation counterpart count")
		}
	}
	for _, n := range []*int64{f.Income, f.RoundsToDisaster} {
		if n != nil && (*n < math.MinInt32 || *n > math.MaxInt32) {
			return fmt.Errorf("motivation source scalar exceeds signed32")
		}
	}
	if f.DefenseCityID != nil && len(*f.DefenseCityID) > 512 {
		return fmt.Errorf("motivation city reference exceeds bound")
	}
	return nil
}

// ComputeDiplomaticMotivations implements ALL active motivationevent.cpp PRE
// families and PRIMARY sorting. It does not enqueue StartNegotiations or grant
// outgoing proposal permission. AI062 fixes the invalid comparator with stable
// ASCENDING priority, retaining reverse PRE registration and within-hook order.
func ComputeDiplomaticMotivations(ctx context.Context, p DiplomaticPersonality, priorities DiplomaticMotivationPriorities, f DiplomaticMotivationFacts) (DiplomaticMotivationComputation, error) {
	return ComputeDiplomaticMotivationsWithPolicy(ctx, p, priorities, f, "")
}

// ComputeDiplomaticMotivationsWithPolicy preserves UNKNOWN raw ranks and records
// explicitly excluded predicates separately from unavailable enabled inputs.
func ComputeDiplomaticMotivationsWithPolicy(ctx context.Context, p DiplomaticPersonality, priorities DiplomaticMotivationPriorities, f DiplomaticMotivationFacts, policyVersion string) (DiplomaticMotivationComputation, error) {
	var zero DiplomaticMotivationComputation
	if err := ValidateContext(ctx); err != nil {
		return zero, err
	}
	exclusions, err := MotivationPolicyExclusions(policyVersion)
	if err != nil {
		return zero, err
	}
	if err := validateDiplomaticMotivationFacts(f); err != nil {
		return zero, err
	}
	result := DiplomaticMotivationComputation{PolicyVersion: policyVersion, Exclusions: exclusions, Motivations: []DiplomaticMotivation{}, Unavailable: []DiplomaticMotivationKind{}, Complete: true}
	fair := policyVersion == FairMotivationPolicyVersion
	add := func(kind DiplomaticMotivationKind, trigger DiplomaticDecision, priority *int64, gold *int64, city *string, argumentKnown bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !trigger.Known || trigger.Value && !argumentKnown {
			result.Complete = false
			result.Unavailable = append(result.Unavailable, kind)
			return nil
		}
		if !trigger.Value {
			return nil
		}
		if priority == nil || *priority < math.MinInt32 || *priority > math.MaxInt32 {
			return fmt.Errorf("missing/invalid triggered source motivation priority %s", kind)
		}
		m := DiplomaticMotivation{Kind: kind, Priority: *priority, Estimated: trigger.Estimated}
		if gold != nil {
			n := *gold
			m.Gold = &n
		}
		if city != nil {
			v := *city
			m.CityID = &v
		}
		result.Motivations = append(result.Motivations, m)
		return nil
	}
	number := DiplomaticNumber
	greaterZero := func(n int64) bool { return n > 0 }
	below75 := func(n int64) bool { return n < 75 }
	// The chained source pollution early returns ALL converge on >50. Its larger
	// Ecotopian/Diplomatic/Scientist clauses do not admit 51..200 via fallthrough.
	pollution := number(f.RoundsToDisaster, func(n int64) bool { return n <= 50 }, false)
	if f.PollutionDisasterInactive {
		pollution = DiplomaticKnown(false)
	}
	if err := add(MotivationFearPollution, pollution, priorities.FearPollution, nil, nil, true); err != nil {
		return zero, err
	}
	science := number(f.Enemies, greaterZero, false)
	if !fair {
		science = DiplomaticOr(science, number(f.KnowledgeRank, below75, f.RanksEstimated))
	}
	if err := add(MotivationFearScienceRank, science, priorities.FearScienceRank, nil, nil, true); err != nil {
		return zero, err
	}
	military := number(f.AtWarCount, greaterZero, false)
	if !fair {
		military = DiplomaticOr(military, number(f.MilitaryRank, below75, f.RanksEstimated))
	}
	if err := add(MotivationFearMilitaryRank, military, priorities.FearMilitaryRank, nil, nil, true); err != nil {
		return zero, err
	}
	if !fair {
		if err := add(MotivationFearTradeRank, number(f.TradeRank, below75, f.RanksEstimated), priorities.FearTradeRank, nil, nil, true); err != nil {
			return zero, err
		}
	}
	friendly := p.Diplomatic || p.Passive
	pressAdvantage, needPower := DiplomaticDecision{}, DiplomaticDecision{}
	needsPower := !friendly || f.Friends == nil || *f.Friends != 0
	if needsPower && f.FriendPower != nil && f.OwnPower != nil && f.EnemyThreat != nil {
		sum := *f.FriendPower + *f.OwnPower
		if sum > math.MaxInt32 {
			return zero, fmt.Errorf("motivation source combined power overflow")
		}
		ratio := 1.5
		if p.Evil || p.Military || p.Aggressive {
			ratio = 1.2
		}
		pressAdvantage = DiplomaticDecision{Known: true, Value: float64(sum) > float64(*f.EnemyThreat)*ratio, Estimated: f.PowerEstimated}
		needPower = DiplomaticDecision{Known: true, Value: float64(sum)*1.5 < float64(*f.EnemyThreat), Estimated: f.PowerEstimated}
	}
	attack := DiplomaticAnd(DiplomaticKnown(!friendly), pressAdvantage)
	if err := add(MotivationDesireAttack, attack, priorities.DesireAttack, nil, nil, true); err != nil {
		return zero, err
	}
	enlist := DiplomaticAnd(number(f.Friends, greaterZero, false), number(f.Enemies, greaterZero, false))
	if err := add(MotivationDesireEnlistFriend, enlist, priorities.DesireEnlistFriend, nil, nil, true); err != nil {
		return zero, err
	}
	piracy := DiplomaticDecision{}
	if f.PiracyLoss != nil && f.Income != nil {
		piracy = DiplomaticDecision{Known: true, Value: float64(*f.PiracyLoss) > float64(*f.Income)*.2, Estimated: f.PiracyEstimated}
	}
	if err := add(MotivationFearPiracy, piracy, priorities.FearPiracy, nil, nil, true); err != nil {
		return zero, err
	}
	makeFriend := DiplomaticOr(DiplomaticAnd(DiplomaticKnown(friendly), number(f.Friends, func(n int64) bool { return n == 0 }, false)), needPower)
	if err := add(MotivationDesireMakeFriend, makeFriend, priorities.DesireMakeFriend, nil, nil, true); err != nil {
		return zero, err
	}
	reserves := DiplomaticDecision{}
	var neededReserves *int64
	if f.Income != nil {
		n := *f.Income * 2
		if n < math.MinInt32 || n > math.MaxInt32 {
			return zero, fmt.Errorf("motivation source needed reserves overflow")
		}
		neededReserves = &n
		reserves = number(f.Gold, func(gold int64) bool { return n < gold }, false)
	}
	var gold DiplomaticDecision
	if fair {
		gold = DiplomaticOr(reserves, DiplomaticKnown(p.Economic))
	} else {
		gold = DiplomaticOr(number(f.GoldRank, below75, f.RanksEstimated), reserves, DiplomaticKnown(p.Economic))
	}
	if err := add(MotivationDesireGold, gold, priorities.DesireGold, neededReserves, nil, neededReserves != nil); err != nil {
		return zero, err
	}
	city := DiplomaticDecision{}
	if f.CityDefenseAtRisk != nil && f.OwnTotalValue != nil {
		city = DiplomaticDecision{Known: true, Value: float64(*f.CityDefenseAtRisk) > float64(*f.OwnTotalValue)*.1, Estimated: f.CityRiskEstimated}
	}
	if err := add(MotivationFearCityDefense, city, priorities.FearCityDefense, nil, f.DefenseCityID, f.DefenseCityID != nil); err != nil {
		return zero, err
	}
	sort.SliceStable(result.Motivations, func(i, j int) bool { return result.Motivations[i].Priority < result.Motivations[j].Priority })
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return result, nil
}
