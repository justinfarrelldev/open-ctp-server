package rules

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Purpose: read-only admission/reconstruction against the explicitly selected
// client installation discovered during the rewrite. These literal byte hashes
// and values identify THAT cohort; they are not a vendor signature, proof of
// universal retail provenance or an independently executed AI decision oracle.
// Run explicitly with CTP_ORIGINAL_AI_INSTALLATION=/path/to/ctp2. Ordinary CI
// remains fileless unless the operator opts into this external installation.
func TestOriginalAISelectedInstallationCohort(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("set CTP_ORIGINAL_AI_INSTALLATION for read-only selected-installation acceptance")
	}
	references, err := LoadOriginalAIReferences(filepath.Join(root, "ctp2_data/default/gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := LoadOriginalAI(filepath.Join(root, "ctp2_data/default/aidata"), references)
	if err != nil {
		t.Fatal(err)
	}
	expected := []struct {
		name, hash string
		records    int
	}{
		{"UnitBuildLists.txt", "5e6c7d5f6b1ca1418702e52fdf33481863fe5d6781156fd34534bfd5f8dea2d9", 14},
		{"BuildingBuildLists.txt", "88538e427760867b6f18509ab88031e240aebc629406ba7979db4c021afd0ed6", 8},
		{"WonderBuildLists.txt", "b40d0aae3a6bc74bf5e36dedb54962769ab1949340d72a7fa07130c1a63586ee", 7},
		{"AdvanceLists.txt", "8f7817620a2f27270da692f643587f6dc4feed4222e5d6879ca86911cf2778f3", 7},
		{"ImprovementLists.txt", "467e6f7d74ce75224d1fa2ea8c2a08b81e73ac5cff046c26ed89f6eea0f1ce52", 4},
		{"BuildListSequences.txt", "2488658b3fcd0270ce08b6ed8213de69819fa80c32ee60cc1f7363c26ff800ad", 9},
		{"Goals.txt", "ca8be5d0574023d61d95c39557fb97596c0fbf7d6829f70384ac9efc8a660e47", 40},
		{"strategies.txt", "bd9bdac67d37692a8de04fa670f2a3081825d88d2230158a04f2c7e95cdcf0c0", 28},
		{"personalities.txt", "b6b0dbad46b5ea4cc9f027f41aae572fd6f5ede9d93b4ec3495d2d735ef3ab42", 10},
		{"diplomacyproposal.txt", "fff75f123fcad60088577e56ce32565322ebec54386f4cfad93e1d5e2f6642b0", 39},
		{"diplomacythreat.txt", "e4fbc6a184a8b117cd5e70f5af97caa94c18500b84e2c082b74eaf9639915188", 4},
		{"diplomacy.txt", "e1d72a94567b0154e2050ebcda0cb4ac867cbdbc344b2d92a53a2af4f9ac14ae", 3},
	}
	if len(catalog.Files) != len(expected) {
		t.Fatal("selected cohort file count differs")
	}
	total := 0
	for i, want := range expected {
		got := catalog.Files[i]
		if got.Name != want.name || got.SHA256 != want.hash || len(got.Records) != want.records {
			t.Fatalf("selected cohort identity differs: %s", got.Name)
		}
		total += len(got.Records)
	}
	if total != 173 {
		t.Fatalf("records=%d", total)
	}
	raw, hash, err := CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	if hash != "748534a8a5056043782e1795ddbd4ec55b86b590c5aebaab939aaf1d4e921142" {
		t.Fatalf("selected catalog hash=%s", hash)
	}
	reconstructed, err := DecodeOriginalAI(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	program, err := NewOriginalAIProgram(reconstructed)
	if err != nil {
		t.Fatal(err)
	}
	strategy, err := program.Strategy("STRATEGY_DEFAULT", nil)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"SciencePercent": "60", "PublicWorksPercent": "30", "ReadinessLevel": "2", "DistanceModifierFactor": "-50", "MinSettleDistance": "4", "MinSettleScore": "600"} {
		if got, ok := strategy.Scalar(key); !ok || got != want {
			t.Fatalf("cohort default %s=%q,%v want %q", key, got, ok, want)
		}
	}
	if got := strategy.Values("Government"); !reflect.DeepEqual(got, []string{"GOVERNMENT_TECHNOCRACY", "GOVERNMENT_CORPORATE_REPUBLIC", "GOVERNMENT_FASCISM", "GOVERNMENT_MONARCHY", "GOVERNMENT_TYRANNY"}) {
		t.Fatalf("government progression=%v", got)
	}
	goals, err := strategy.Goals()
	if err != nil || len(goals) != 40 {
		t.Fatalf("goals=%d %v", len(goals), err)
	}
	defend, err := strategy.GoalByID("GOAL_DEFEND")
	if err != nil {
		t.Fatal(err)
	}
	eval, execute, err := defend.Limits(3)
	if err != nil || defend.Priority != 557000 || eval != 6 || execute != 3 {
		t.Fatalf("defend budget=%+v %d %d %v", defend, eval, execute, err)
	}
	// Inherit+Merge must resolve every selected record, not merely DEFAULT.
	for _, file := range catalog.Files {
		for _, record := range file.Records {
			switch record.Kind {
			case "Strategy":
				if _, err := program.Strategy(record.ID, nil); err != nil {
					t.Fatal(err)
				}
			case "Diplomacy":
				if _, err := program.Diplomacy(record.ID); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
