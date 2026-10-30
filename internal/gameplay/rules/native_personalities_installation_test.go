package rules

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNativePersonalitiesSelectedInstallationLiteralMaleFemaleMappings(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("select explicit original-schema installation")
	}
	data := filepath.Join(root, "ctp2_data", "default", "gamedata")
	refs, err := LoadOriginalAIReferences(data)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := LoadOriginalAI(filepath.Join(root, "ctp2_data", "default", "aidata"), refs)
	if err != nil {
		t.Fatal(err)
	}
	program, err := NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(data, "civilisation.txt"))
	if err != nil {
		t.Fatal(err)
	}
	profile, err := ImportNativeCivilizationPersonalities(raw, program)
	if err != nil {
		t.Fatal(err)
	}
	if len(profile.Civilizations) != 42 {
		t.Fatalf("selected civilization record cohort changed: %d", len(profile.Civilizations))
	}
	// Literal released-data getters, not name/sex inference or alphabetical
	// personality assignment. Barbarian KAHN is the actual source record0.
	for _, tc := range []struct{ civ, gender, want string }{{"BARBARIAN", "male", "PERSONALITY_KAHN"}, {"GERMAN", "male", "PERSONALITY_STRANGELOVE"}, {"GERMAN", "female", "PERSONALITY_CEASAR"}, {"RUSSIAN", "male", "PERSONALITY_STALIN"}, {"RUSSIAN", "female", "PERSONALITY_STRANGELOVE"}} {
		actual, ok := profile.Personality(tc.civ, tc.gender)
		if !ok || actual != tc.want {
			t.Fatalf("source %+v actual=%s known=%v", tc, actual, ok)
		}
	}
}
