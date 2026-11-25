package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Import the actual ordinary catalog without coupling unrelated tests to a
// combat fixture's probability configuration or synthetic database fragments.
func installedOrdinaryRetailRules(t *testing.T) (*rules.RuntimeRules, RulesPin) {
	t.Helper()
	directory := filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "gamedata")
	if installation := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION"); installation != "" {
		directory = filepath.Join(installation, "ctp2_data", "default", "gamedata")
	}
	db, err := rules.LoadRetailRulesFromDirectory(directory)
	if err != nil {
		t.Fatal(err)
	}
	projected := rules.ProjectRetailRuntime(db)
	raw, hash, err := rules.CanonicalRuntimeDefinitions(projected)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := rules.CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	return &compiled, RulesPin{Version: projected.CompatibilityVersion, ContentHash: hash, Definitions: raw}
}
