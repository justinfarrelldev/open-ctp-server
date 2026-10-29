package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func diplomaticPolicyProgram(t *testing.T, missing bool) *rules.OriginalAIProgram {
	t.Helper()
	files := originalPolicyTestFiles()
	files["personalities.txt"] = []byte("PERSONALITY_ZERO {} PERSONALITY_PEACEFUL { Conquest:Passive Alignment:Good Trustworthiness:Lawful } PERSONALITY_WARLIKE { Conquest:Agressive Alignment:Evil Trustworthiness:Chaotic Discovery:Military }")
	files["diplomacy.txt"] = []byte("DIPLOMACY_DEFAULT { Threaten 50 WantMapTurns 50 } DIPLOMACY_PROVOKE_WAR { Inherit DIPLOMACY_DEFAULT Threaten 70 }")
	if !missing {
		files["diplomacy.txt"] = append(files["diplomacy.txt"], []byte("DIPLOMACY_MAKE_FRIEND { Inherit DIPLOMACY_DEFAULT Threaten 10 }")...)
	}
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	return program
}
func TestPinnedDiplomaticPolicyDoesNotTrustCompetingPersonalityOrMissingReference(t *testing.T) {
	input := retail.DiplomaticStateObservation{ViewerID: "own", OpponentID: "enemy", Contact: true, Personality: retail.DiplomaticPersonality{Aggressive: true, Chaotic: true}, DesireWar: retail.DiplomaticDecision{Known: true, Value: true}}
	program := diplomaticPolicyProgram(t, false)
	policy, err := ComposeOriginalDiplomaticPolicy(context.Background(), program, "personality_peaceful", input)
	if err != nil {
		t.Fatal(err)
	}
	if policy.CatalogHash != program.ContentHash() || policy.PersonalityOrdinal != 1 || policy.Selection.State != "DIPLOMACY_MAKE_FRIEND" || policy.Selection.Incomplete {
		t.Fatalf("pinned peaceful state=%+v", policy)
	}
	if value, known := policy.Diplomacy.Scalar("Threaten"); !known || value != "10" {
		t.Fatal("friend override absent")
	}
	if value, known := policy.Diplomacy.Scalar("WantMapTurns"); !known || value != "50" {
		t.Fatal("parent diplomacy field lost")
	}
	if _, err := ComposeOriginalDiplomaticPolicy(context.Background(), diplomaticPolicyProgram(t, true), "PERSONALITY_PEACEFUL", input); err == nil {
		t.Fatal("missing selected diplomacy became database0")
	}
	if _, err := ComposeOriginalDiplomaticPolicy(context.Background(), program, "missing", input); err == nil {
		t.Fatal("missing personality became database0")
	}
}
func TestPinnedWarDesireAndDiplomaticStateComposeFromSamePersonality(t *testing.T) {
	program := diplomaticPolicyProgram(t, false)
	best := true
	peace, war, risk := int64(15), int64(-1), int64(0)
	facts := retail.DiplomaticWarFacts{BestHotwarEnemy: &best, Relative: retail.DiplomaticStrengthKnowledge{Known: true, Category: retail.DiplomaticAverage}, TurnsAtPeace: &peace, TurnsAtWar: &war, CitiesAtRisk: &risk}
	for _, test := range []struct {
		personality string
		want        bool
		state       string
	}{{"PERSONALITY_PEACEFUL", false, "DIPLOMACY_MAKE_FRIEND"}, {"PERSONALITY_WARLIKE", true, "DIPLOMACY_PROVOKE_WAR"}} {
		desire, err := ComputeOriginalDiplomaticWarDesire(context.Background(), program, test.personality, facts)
		if err != nil || !desire.Known || desire.Value != test.want {
			t.Fatalf("pinned war desire=%+v %v", desire, err)
		}
		policy, err := ComposeOriginalDiplomaticPolicy(context.Background(), program, test.personality, retail.DiplomaticStateObservation{ViewerID: "own", OpponentID: "enemy", Contact: true, DesireWar: desire})
		if err != nil || policy.Selection.State != test.state {
			t.Fatalf("war -> state -> composition=%+v %v", policy, err)
		}
	}
}

func TestSelectedDiplomaticPolicyLiteralFriendAndProvokeValues(t *testing.T) {
	program := selectedOriginalPolicyProgram(t)
	input := retail.DiplomaticStateObservation{ViewerID: "own", OpponentID: "enemy", Contact: true, DesireWar: retail.DiplomaticDecision{Known: true, Value: true}}
	for _, test := range []struct {
		personality, state, threat string
		ordinal                    int
	}{{"PERSONALITY_GHANDI", "DIPLOMACY_MAKE_FRIEND", "10", 1}, {"PERSONALITY_STALIN", "DIPLOMACY_PROVOKE_WAR", "70", 2}} {
		policy, err := ComposeOriginalDiplomaticPolicy(context.Background(), program, test.personality, input)
		if err != nil {
			t.Fatal(err)
		}
		if policy.PersonalityOrdinal != test.ordinal || policy.Selection.State != test.state {
			t.Fatalf("selected policy=%+v", policy)
		}
		if value, known := policy.Diplomacy.Scalar("Threaten"); !known || value != test.threat {
			t.Fatalf("selected Threaten=%q %v", value, known)
		}
	}
}
