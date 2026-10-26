package game

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/world"
	"testing"
)

func TestRetailStartupUsesVersionedMapSettings(t *testing.T) {
	t.Setenv(retailRulesModeEnv, "retail")
	t.Setenv(retailGameDataEnv, startingAdvanceGameDataRoot(t))
	g := &Game{ID: 1, Style: "sequential", RulesJSON: `["map-warm-cold:7","map-ocean-land:8"]`, ExclusionsJSON: `{}`, StartingSettlers: 1, StartingGold: 100}
	input, err := NormalizeWorldGenerationInput(g, []GamePlayer{{AccountID: 1}, {AccountID: 2}}, 777)
	if err != nil {
		t.Fatal(err)
	}
	if input.GeneratorVersion != world.RetailSettingsGeneratorVersion {
		t.Fatal("retail startup kept legacy synthetic dimensions")
	}
	pin, err := serverRuntimePinForSetupRules(g.RulesJSON)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _, err := world.GenerateWorld(input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := initialGameplayState(snapshot, "sequential", pin, []GamePlayer{{AccountID: 1, Country: "Greeks"}, {AccountID: 2, Country: "Romans"}}); err != nil {
		t.Fatalf("new terrain types cannot start retail game: %v", err)
	}
	for _, bad := range []string{`["map-warm-cold:11"]`, `["map-trade-goods:2","map-trade-goods:3"]`, `["map-typo:0"]`} {
		if _, err := serverRuntimePinForSetupRules(bad); err == nil {
			t.Fatalf("invalid slider accepted: %s", bad)
		}
	}
	t.Setenv(retailRulesModeEnv, "")
	if _, err := serverRuntimePinForSetupRules(g.RulesJSON); err == nil {
		t.Fatal("retail sliders silently ignored by synthetic mode")
	}
}
