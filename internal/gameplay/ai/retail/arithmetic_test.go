package retail

import (
	"math"
	"reflect"
	"testing"
)

// Purpose: retain the source's deliberately limited OR predicate. This is NOT a
// lexicographic comparison or an all-dimensions strength comparison.
// Source: Squad_Strength::operator> and Goal::Is_Satisfied.
func TestRetailStrengthSatisfactionDimensions(t *testing.T) {
	for _, tc := range []struct {
		name    string
		needed  Strength
		greater bool
	}{
		{"attack", Strength{Attack: 1}, true}, {"defense", Strength{Defense: 1}, true}, {"transport", Strength{Transport: 1}, true},
		{"agents-ignored", Strength{Agents: 9999}, false}, {"ranged-ignored", Strength{Ranged: 10}, false}, {"defenders-ignored", Strength{Defenders: 5}, false}, {"value-ignored", Strength{Value: 50}, false}, {"bombard-ignored", Strength{LandBombard: 5}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.needed.GreaterThan(Strength{}); got != tc.greater {
				t.Fatalf("predicate=%v, want %v", got, tc.greater)
			}
			if got := Satisfied(tc.needed, Strength{}, 1); got == tc.greater {
				t.Fatalf("satisfied=%v", got)
			}
			if Satisfied(tc.needed, Strength{}, 0) {
				t.Fatal("no committed agents satisfied goal")
			}
		})
	}
}

// Purpose: each supported positive deficit admits a useful army; value and
// bombard alone do not. Source: Goal::Satisfied_By, independently of operator>.
func TestRetailStrengthContributionDimensions(t *testing.T) {
	cases := []struct {
		name string
		s    Strength
		want bool
	}{{"agents", Strength{Agents: 1}, true}, {"transport", Strength{Transport: 1}, true}, {"attack", Strength{Attack: 1}, true}, {"defense", Strength{Defense: 1}, true}, {"defenders", Strength{Defenders: 1}, true}, {"ranged", Strength{Ranged: 1}, true}, {"ranged-units", Strength{RangedUnits: 1}, true}, {"value", Strength{Value: 1}, false}, {"bombard", Strength{AirBombard: 1}, false}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Contributes(tc.s, tc.s); got != tc.want {
				t.Fatalf("contribution=%v", got)
			}
			if Contributes(tc.s, Strength{}) {
				t.Fatal("zero army contributes")
			}
			if Contributes(tc.s.Subtract(tc.s), tc.s) {
				t.Fatal("zero deficit contributes")
			}
		})
	}
}

func TestRetailStrengthArithmeticAndForceMatching(t *testing.T) {
	// Purpose: scales only source floating dimensions, never counts/transport;
	// subtraction retains negative deficits instead of clamping them.
	s := Strength{Agents: 3, Attack: 2, Defense: 4, Ranged: 6, Value: 8, Transport: 2, Defenders: 1, RangedUnits: 2, LandBombard: 2, WaterBombard: 3, AirBombard: 4}
	scaled, err := s.Scale(ForceMatch{Attack: 1.5, Defense: 2, Ranged: 0.5, Bombard: 3, Value: 0.25})
	if err != nil {
		t.Fatal(err)
	}
	want := Strength{Agents: 3, Attack: 3, Defense: 8, Ranged: 3, Value: 2, Transport: 2, Defenders: 1, RangedUnits: 2, LandBombard: 6, WaterBombard: 9, AirBombard: 12}
	if !reflect.DeepEqual(scaled, want) {
		t.Fatalf("scaled=%+v", scaled)
	}
	sum, err := s.Add(s)
	if err != nil {
		t.Fatal(err)
	}
	if got := sum.Subtract(s); !reflect.DeepEqual(got, s) {
		t.Fatalf("sum/remove=%+v", got)
	}
	if got := s.Subtract(sum); got.Attack != -2 || got.Agents != -3 {
		t.Fatalf("negative deficit lost=%+v", got)
	}
	if _, err := s.Scale(ForceMatch{Attack: math.Inf(1)}); err == nil {
		t.Fatal("nonfinite force matching accepted")
	}
	if _, err := (Strength{Agents: math.MaxInt32}).Add(Strength{Agents: 1}); err == nil {
		t.Fatal("strength count overflow accepted")
	}
	if _, err := (Strength{Attack: math.MaxFloat64}).Scale(ForceMatch{Attack: 2}); err == nil {
		t.Fatal("force multiplication overflow accepted")
	}
}

// Purpose: all capability combinations use CharacterizeArmy's exact gates;
// civilian/special and sea armies cannot claim the city-defense class.
func TestRetailAgentClassSourceMatrix(t *testing.T) {
	for _, tc := range []struct {
		class Class
		bits  uint32
	}{{ClassExplore, 1}, {ClassAttack, 2}, {ClassDefend, 4}, {ClassZOC, 8}, {ClassCapture, 16}, {ClassBombard, 32}, {ClassSpecial, 64}, {ClassTransport, 128}} {
		if uint32(tc.class) != tc.bits {
			t.Fatalf("source class bit=%x want %x", tc.class, tc.bits)
		}
	}
	for mask := 0; mask < 256; mask++ {
		facts := AgentClassFacts{Special: mask&1 != 0, CanAttack: mask&2 != 0, CanDefend: mask&4 != 0, Capture: mask&8 != 0, ZOC: mask&16 != 0, Bombard: mask&32 != 0, Transport: mask&64 != 0, Sea: mask&128 != 0}
		got := AgentClass(facts)
		want := ClassExplore
		if facts.Special {
			want |= ClassSpecial
		}
		if facts.CanAttack {
			want |= ClassAttack
		}
		if facts.CanDefend && !facts.Special && !facts.Sea {
			want |= ClassDefend
		}
		if facts.Capture {
			want |= ClassCapture
		}
		if facts.ZOC {
			want |= ClassZOC
		}
		if facts.Bombard {
			want |= ClassBombard
		}
		if facts.Transport {
			want |= ClassTransport
		}
		if got != want {
			t.Fatalf("facts=%+v class=%x want=%x", facts, got, want)
		}
		facts.Dead = true
		if AgentClass(facts) != 0 {
			t.Fatal("dead army retained class")
		}
	}
}

// Purpose: preserve the original mixture of double threat and float32
// enemy/allied/power terms, then truncate before adding threat bonus.
// Source: CTPGoal::Compute_Raw_Priority, not a replacement heuristic.
func TestRetailRawPriorityExactArithmetic(t *testing.T) {
	weights := PriorityWeights{Priority: 100, Threat: 100, EnemyValue: -200, AlliedValue: 100, Power: 20, DistanceHome: -10, DistanceEnemy: 2, ChokePoint: 7, Unexplored: -100}
	facts := PriorityFacts{CanUseSea: true, Threat: 25, MaxThreat: 100, EnemyValue: 10, MaxEnemyValue: 40, AlliedValue: 3, MaxAlliedValue: 6, Power: 5, MaxPower: 10, HomeSquaredDistance: 25, EnemySquaredDistance: 9, ChokePoint: true, Unexplored: true, Settlement: true, SettlementValue: 33, ThreatenBonus: 9}
	if got, err := RawPriority(weights, facts); err != nil || got != 40 {
		t.Fatalf("priority=%d %v, want 40", got, err)
	}
	if got, err := RawPriority(PriorityWeights{EnemyValue: 100}, PriorityFacts{CanUseSea: true, EnemyValue: 29, MaxEnemyValue: 100}); err != nil || got != 29 {
		t.Fatalf("float32 term=%d %v, want 29", got, err)
	}
	if got, err := RawPriority(PriorityWeights{Threat: 100}, PriorityFacts{CanUseSea: true, Threat: 29, MaxThreat: 100}); err != nil || got != 28 {
		t.Fatalf("double term=%d %v, want 28", got, err)
	}
	if got, err := RawPriority(PriorityWeights{DistanceHome: -1}, PriorityFacts{CanUseSea: true, HomeSquaredDistance: 2, ThreatenBonus: 2}); err != nil || got != 1 {
		t.Fatalf("truncate then bonus=%d %v, want 1", got, err)
	}
}

func TestRetailRawPriorityUnavailableAndBounds(t *testing.T) {
	// Purpose: terminal/sea gates precede score generation; source clamp bounds
	// and exact maximum equality are preserved without undefined float casts.
	for _, facts := range []PriorityFacts{{Complete: true}, {TargetWater: true}} {
		if got, err := RawPriority(PriorityWeights{Priority: 100}, facts); err != nil || got != BadUtility {
			t.Fatalf("unavailable=%d %v", got, err)
		}
	}
	for _, tc := range []struct {
		priority Utility
		want     Utility
	}{{MaxUtility, MaxUtility}, {MaxUtility + 1, MaxUtility - 1}, {BadUtility - 1, BadUtility}} {
		if got, err := RawPriority(PriorityWeights{Priority: tc.priority}, PriorityFacts{CanUseSea: true}); err != nil || got != tc.want {
			t.Fatalf("bound=%d %v want %d", got, err, tc.want)
		}
	}
	if _, err := RawPriority(PriorityWeights{}, PriorityFacts{CanUseSea: true, HomeSquaredDistance: -1}); err == nil {
		t.Fatal("negative squared distance accepted")
	}
	if _, err := RawPriority(PriorityWeights{}, PriorityFacts{CanUseSea: true, EnemyValue: math.NaN()}); err == nil {
		t.Fatal("nonfinite score fact accepted")
	}
}

func ordinaryBidFacts() BidFacts {
	return BidFacts{PretestPassed: true, IncursionAllowed: true, TargetOwner: 2, SquaredDistance: 25, MinimumMovement: 100}
}
func TestRetailMatchingValueExactArithmetic(t *testing.T) {
	// Purpose: use source ETA/time truncation, obsolete and positive trespass
	// bonuses, rather than replacing bids with shortest-path distance ranking.
	facts := ordinaryBidFacts()
	facts.Obsolete = true
	facts.Trespassing = true
	if got, err := MatchingValue(1000, BidWeights{Obsolete: 7, Trespassing: 11, DistanceModifier: -20}, facts); err != nil || got != 923 {
		t.Fatalf("matching=%d %v, want 923", got, err)
	}
	facts = ordinaryBidFacts()
	facts.MinimumMovement = 200
	if got, err := MatchingValue(1000, BidWeights{DistanceModifier: -20}, facts); err != nil || got != 955 {
		t.Fatalf("movement ETA=%d %v", got, err)
	}
	facts.SquaredDistance = 2
	facts.MinimumMovement = 300
	if got, err := MatchingValue(1000, BidWeights{DistanceModifier: -100}, facts); err != nil || got != 955 {
		t.Fatalf("fractional negative truncation=%d %v", got, err)
	}
}

func TestRetailMatchingGates(t *testing.T) {
	// Purpose: preserve the individual bid rejection gates from CTPGoal, with
	// safety-defined zero-speed handling, not a strategy/top-N approximation.
	for _, tc := range []struct {
		name  string
		alter func(*BidFacts)
		want  Utility
	}{
		{"dead", func(f *BidFacts) { f.Dead = true }, BadUtility}, {"pretest", func(f *BidFacts) { f.PretestPassed = false }, BadUtility}, {"garrison", func(f *BidFacts) { f.NeededForGarrison = true }, BadUtility},
		{"no-incursion", func(f *BidFacts) { f.IncursionAllowed = false }, BadUtility},
		{"civilian-special", func(f *BidFacts) { f.IncursionAllowed = false; f.Special = true }, 1000},
		{"armed-special", func(f *BidFacts) { f.IncursionAllowed = false; f.Special = true; f.Attack = 1 }, BadUtility},
		{"zoc-special", func(f *BidFacts) { f.IncursionAllowed = false; f.Special = true; f.ZOC = true }, BadUtility},
		{"barbarian-owner", func(f *BidFacts) { f.IncursionAllowed = false; f.TargetOwner = 0 }, 1000},
		{"no-transport", func(f *BidFacts) { f.DifferentContinent = true }, BadUtility},
		{"air", func(f *BidFacts) { f.DifferentContinent = true; f.Air = true }, 1000},
		{"loaded", func(f *BidFacts) { f.DifferentContinent = true; f.HasCargo = true }, 1000},
		{"has-transport", func(f *BidFacts) { f.DifferentContinent = true; f.PlayerCargoCapacity = 1 }, 1000},
		{"zero-speed-path", func(f *BidFacts) { f.MinimumMovement = 0 }, BadUtility},
		{"zero-speed-local", func(f *BidFacts) { f.MinimumMovement = 0; f.SquaredDistance = 0 }, 1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			facts := ordinaryBidFacts()
			tc.alter(&facts)
			weights := BidWeights{DistanceModifier: -1}
			got, err := MatchingValue(1000, weights, facts)
			if err != nil || got != tc.want {
				t.Fatalf("matching=%d %v want %d", got, err, tc.want)
			}
		})
	}
}
