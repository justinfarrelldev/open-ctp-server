package retail

import (
	"context"
	"testing"
)

func warFacts() DiplomaticWarFacts {
	return DiplomaticWarFacts{BestHotwarEnemy: analysisBool(true), Relative: DiplomaticStrengthKnowledge{Known: true, Category: DiplomaticVeryStrong}, TurnsAtPeace: analysisNumber(-1), TurnsAtWar: analysisNumber(-1), CitiesAtRisk: analysisNumber(0), LastHotwarAttackAge: analysisNumber(9999), EffectiveRegard: analysisNumber(100), Trust: analysisNumber(300)}
}
func TestSourceDiplomaticWarDesireRiskPeaceAndWarDurationBoundaries(t *testing.T) {
	// Diplomat::ComputeDesireWarWith: source passivity-specific risk >=20/25/30,
	// peace >14/>29, exact relative-strength gates and war <30/45/90.
	for _, test := range []struct {
		personality DiplomaticPersonality
		risk, war   int64
		want        bool
	}{{DiplomaticPersonality{Passive: true}, 19, 29, true}, {DiplomaticPersonality{Passive: true}, 20, 29, false}, {DiplomaticPersonality{Passive: true}, 0, 30, false}, {DiplomaticPersonality{ConquestNeutral: true}, 24, 44, true}, {DiplomaticPersonality{ConquestNeutral: true}, 25, 44, false}, {DiplomaticPersonality{ConquestNeutral: true}, 0, 45, false}, {DiplomaticPersonality{Aggressive: true}, 29, 89, true}, {DiplomaticPersonality{Aggressive: true}, 30, 89, false}, {DiplomaticPersonality{Aggressive: true}, 0, 90, false}} {
		facts := warFacts()
		facts.CitiesAtRisk = analysisNumber(test.risk)
		facts.TurnsAtWar = analysisNumber(test.war)
		decision, err := ComputeDiplomaticWarDesire(context.Background(), test.personality, facts)
		if err != nil || !decision.Known || decision.Value != test.want {
			t.Fatalf("war boundary%+v=%+v %v", test, decision, err)
		}
	}
	for _, test := range []struct {
		personality DiplomaticPersonality
		peace       int64
		strength    DiplomaticStrength
		want        bool
	}{{DiplomaticPersonality{Passive: true}, 14, DiplomaticStrong, true}, {DiplomaticPersonality{Passive: true}, 15, DiplomaticStrong, false}, {DiplomaticPersonality{Passive: true}, -1, DiplomaticStrong, false}, {DiplomaticPersonality{ConquestNeutral: true}, 29, DiplomaticAverage, true}, {DiplomaticPersonality{ConquestNeutral: true}, 30, DiplomaticAverage, false}, {DiplomaticPersonality{Aggressive: true}, 0, DiplomaticWeak, false}} {
		facts := warFacts()
		facts.TurnsAtPeace = analysisNumber(test.peace)
		facts.Relative.Category = test.strength
		decision, err := ComputeDiplomaticWarDesire(context.Background(), test.personality, facts)
		if err != nil || !decision.Known || decision.Value != test.want {
			t.Fatalf("peace boundary%+v=%+v %v", test, decision, err)
		}
	}
}
func TestSourceDiplomaticWarDesireEconomicRestraintAndUnknown(t *testing.T) {
	personality := DiplomaticPersonality{Aggressive: true, Economic: true}
	facts := warFacts()
	facts.LastHotwarAttackAge = analysisNumber(11)
	facts.EffectiveRegard = analysisNumber(101)
	facts.Trust = analysisNumber(301)
	decision, err := ComputeDiplomaticWarDesire(context.Background(), personality, facts)
	if err != nil || !decision.Known || decision.Value {
		t.Fatal("economic peaceful restraint ignored")
	}
	facts.LastHotwarAttackAge = analysisNumber(10)
	decision, err = ComputeDiplomaticWarDesire(context.Background(), personality, facts)
	if err != nil || !decision.Known || !decision.Value {
		t.Fatal("strict >10 elapsed-attack boundary lost")
	}
	facts.Relative.Known = false
	decision, err = ComputeDiplomaticWarDesire(context.Background(), personality, facts)
	if err != nil || decision.Known {
		t.Fatal("unknown strength invented")
	}
	facts.BestHotwarEnemy = analysisBool(false)
	decision, err = ComputeDiplomaticWarDesire(context.Background(), personality, facts)
	if err != nil || !decision.Known || decision.Value {
		t.Fatal("known non-best enemy used unrelated unknown intelligence")
	}
	facts = warFacts()
	facts.Relative.Estimated = true
	decision, err = ComputeDiplomaticWarDesire(context.Background(), personality, facts)
	if err != nil || !decision.Known || !decision.Estimated {
		t.Fatal("observed relative estimate lost its confidence label")
	}
}
