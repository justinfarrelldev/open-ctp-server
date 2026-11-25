package ai

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func originalPolicyTestFiles() map[string][]byte {
	files := make(map[string][]byte)
	for _, name := range rules.OriginalAIFilenames() {
		files[name] = []byte("ROOT {}")
	}
	return files
}
func strategicPolicyProgram(t *testing.T, missing bool) *rules.OriginalAIProgram {
	t.Helper()
	files := originalPolicyTestFiles()
	files["personalities.txt"] = []byte("PERSONALITY_ZERO {} PERSONALITY_LEADER { Exploration:Minimal Expansion:Average Discovery:Military Conquest:Neutral Trustworthiness:Lawful Alignment:Good }")
	files["strategies.txt"] = []byte("STRATEGY_BARBARIAN {} STRATEGY_MILITARIST_DEFAULT { SciencePercent 60 MinSettleDistance 4 DefensiveGarrisonCount 1 } STRATEGY_DEFENSE_VERY_HIGH { DefensiveGarrisonCount 4 } STRATEGY_DEFENSE_NONE {} STRATEGY_EXPLORE_NEAR {} STRATEGY_SETTLE_COMPACT { MinSettleDistance 5 }")
	if missing {
		files["strategies.txt"] = []byte(strings.ReplaceAll(string(files["strategies.txt"]), "STRATEGY_SETTLE_COMPACT { MinSettleDistance 5 }", ""))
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
func strategicPolicyFacts() retail.StrategicObservation {
	zero, threat := int64(0), int64(50001)
	return retail.StrategicObservation{ViewerID: "own", Round: 76, OwnNuclearCount: &zero, AverageSettledContinentSize: &zero, MaximumThreat: &threat, Personality: retail.StrategicPersonality{Scientist: true}}
}
func TestOriginalStrategicPolicyUsesCatalogPersonalityAndSafeComposition(t *testing.T) {
	program := strategicPolicyProgram(t, false)
	policy, err := ComposeOriginalStrategicPolicy(context.Background(), program, "personality_leader", strategicPolicyFacts())
	if err != nil {
		t.Fatal(err)
	}
	if policy.CatalogHash != program.ContentHash() || policy.PersonalityOrdinal != 1 || policy.Selection.Base != "STRATEGY_MILITARIST_DEFAULT" || policy.Selection.Incomplete {
		t.Fatalf("source policy=%+v", policy)
	}
	for key, want := range map[string]string{"SciencePercent": "60", "MinSettleDistance": "5", "DefensiveGarrisonCount": "4"} {
		if value, known := policy.Strategy.Scalar(key); !known || value != want {
			t.Fatalf("%s=%q %v want%s", key, value, known, want)
		}
	}
	barbarian, err := ComposeOriginalStrategicPolicy(context.Background(), program, "PERSONALITY_ZERO", strategicPolicyFacts())
	if err != nil || barbarian.Selection.Base != "STRATEGY_BARBARIAN" || len(barbarian.Selection.States) != 0 {
		t.Fatal("personality ordinal0 not source barbarian")
	}
	if _, err := ComposeOriginalStrategicPolicy(context.Background(), strategicPolicyProgram(t, true), "PERSONALITY_LEADER", strategicPolicyFacts()); err == nil {
		t.Fatal("missing selected overlay silently became database0")
	}
	if _, err := ComposeOriginalStrategicPolicy(context.Background(), program, "unknown", strategicPolicyFacts()); err == nil {
		t.Fatal("missing personality silently became database0")
	}
}
func selectedOriginalPolicyProgram(t *testing.T) *rules.OriginalAIProgram {
	t.Helper()
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("selected original-schema installation is opt-in, not independently authenticated")
	}
	refs, err := rules.LoadOriginalAIReferences(filepath.Join(root, "ctp2_data/default/gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := rules.LoadOriginalAI(filepath.Join(root, "ctp2_data/default/aidata"), refs)
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	if program.ContentHash() != "748534a8a5056043782e1795ddbd4ec55b86b590c5aebaab939aaf1d4e921142" {
		t.Fatal("unexpected selected installation cohort")
	}
	return program
}
func TestSelectedInstallationStrategicPolicyLiteralValues(t *testing.T) {
	program := selectedOriginalPolicyProgram(t)
	policy, err := ComposeOriginalStrategicPolicy(context.Background(), program, "PERSONALITY_STALIN", strategicPolicyFacts())
	if err != nil {
		t.Fatal(err)
	}
	if policy.PersonalityOrdinal != 2 || policy.Selection.Base != "STRATEGY_MILITARIST_DEFAULT" {
		t.Fatalf("selected native identity=%+v", policy)
	}
	// Source Stalin is aggressive, so the wide >50000 threat picks HIGH(3),
	// not VERY_HIGH(4). Compact expansion overrides the native default4 to5.
	for key, want := range map[string]string{"SciencePercent": "60", "DefensiveGarrisonCount": "3", "MinSettleDistance": "5"} {
		if value, known := policy.Strategy.Scalar(key); !known || value != want {
			t.Fatalf("selected %s=%q %v want%s", key, value, known, want)
		}
	}
	facts := strategicPolicyFacts()
	facts.Round = 75
	facts.AtWarCount = 1
	recent := true
	facts.RecentWarIncursion = &recent
	demand := retail.StrategicUnitDemand{BestAvailable: true, Desired: 1, Maximum: 2}
	facts.Offense = &demand
	facts.Defense = &demand
	facts.Ranged = &demand
	nukes, opponentNukes, island := int64(1), int64(76), int64(99)
	facts.OwnNuclearCount = &nukes
	facts.AverageSettledContinentSize = &island
	facts.Opponents = []retail.StrategicOpponent{{PlayerID: "enemy", Contact: true, NuclearCount: &opponentNukes}}
	full, err := ComposeOriginalStrategicPolicy(context.Background(), program, "PERSONALITY_STALIN", facts)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Selection.States) != 10 || !full.Selection.Incomplete {
		t.Fatal("full callback matrix/observed stockpile uncertainty lost")
	}
	goal, err := full.Strategy.GoalByID("GOAL_SEIGE")
	if err != nil || goal.Priority != 600000 {
		t.Fatalf("higher ATTACK priority did not override SEIGE: %+v %v", goal, err)
	}
	if value, known := full.Strategy.Scalar("DistanceModifierFactor"); !known || value != "-150" {
		t.Fatal("attack distance override missing")
	}
	fresh := strategicPolicyFacts()
	fresh.MaximumThreat = new(int64)
	again, err := ComposeOriginalStrategicPolicy(context.Background(), program, "PERSONALITY_STALIN", fresh)
	if err != nil {
		t.Fatal(err)
	}
	if value, known := again.Strategy.Scalar("DistanceModifierFactor"); !known || value != "-50" {
		t.Fatal("independent one-shot composition failed to start its explicitly fresh base (this is not NextStrategicState)")
	}
}

// SetExploration_NextSStateEvent changes both the priority and number of
// GOAL_EXPLORE executions. Check the effective record, not just the overlay ID.
func TestSelectedExplorationPersonalityChangesGoalBudget(t *testing.T) {
	program := selectedOriginalPolicyProgram(t)
	for _, tc := range []struct {
		personality string
		priority    int
		maxExec     float64
	}{
		{"PERSONALITY_CEASAR", 80000, 2}, // Medium -> FAR
		{"PERSONALITY_GHANDI", 35000, 5}, // Wide -> WIDE
	} {
		policy, err := ComposeOriginalStrategicPolicy(context.Background(), program, tc.personality, strategicPolicyFacts())
		if err != nil {
			t.Fatal(err)
		}
		goal, err := policy.Strategy.GoalByID("GOAL_EXPLORE")
		if err != nil || goal.Priority != tc.priority || goal.MaxExec != tc.maxExec {
			t.Fatalf("%s: explore goal %+v (%v), want priority %d, MaxExec %v", tc.personality, goal, err, tc.priority, tc.maxExec)
		}
	}
}
