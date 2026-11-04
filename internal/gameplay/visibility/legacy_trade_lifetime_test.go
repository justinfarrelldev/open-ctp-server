package visibility

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestLegacyTradePreparationIsLazyAndFreshForSameRevision(t *testing.T) {
	state, p := legacyTradePreparationFixture(t, 4)
	prepared := prepareLegacyTrade(&state, p.Cities, 4, 0, 0)
	noDiplomacy := p
	noDiplomacy.Diplomacy = nil
	if !prepared.transportAllows(noDiplomacy, p.Cities[0], p.Cities[1]) || prepared.tiles != nil {
		t.Fatal("no-diplomacy path built unused tile preparation")
	}
	if prepared.cost(p.Cities[0], p.Cities[1]) == 0 || len(prepared.tiles) != 4 {
		t.Fatal("referenced geometry preparation missing")
	}
	for _, id := range []string{"8000", "9000"} {
		if _, retained := prepared.tiles[id]; retained {
			t.Fatal("retained an unrelated world identity")
		}
	}
	first := tradeRouteActions(state, p, "a")
	// Change actual pin at the SAME revision. No revision-only world/rule cache.
	runtime, known := runtimeRules(state)
	if !known {
		t.Fatal("missing runtime")
	}
	runtime.Constants.CaravanCoefPercent = 100
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = raw, hash
	p.Diplomacy.TradeTransportPoints = 8
	got, want := tradeRouteActions(state, p, "a"), frozenOriginalTradeRouteActions(state, p, "a")
	if !reflect.DeepEqual(got, want) || len(got) >= len(first) {
		t.Fatal("same-revision pin/capacity change reused stale facts", got, want)
	}
}
