package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func originalAICommandFixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	gameDir := filepath.Join(root, "gamedata")
	aiDir := filepath.Join(root, "aidata")
	for _, dir := range []string{gameDir, aiDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	game := map[string]string{"Units.txt": "UNIT_ROOT {}", "buildings.txt": "IMPROVE_ROOT {}", "Wonder.txt": "WONDER_ROOT {}", "Advance.txt": "ADVANCE_ROOT {}", "tileimp.txt": "TILEIMP_ROOT {}", "govern.txt": "GOVERNMENT_ROOT {}", "Orders.txt": "ORDER_MOVE {}"}
	ai := map[string]string{"UnitBuildLists.txt": "UNIT_LIST_ROOT {}", "BuildingBuildLists.txt": "BUILDING_LIST_ROOT {}", "WonderBuildLists.txt": "WONDER_LIST_ROOT {}", "AdvanceLists.txt": "ADVANCE_LIST_ROOT {}", "ImprovementLists.txt": "IMPROVEMENT_LIST_ROOT {}", "BuildListSequences.txt": "SEQUENCE_ROOT {}", "Goals.txt": "GOAL_ROOT { Execute ORDER_MOVE }", "strategies.txt": "STRATEGY_ROOT { GoalElement { Goal GOAL_ROOT Priority 7000 MaxEval 25 MaxExec 12 } }", "personalities.txt": "PERSONALITY_ROOT {}", "diplomacyproposal.txt": "PROPOSAL_ROOT {}", "diplomacythreat.txt": "THREAT_ROOT {}", "diplomacy.txt": "DIPLOMACY_ROOT {}"}
	for name, body := range game {
		if err := os.WriteFile(filepath.Join(gameDir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range ai {
		if err := os.WriteFile(filepath.Join(aiDir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return gameDir, aiDir
}

// Purpose: explicit, deterministic, non-mutating admission tool. It must not
// change games/default imports or pretend schema compatibility proves retail
// asset authenticity. Expected output hashes the actual canonical catalog.
func TestImportAICatalogIdentityAndCanonicalExport(t *testing.T) {
	game, ai := originalAICommandFixture(t)
	args := []string{"--game-data-dir", game, "--ai-data-dir", ai}
	var stdout, stderr bytes.Buffer
	if code := run(args, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("identity exit=%d stderr=%s", code, stderr.String())
	}
	first := stdout.String()
	var identity struct {
		SchemaVersion string `json:"schema_version"`
		ContentHash   string `json:"content_hash"`
		Files         int    `json:"files"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &identity); err != nil {
		t.Fatal(err)
	}
	if identity.SchemaVersion != rules.OriginalAISchemaVersion || identity.Files != 12 || len(identity.ContentHash) != 64 {
		t.Fatalf("identity=%+v", identity)
	}
	stdout.Reset()
	if code := run(args, &stdout, &stderr); code != 0 || stdout.String() != first {
		t.Fatal("identity changes across imports")
	}
	stdout.Reset()
	if code := run(append(args, "--format", "catalog"), &stdout, &stderr); code != 0 {
		t.Fatalf("catalog exit=%d stderr=%s", code, stderr.String())
	}
	catalog, err := rules.DecodeOriginalAI(bytes.TrimSpace(stdout.Bytes()), identity.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	goals, err := catalog.StrategyGoals("STRATEGY_ROOT")
	if err != nil || len(goals) != 1 || goals[0].Priority != 7000 {
		t.Fatalf("imported goals=%+v %v", goals, err)
	}
	source, err := os.ReadFile(filepath.Join(ai, "Goals.txt"))
	if err != nil || string(source) != "GOAL_ROOT { Execute ORDER_MOVE }" {
		t.Fatal("source assets modified")
	}
}

func TestImportAICatalogRejectsImplicitOrInvalidInputs(t *testing.T) {
	// Purpose: fail closed on ambiguous invocation or source mismatch, with no
	// partial stdout that could accidentally be pinned as a valid AI catalog.
	game, ai := originalAICommandFixture(t)
	for _, tc := range []struct {
		name string
		args []string
		code int
	}{
		{"no-directories", nil, 2}, {"only-game", []string{"--game-data-dir", game}, 2}, {"only-ai", []string{"--ai-data-dir", ai}, 2},
		{"bad-format", []string{"--game-data-dir", game, "--ai-data-dir", ai, "--format", "xml"}, 2},
		{"unknown-flag", []string{"--guessed-dir", ai}, 2},
		{"positionals", []string{"--game-data-dir", game, "--ai-data-dir", ai, "extra"}, 2},
		{"missing-ai", []string{"--game-data-dir", game, "--ai-data-dir", filepath.Join(ai, "absent")}, 1},
		{"missing-game", []string{"--game-data-dir", filepath.Join(game, "absent"), "--ai-data-dir", ai}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if got := run(tc.args, &out, &errOut); got != tc.code || out.Len() != 0 || errOut.Len() == 0 {
				t.Fatalf("exit=%d out=%s err=%s", got, out.String(), errOut.String())
			}
		})
	}
	if err := os.WriteFile(filepath.Join(ai, "Goals.txt"), []byte("GOAL_ROOT { Execute ORDER_MOVE InVisionRangeBonus 200000 }"), 0644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if got := run([]string{"--game-data-dir", game, "--ai-data-dir", ai}, &out, &errOut); got != 1 || out.Len() != 0 || !strings.Contains(errOut.String(), "InVisionRangeBonus") {
		t.Fatalf("modified asset accepted: exit=%d out=%s err=%s", got, out.String(), errOut.String())
	}
}

type brokenOutput struct{}

func (brokenOutput) Write([]byte) (int, error) { return 0, errors.New("broken output") }
func TestImportAICatalogReportsOutputFailures(t *testing.T) {
	// Purpose: never report a successful import when canonical bytes or identity
	// could not be delivered to the caller.
	game, ai := originalAICommandFixture(t)
	for _, format := range []string{"identity", "catalog"} {
		var stderr bytes.Buffer
		if got := run([]string{"--game-data-dir", game, "--ai-data-dir", ai, "--format", format}, brokenOutput{}, &stderr); got != 1 || !strings.Contains(stderr.String(), "broken output") {
			t.Fatalf("exit=%d stderr=%s", got, stderr.String())
		}
	}
}
