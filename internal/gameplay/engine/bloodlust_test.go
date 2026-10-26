package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestBloodlustDisablesGaiaWonderAvailabilityAndCountdown(t *testing.T) {
	state := runtimeStartedState(t)
	city := City{ID: "city", OwnerID: "player-a", TileID: "tile-a", Population: 2}
	runtime := &rules.RuntimeRules{Bloodlust: true, Production: []rules.RuntimeProduction{{ID: "gaia", Kind: ProductionWonder, Cost: 1, Effects: []rules.RuntimeStarterEffect{{ID: "start", Kind: EffectStartGaiaController, Value: 1}}}}, Gaia: rules.RuntimeGaia{BuildingID: "computer", WonderID: "gaia"}}
	item := ProductionItem{ID: "gaia", Kind: ProductionWonder, Cost: 1}
	if err := productionEligibility(state, "player-a", city, &item, runtime); err == nil {
		t.Fatal("Bloodlust allowed Gaia Controller construction contrary to wonderutil.cpp")
	}
	if _, ok := gaiaPrerequisites(runtime); ok {
		t.Fatal("Bloodlust permitted Gaia activation")
	}
	runtime.Bloodlust = false
	if err := productionEligibility(state, "player-a", city, &item, runtime); err != nil {
		t.Fatalf("normal game rejected Gaia wonder: %v", err)
	}
}
