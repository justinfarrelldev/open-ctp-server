package retail

import (
	"context"
	"testing"
)

func diplomaticStateFacts() DiplomaticStateObservation {
	return DiplomaticStateObservation{ViewerID: "own", OpponentID: "enemy", Contact: true, DesireWar: DiplomaticDecision{Known: true, Value: true}, Relative: DiplomaticStrengthKnowledge{Known: true, Category: DiplomaticAverage}, EffectiveRegard: analysisNumber(0)}
}
func TestSourceDiplomaticStatePersonalityAndPriority(t *testing.T) {
	// dstateevent: Default1, ProvokeWar75, MakeFriend80; the strongest wins.
	for _, test := range []struct {
		p        DiplomaticPersonality
		strength DiplomaticStrength
		regard   int64
		want     string
		priority int64
	}{{DiplomaticPersonality{Aggressive: true, Chaotic: true}, DiplomaticVeryWeak, 1000, "DIPLOMACY_PROVOKE_WAR", 75}, {DiplomaticPersonality{Aggressive: true, Good: true}, DiplomaticAverage, 300, "DIPLOMACY_DEFAULT", 1}, {DiplomaticPersonality{Aggressive: true, Good: true}, DiplomaticAverage, 299, "DIPLOMACY_PROVOKE_WAR", 75}, {DiplomaticPersonality{Aggressive: true, AlignmentNeutral: true}, DiplomaticAverage, 500, "DIPLOMACY_DEFAULT", 1}, {DiplomaticPersonality{Aggressive: true, AlignmentNeutral: true}, DiplomaticAverage, 499, "DIPLOMACY_PROVOKE_WAR", 75}, {DiplomaticPersonality{Evil: true, Military: true}, DiplomaticWeak, 1000, "DIPLOMACY_PROVOKE_WAR", 75}, {DiplomaticPersonality{Aggressive: true}, DiplomaticVeryWeak, 0, "DIPLOMACY_DEFAULT", 1}, {DiplomaticPersonality{Passive: true, Good: true, Lawful: true}, DiplomaticVeryWeak, 0, "DIPLOMACY_MAKE_FRIEND", 80}, {DiplomaticPersonality{Passive: true, Economic: true}, DiplomaticVeryWeak, 0, "DIPLOMACY_MAKE_FRIEND", 80}, {DiplomaticPersonality{Aggressive: true, Good: true, Chaotic: true}, DiplomaticVeryStrong, 1000, "DIPLOMACY_MAKE_FRIEND", 80}, {DiplomaticPersonality{Good: true, Chaotic: true}, DiplomaticStrong, 1000, "DIPLOMACY_DEFAULT", 1}} {
		input := diplomaticStateFacts()
		input.Personality = test.p
		input.Relative.Category = test.strength
		input.EffectiveRegard = analysisNumber(test.regard)
		selected, err := SelectDiplomaticState(context.Background(), input)
		if err != nil || selected.Incomplete || selected.State != test.want || selected.Priority != test.priority {
			t.Fatalf("diplomatic callback%+v=%+v %v", test, selected, err)
		}
	}
}
func TestSourceDiplomaticStateInitializationUnknownAndAdmission(t *testing.T) {
	input := DiplomaticStateObservation{ViewerID: "own", OpponentID: "enemy", Initialize: true}
	selected, err := SelectDiplomaticState(context.Background(), input)
	if err != nil || selected.State != "DIPLOMACY_DEFAULT" || selected.Priority != 0 || selected.Incomplete {
		t.Fatal("source initialization must not require private foreign facts/contact")
	}
	input.Initialize = false
	if _, err := SelectDiplomaticState(context.Background(), input); err == nil {
		t.Fatal("uncontacted next-state intelligence queried")
	}
	input.Contact = true
	input.Personality = DiplomaticPersonality{Aggressive: true}
	selected, err = SelectDiplomaticState(context.Background(), input)
	if err != nil || !selected.Incomplete || selected.State != "DIPLOMACY_DEFAULT" {
		t.Fatal("unknown war/strength became certain policy")
	}
	input.Personality = DiplomaticPersonality{Passive: true, Good: true, Lawful: true}
	selected, err = SelectDiplomaticState(context.Background(), input)
	if err != nil || selected.Incomplete || selected.State != "DIPLOMACY_MAKE_FRIEND" {
		t.Fatal("irrelevant unknown weaker-priority war desire contaminated known friendship")
	}
	input.OpponentID = input.ViewerID
	if _, err := SelectDiplomaticState(context.Background(), input); err == nil {
		t.Fatal("self diplomatic state accepted")
	}
}
