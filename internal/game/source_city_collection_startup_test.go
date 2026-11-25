package game

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestRetailStartupPinsActualSourceCityCollectionForNewGames(t *testing.T) {
	t.Setenv(retailRulesModeEnv, "retail")
	t.Setenv(retailGameDataEnv, startingAdvanceGameDataRoot(t))
	pin, err := serverRuntimePinForSetupRules(`[]`)
	if err != nil {
		t.Fatal(err)
	}
	r, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	if r.CityTerritory == nil || r.CityTerritory.Collection == nil || r.CityTerritory.Collection.Version != rules.SourceCityCollectionVersion || len(r.CityTerritory.Collection.MaxWorkers) != len(r.CityTerritory.Sizes) {
		t.Fatal("playable new-game pin did not select actual collection", r.CityTerritory)
	}
	if r.NativeEconomy != nil || r.NativeSourceEventsVersion != "" {
		t.Fatal("source collection silently activated unfinished native event/economy history")
	}
}
