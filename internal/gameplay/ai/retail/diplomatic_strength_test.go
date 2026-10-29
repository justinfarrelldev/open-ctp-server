package retail

import "testing"

func TestObservedDiplomaticStrengthStrictSourceBoundaries(t *testing.T) {
	// Player::GetRelativeStrength sums units/gold/buildings/wonders/production
	// as double, then applies strict2.0/1.5 comparisons in this exact order.
	for _, test := range []struct {
		own, other int64
		want       DiplomaticStrength
	}{{100, 201, DiplomaticVeryWeak}, {100, 200, DiplomaticWeak}, {100, 151, DiplomaticWeak}, {100, 150, DiplomaticAverage}, {150, 100, DiplomaticAverage}, {151, 100, DiplomaticStrong}, {200, 100, DiplomaticStrong}, {201, 100, DiplomaticVeryStrong}, {0, 0, DiplomaticAverage}, {0, 1, DiplomaticVeryWeak}, {1, 0, DiplomaticVeryStrong}} {
		result, err := ObserveDiplomaticStrength(&DiplomaticStrengthFacts{Units: test.own}, &DiplomaticStrengthFacts{Units: test.other, Estimated: true})
		if err != nil || !result.Known || !result.Estimated || result.Category != test.want {
			t.Fatalf("strength%+v=%+v %v", test, result, err)
		}
	}
	result, err := ObserveDiplomaticStrength(&DiplomaticStrengthFacts{Units: 20, Gold: 20, Buildings: 20, Wonders: 20, Production: 20}, &DiplomaticStrengthFacts{Units: 100})
	if err != nil || result.Category != DiplomaticAverage || result.Estimated {
		t.Fatal("source strength categories were omitted or relabelled")
	}
}
func TestObservedDiplomaticStrengthUnknownIsNotMissingPlayersVeryStrongFallback(t *testing.T) {
	result, err := ObserveDiplomaticStrength(&DiplomaticStrengthFacts{Units: 100}, nil)
	if err != nil || result.Known {
		t.Fatal("unknown foreign economy became zero/very weak actual strength")
	}
	if _, err := ObserveDiplomaticStrength(&DiplomaticStrengthFacts{Gold: -1}, &DiplomaticStrengthFacts{}); err == nil {
		t.Fatal("negative strength admitted")
	}
}
