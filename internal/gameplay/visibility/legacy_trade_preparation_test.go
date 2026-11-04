package visibility

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func legacyTradePreparationFixture(t testing.TB, count int) (engine.State, Projection) {
	t.Helper()
	runtime := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Constants: rules.RuntimeConstants{CaravanCoefPercent: 4}, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 1, Health: 1}, Units: []rules.RuntimeUnitDefinition{{ID: "UNIT_SETTLER", Domain: engine.DomainLand, Movement: 1, Health: 1}}, Production: []rules.RuntimeProduction{{ID: "UNIT_SETTLER", Kind: engine.ProductionUnit, Cost: 1}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state := fixtureState()
	state.Rules = engine.RulesPin{Version: rules.CTP2CompatibilityVersion, Definitions: raw, ContentHash: hash}
	state.Tiles = nil
	state.Cities = nil
	for n := 0; n < 9800; n++ {
		state.Tiles = append(state.Tiles, engine.Tile{ID: fmt.Sprint(n), X: n % 100, Y: n / 100})
	}
	p := Projection{Diplomacy: &DiplomacyProjection{TradeTransportPoints: int(^uint(0) >> 1)}}
	for n := 0; n < count; n++ {
		city := engine.City{ID: fmt.Sprint("city-", n), OwnerID: "a", TileID: state.Tiles[n*137].ID}
		state.Cities = append(state.Cities, city)
		p.Cities = append(p.Cities, CityProjection{ID: city.ID, OwnerID: city.OwnerID, TileID: city.TileID})
	}
	return state, p
}

func TestLegacyTradeActionsDoNotCloneRulesForEveryCityPair(t *testing.T) {
	state, p := legacyTradePreparationFixture(t, 8)
	without := p
	without.Diplomacy = nil
	expected := tradeRouteActions(state, without, "a")
	actual := tradeRouteActions(state, p, "a")
	if len(expected) != 56 || !reflect.DeepEqual(actual, expected) {
		t.Fatal("unlimited freight fixture must preserve all ordered actions", len(actual), len(expected))
	}
	baseline := testing.AllocsPerRun(3, func() { tradeRouteActions(state, without, "a") })
	quoted := testing.AllocsPerRun(3, func() { tradeRouteActions(state, p, "a") })
	t.Logf("quoted=%.0f unquoted=%.0f preparation-overhead=%.0f", quoted, baseline, quoted-baseline)
	// Same56 payloads; bounded preparation may allocate by referenced cities, not
	// clone whole compiled rules once for each of the56 ordered pairs.
	if overhead := quoted - baseline; overhead > 96 {
		t.Fatal("per-pair rules copies remain", quoted, baseline, overhead)
	}
}
