package retail

import (
	"context"
	"errors"
	"testing"
)

func TestOwnDiplomaticHistoryWarDesireAndStateTimeline(t *testing.T) {
	// Own observed war starts39950. At round40000 an aggressive source war can
	// continue (50<90); at40040 it stops (90<90 is false). AI-025 retains these
	// ages without truncating timestamps above32767. No commands/RNG are involved.
	personality := DiplomaticPersonality{Aggressive: true, Chaotic: true, Evil: true, Military: true}
	history := DiplomaticHistoryFacts{WarActive: true, WarStart: analysisNumber(39950), WarEnd: analysisNumber(-1)}
	for _, test := range []struct {
		round           int64
		want, estimated bool
		state           string
	}{{40000, true, true, "DIPLOMACY_PROVOKE_WAR"}, {40040, false, false, "DIPLOMACY_DEFAULT"}} {
		clocks, err := ObserveDiplomaticClocks(test.round, history)
		if err != nil {
			t.Fatal(err)
		}
		decision, err := ComputeDiplomaticWarDesire(context.Background(), personality, DiplomaticWarFacts{BestHotwarEnemy: analysisBool(true), Relative: DiplomaticStrengthKnowledge{Known: true, Category: DiplomaticAverage, Estimated: true}, CitiesAtRisk: analysisNumber(0), TurnsAtPeace: clocks.TurnsAtPeace, TurnsAtWar: clocks.TurnsAtWar})
		if err != nil || !decision.Known || decision.Estimated != test.estimated || decision.Value != test.want {
			t.Fatalf("history -> desire at%d=%+v %v", test.round, decision, err)
		}
		state, err := SelectDiplomaticState(context.Background(), DiplomaticStateObservation{ViewerID: "own", OpponentID: "enemy", Contact: true, Personality: personality, DesireWar: decision})
		if err != nil || state.State != test.state || state.Incomplete != test.estimated {
			t.Fatalf("desire -> state at%d=%+v %v", test.round, state, err)
		}
	}
}
func TestDiplomaticThreeValuedDecisionsDoNotInventOrOverrequireFacts(t *testing.T) {
	personality := DiplomaticPersonality{Aggressive: true}
	result, err := ComputeDiplomaticWarDesire(context.Background(), personality, DiplomaticWarFacts{})
	if err != nil || result.Known {
		t.Fatal("wholly unknown observations became a decision")
	}
	result, err = ComputeDiplomaticWarDesire(context.Background(), personality, DiplomaticWarFacts{CitiesAtRisk: analysisNumber(30)})
	if err != nil || !result.Known || result.Value {
		t.Fatal("decisive known own risk lost to unrelated unknown facts")
	}
	estimatedFalse := DiplomaticDecision{Known: true, Estimated: true}
	unknown := DiplomaticDecision{}
	knownTrue := diplomaticKnown(true)
	knownFalse := diplomaticKnown(false)
	if result := diplomaticAnd(unknown, knownFalse); !result.Known || result.Value {
		t.Fatal("unknown AND false is not known false")
	}
	if result := diplomaticOr(unknown, knownTrue); !result.Known || !result.Value {
		t.Fatal("unknown OR true is not known true")
	}
	if !diplomaticOr(estimatedFalse, knownFalse).Estimated {
		t.Fatal("estimate metadata lost in all-false disjunction")
	}
}
func TestDiplomaticEconomicRestraintStrictThresholdMatrix(t *testing.T) {
	for _, age := range []int64{10, 11} {
		for _, regard := range []int64{100, 101} {
			for _, trust := range []int64{300, 301} {
				facts := warFacts()
				facts.LastHotwarAttackAge = analysisNumber(age)
				facts.EffectiveRegard = analysisNumber(regard)
				facts.Trust = analysisNumber(trust)
				decision, err := ComputeDiplomaticWarDesire(context.Background(), DiplomaticPersonality{Aggressive: true, Diplomatic: true}, facts)
				want := !(age > 10 && regard > 100 && trust > 300)
				if err != nil || !decision.Known || decision.Value != want {
					t.Fatalf("economic threshold age%d regard%d trust%d=%+v %v", age, regard, trust, decision, err)
				}
			}
		}
	}
}

func TestDiplomaticAdmissionBoundsAndCancellation(t *testing.T) {
	if _, err := ObserveDiplomaticStrength(&DiplomaticStrengthFacts{Units: 1<<53 - 1, Production: 1}, &DiplomaticStrengthFacts{}); err == nil {
		t.Fatal("non-exact source-double strength total admitted")
	}
	facts := warFacts()
	facts.TurnsAtWar = analysisNumber(-2)
	if _, err := ComputeDiplomaticWarDesire(context.Background(), DiplomaticPersonality{}, facts); err == nil {
		t.Fatal("invalid duration sentinel admitted")
	}
	facts = warFacts()
	facts.Trust = analysisNumber(1001)
	if _, err := ComputeDiplomaticWarDesire(context.Background(), DiplomaticPersonality{}, facts); err == nil {
		t.Fatal("out-of-range own trust admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ComputeDiplomaticWarDesire(ctx, DiplomaticPersonality{}, warFacts()); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled war computation accepted")
	}
	if _, err := SelectDiplomaticState(ctx, diplomaticStateFacts()); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled state computation accepted")
	}
}
