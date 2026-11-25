// Package retail implements source-backed, projection-independent CTP2 AI
// algorithms. It has no canonical world, database, session or IO authority.
// These algorithms are not by themselves a complete retail controller.
package retail

import (
	"fmt"
	"math"
)

type Utility int32

const (
	BadUtility Utility = -99999999
	MaxUtility Utility = 99999999
)

type Class uint32

const (
	ClassExplore Class = 1 << iota
	ClassAttack
	ClassDefend
	ClassZOC
	ClassCapture
	ClassBombard
	ClassSpecial
	ClassTransport
)
const allClasses = ClassExplore | ClassAttack | ClassDefend | ClassZOC | ClassCapture | ClassBombard | ClassSpecial | ClassTransport

type AgentClassFacts struct{ Dead, Special, CanAttack, CanDefend, Capture, ZOC, Bombard, Transport, Sea bool }

func AgentClass(f AgentClassFacts) Class {
	if f.Dead {
		return 0
	}
	class := ClassExplore
	if f.Special {
		class |= ClassSpecial
	}
	if f.CanAttack {
		class |= ClassAttack
	}
	if f.CanDefend {
		class |= ClassDefend
	}
	if f.Capture {
		class |= ClassCapture
	}
	if f.ZOC {
		class |= ClassZOC
	}
	if f.Bombard {
		class |= ClassBombard
	}
	if f.Transport {
		class |= ClassTransport
	}
	if f.Sea || f.Special {
		class &^= ClassDefend
	}
	return class
}

type Strength struct {
	Agents, Transport, Defenders, RangedUnits int64
	Attack, Defense, Ranged, Value            float64
	LandBombard, WaterBombard, AirBombard     float64
}
type ForceMatch struct{ Attack, Defense, Ranged, Bombard, Value float64 }

func finite(values ...float64) bool {
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return false
		}
	}
	return true
}
func (s Strength) valid() bool {
	return finite(s.Attack, s.Defense, s.Ranged, s.Value, s.LandBombard, s.WaterBombard, s.AirBombard) && s.Agents >= math.MinInt32 && s.Agents <= math.MaxInt32 && s.Transport >= math.MinInt32 && s.Transport <= math.MaxInt32 && s.Defenders >= math.MinInt32 && s.Defenders <= math.MaxInt32 && s.RangedUnits >= math.MinInt32 && s.RangedUnits <= math.MaxInt32
}
func (s Strength) Add(t Strength) (Strength, error) {
	if !s.valid() || !t.valid() {
		return Strength{}, fmt.Errorf("invalid retail squad strength")
	}
	sum := Strength{Agents: s.Agents + t.Agents, Transport: s.Transport + t.Transport, Defenders: s.Defenders + t.Defenders, RangedUnits: s.RangedUnits + t.RangedUnits, Attack: s.Attack + t.Attack, Defense: s.Defense + t.Defense, Ranged: s.Ranged + t.Ranged, Value: s.Value + t.Value, LandBombard: s.LandBombard + t.LandBombard, WaterBombard: s.WaterBombard + t.WaterBombard, AirBombard: s.AirBombard + t.AirBombard}
	if !sum.valid() {
		return Strength{}, fmt.Errorf("retail squad strength overflow")
	}
	return sum, nil
}
func (s Strength) Subtract(t Strength) Strength {
	return Strength{Agents: s.Agents - t.Agents, Transport: s.Transport - t.Transport, Defenders: s.Defenders - t.Defenders, RangedUnits: s.RangedUnits - t.RangedUnits, Attack: s.Attack - t.Attack, Defense: s.Defense - t.Defense, Ranged: s.Ranged - t.Ranged, Value: s.Value - t.Value, LandBombard: s.LandBombard - t.LandBombard, WaterBombard: s.WaterBombard - t.WaterBombard, AirBombard: s.AirBombard - t.AirBombard}
}
func (s Strength) Scale(f ForceMatch) (Strength, error) {
	if !s.valid() || !finite(f.Attack, f.Defense, f.Ranged, f.Bombard, f.Value) {
		return Strength{}, fmt.Errorf("invalid retail force matching")
	}
	s.Attack *= f.Attack
	s.Defense *= f.Defense
	s.Ranged *= f.Ranged
	s.Value *= f.Value
	s.LandBombard *= f.Bombard
	s.WaterBombard *= f.Bombard
	s.AirBombard *= f.Bombard
	if !s.valid() {
		return Strength{}, fmt.Errorf("retail force matching overflow")
	}
	return s, nil
}

// GreaterThan is the source OR test, intentionally not a sorting relation.
func (s Strength) GreaterThan(t Strength) bool {
	return s.Attack > t.Attack || s.Defense > t.Defense || s.Transport > t.Transport
}
func Satisfied(needed, have Strength, committedAgents int) bool {
	return committedAgents > 0 && !needed.GreaterThan(have)
}
func Contributes(deficit, candidate Strength) bool {
	return deficit.Transport > 0 && candidate.Transport > 0 || deficit.Agents > 0 && candidate.Agents > 0 || deficit.Attack > 0 && candidate.Attack > 0 || deficit.Defense > 0 && candidate.Defense > 0 || deficit.Defenders > 0 && candidate.Defenders > 0 || deficit.Ranged > 0 && candidate.Ranged > 0 || deficit.RangedUnits > 0 && candidate.RangedUnits > 0
}

type PriorityWeights struct{ Priority, Threat, EnemyValue, AlliedValue, Power, DistanceHome, DistanceEnemy, ChokePoint, Unexplored Utility }
type PriorityFacts struct {
	Complete, CanUseSea, TargetWater                                        bool
	Threat, MaxThreat                                                       int32
	EnemyValue, MaxEnemyValue, AlliedValue, MaxAlliedValue, Power, MaxPower float64
	HomeSquaredDistance, EnemySquaredDistance                               float64
	ChokePoint, Unexplored, Settlement                                      bool
	// NoEligibleForeigner is a positive absence proof, not missing foreign
	// intelligence. CTP-MAP-001 excludes the source's ghost/self center fallback.
	NoEligibleForeigner bool
	SettlementValue     float64
	ThreatenBonus       Utility
}

func RawPriority(w PriorityWeights, f PriorityFacts) (Utility, error) {
	if f.Complete || !f.CanUseSea && f.TargetWater {
		return BadUtility, nil
	}
	if !finite(f.EnemyValue, f.MaxEnemyValue, f.AlliedValue, f.MaxAlliedValue, f.Power, f.MaxPower, f.HomeSquaredDistance, f.EnemySquaredDistance, f.SettlementValue) || f.HomeSquaredDistance < 0 || f.EnemySquaredDistance < 0 || f.NoEligibleForeigner && f.EnemySquaredDistance != 0 {
		return BadUtility, fmt.Errorf("invalid observed retail priority facts")
	}
	value := float64(w.Priority)
	if f.MaxThreat > 0 {
		value += float64(f.Threat) / float64(f.MaxThreat) * float64(w.Threat)
	}
	enemy, err := sourceFloatTerm(f.EnemyValue, f.MaxEnemyValue, w.EnemyValue, false)
	if err != nil {
		return BadUtility, err
	}
	value += enemy
	allied, err := sourceFloatTerm(f.AlliedValue, f.MaxAlliedValue, w.AlliedValue, true)
	if err != nil {
		return BadUtility, err
	}
	value += allied
	power, err := sourceFloatTerm(f.Power, f.MaxPower, w.Power, true)
	if err != nil {
		return BadUtility, err
	}
	value += power
	value += math.Sqrt(f.HomeSquaredDistance) * float64(w.DistanceHome)
	if !f.NoEligibleForeigner {
		value += math.Sqrt(f.EnemySquaredDistance) * float64(w.DistanceEnemy)
	}
	if f.ChokePoint {
		value += float64(w.ChokePoint)
	}
	if f.Unexplored {
		value += float64(w.Unexplored)
	}
	if f.Settlement {
		value += float64(f.SettlementValue)
	}
	if !finite(value) {
		return BadUtility, fmt.Errorf("retail priority arithmetic is not finite")
	}
	// A wide intermediate preserves truncate-before-bonus semantics while avoiding
	// the source's undefined float-to-sint32 cast before its intended clamp.
	if value > float64(MaxUtility)-float64(f.ThreatenBonus)+1 {
		return MaxUtility - 1, nil
	}
	if value < float64(BadUtility)-float64(f.ThreatenBonus)-1 {
		return BadUtility, nil
	}
	total := int64(math.Trunc(value)) + int64(f.ThreatenBonus)
	if total > int64(MaxUtility) {
		return MaxUtility - 1, nil
	}
	if total < int64(BadUtility) {
		return BadUtility, nil
	}
	return Utility(total), nil
}
func sourceFloatTerm(numerator, denominator float64, bonus Utility, positiveOnly bool) (float64, error) {
	n, d := float32(numerator), float32(denominator)
	if !finite(float64(n), float64(d)) {
		return 0, fmt.Errorf("retail priority float32 input overflow")
	}
	if d == 0 || positiveOnly && d < 0 {
		return 0, nil
	}
	ratio := float32(n / d)
	term := float32(ratio * float32(bonus))
	if !finite(float64(term)) {
		return 0, fmt.Errorf("retail priority float32 term overflow")
	}
	return float64(term), nil
}

type BidWeights struct{ Obsolete, Trespassing, DistanceModifier Utility }
type BidFacts struct {
	Dead, PretestPassed, IncursionAllowed                  bool
	TargetOwner                                            int
	Special, ZOC, NeededForGarrison, Obsolete, Trespassing bool
	Attack                                                 int
	HasCargo, DifferentContinent, Air                      bool
	PlayerCargoCapacity                                    int
	SquaredDistance, MinimumMovement                       float64
}

func MatchingValue(raw Utility, w BidWeights, f BidFacts) (Utility, error) {
	if f.Dead || !f.PretestPassed || f.NeededForGarrison {
		return BadUtility, nil
	}
	if f.TargetOwner > 0 && !f.IncursionAllowed && (!f.Special || f.Attack > 0 || f.ZOC) {
		return BadUtility, nil
	}
	if !f.HasCargo && f.DifferentContinent && !f.Air && f.PlayerCargoCapacity <= 0 {
		return BadUtility, nil
	}
	if !finite(f.SquaredDistance, f.MinimumMovement) || f.SquaredDistance < 0 || f.MinimumMovement < 0 {
		return BadUtility, fmt.Errorf("invalid observed retail bid facts")
	}
	distance := math.Sqrt(f.SquaredDistance)
	if distance > 0 && f.MinimumMovement == 0 {
		return BadUtility, nil
	}
	eta := 0.0
	if distance > 0 {
		eta = distance * 100 / f.MinimumMovement
	}
	timeTerm := math.Trunc(eta*float64(w.DistanceModifier) + distance)
	if !finite(timeTerm) || timeTerm < float64(math.MinInt32) || timeTerm > float64(math.MaxInt32) {
		return BadUtility, fmt.Errorf("retail matching time term overflow")
	}
	total := int64(raw) + int64(timeTerm)
	if f.Obsolete {
		total += int64(w.Obsolete)
	}
	if f.Trespassing && w.Trespassing > 0 {
		total += int64(w.Trespassing)
	}
	if total < math.MinInt32 || total > math.MaxInt32 {
		return BadUtility, fmt.Errorf("retail matching utility overflow")
	}
	return Utility(total), nil
}

// PlanUtility excludes BAD bids, then averages with signed integer truncation.
func PlanUtility(bids []Utility) (Utility, bool) {
	var total int64
	count := int64(0)
	for _, bid := range bids {
		if bid > BadUtility {
			total += int64(bid)
			count++
		}
	}
	if count == 0 {
		return BadUtility, false
	}
	return Utility(total / count), true
}
