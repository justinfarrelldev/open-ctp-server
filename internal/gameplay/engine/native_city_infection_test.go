package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"strings"
	"testing"
)

func nativeInfectionState(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	state, runtime := nativePhysicalWorldState(t, func(state *State, runtime *rules.RuntimeRules) {
		runtime.NativeEconomy.Infection = &rules.NativeEconomicInfection{Version: rules.NativeEconomicInfectionVersion, BioTurns: 5, NanoTurns: 5, BioUnhappiness: -5, BioSpreadChance: .3, NanoSpreadChance: .2, NanoBuildingKillPercentage: .3, PlagueKillPercentage: .2}
	})
	state.Cities = []City{{ID: "home", TypeID: "UNIT_CITY", OwnerID: "player-a", FounderID: "player-a", TileID: "a", Population: 3, Specialists: map[string]int{"POP_SLAVE": 1}}}
	for n := range state.Tiles {
		if state.Tiles[n].ID != "unowned-fourth" {
			state.Tiles[n].OwnerID = "player-a"
			state.Tiles[n].InfluenceCityID = "home"
		}
	}
	if err := initializeNativeCityEconomy(&state, "home", runtime); err != nil {
		t.Fatal(err)
	}
	return state, runtime
}

func TestNativeCityInfectionGenuineConstructorMinusOneAndBioProductionBeforeCrime(t *testing.T) {
	state, runtime := nativeInfectionState(t)
	infection := state.Cities[0].NativeEconomy.Infection
	if infection == nil || infection.Version != NativeCityInfectionVersion || infection.BioTurns != -1 || infection.NanoTurns != -1 || infection.BioBy != -1 || infection.NanoBy != -1 {
		t.Fatalf("actualsourceconstructor sentinel %+v", infection)
	}
	if err := ApplyNativeCityBioInfection(&state, "home", 2); err != nil {
		t.Fatal(err)
	}
	if infection.BioTurns != 5 || infection.BioBy != 2 || len(state.Cities[0].Effects) != 1 || state.Cities[0].Effects[0].NativeTimer == nil || state.Cities[0].Effects[0].NativeTimer.Remaining != 5 {
		t.Fatal("actualBioInfectcounter/timer wrong", infection, state.Cities[0].Effects)
	}
	inspector, err := newNativeEconomicInspector(state, runtime, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
	if err != nil || result == nil || !result.ProductionKnown || result.GrossProduction != 9 {
		t.Fatalf("sourceBio gross12-ceil(12*.2)=9 BEFOREcrime: %+v %v", result, err)
	}
	if infection.BioTurns != 5 || state.Cities[0].Effects[0].NativeTimer.Remaining != 5 {
		t.Fatal("queryconsumedcanonicalinfection/timer")
	}
}

func TestNativeCityMissingInfectionHistoryKeepsIndependentForecastFoodGrowthAndHappiness(t *testing.T) {
	state, _ := nativeInfectionState(t)
	state.Cities[0].NativeEconomy.Infection = nil
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	request := OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: "player-a", CityID: "home", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash}
	before, _ := CanonicalStateJSON(state)
	quote, err := inspector.OwnNativeEconomicForecast(context.Background(), request)
	if err != nil || quote == nil || len(quote.Cities) != 1 {
		t.Fatal("partialindependent source facts disappeared", quote, err)
	}
	city := quote.Cities[0]
	if city.NativeMetrics.GrossProduction != nil || city.NativeMetrics.Value != nil || quote.SourceSliderMoney != nil {
		t.Fatal("missinghistory becameknownProduction/value/money", city.NativeMetrics, quote.SourceSliderMoney)
	}
	if city.ProducedFood == 0 || city.NativeMetrics.GrowthRate == nil || city.NativeMetrics.Happiness == nil {
		t.Fatal("Punknown suppressedindependentfood/growth/happiness", city)
	}
	if err := AdvanceNativeEconomyPlayerYear(context.Background(), &state, "player-a"); err == nil {
		t.Fatal("ordinaryyear inventedmissingbiohistory")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("query/rejectedyear changedmissingrawhistory")
	}
}

func TestNativeCityInfectionActualProductionCertificationNotOldNumericCacheOrQuery(t *testing.T) {
	state, _ := nativeInfectionState(t)
	if state.Cities[0].NativeEconomy.ProductionKnown {
		t.Fatal("constructor certified production before actual callback")
	}
	if err := AdvanceNativeEconomyPlayerYear(context.Background(), &state, "player-a"); err != nil {
		t.Fatal(err)
	}
	cache := state.Cities[0].NativeEconomy
	if !cache.ProductionKnown || !cache.Evaluated || cache.GrossProduction != 12 {
		t.Fatal("real source prepass did not retain genuine production knownness", cache)
	}
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	metrics, err := inspector.OwnNativeCityMetrics(context.Background(), "home", "player-a")
	if err != nil || metrics == nil || metrics.GrossProduction == nil || *metrics.GrossProduction != 12 {
		t.Fatal("actual current source production lost", metrics, err)
	}
	state.Cities[0].NativeEconomy.ProductionKnown = false
	inspector, err = NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := CanonicalStateJSON(state)
	metrics, err = inspector.OwnNativeCityMetrics(context.Background(), "home", "player-a")
	if err != nil || metrics == nil || metrics.GrossProduction != nil || metrics.Value != nil || metrics.GrowthRate == nil || metrics.GrossGold == nil || metrics.Happiness == nil {
		t.Fatal("old computed numeric cache certified new source production", metrics, err)
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("current getter backfilled production marker")
	}
}

func TestNativeCityInfectionLossAfterLaborerBeforeCrimeAndActiveYearUnavailableAtomic(t *testing.T) {
	state, runtime := nativeInfectionState(t)
	state.Cities[0].NativeEconomy.Crime = .1
	if err := ApplyNativeCityBioInfection(&state, "home", 2); err != nil {
		t.Fatal(err)
	}
	inspector, err := newNativeEconomicInspector(state, runtime, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
	if err != nil || !result.ProductionKnown || result.GrossProduction != 9 || result.NetProduction != 8 {
		t.Fatal("bio12-ceil2.4=9 THEN crimeceil.9 =>8", result, err)
	}
	before, _ := CanonicalStateJSON(state)
	if err := AdvanceNativeEconomyPlayerYear(context.Background(), &state, "player-a"); err == nil {
		t.Fatal("active counter/spread callback unavailable was silently skipped")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("rejected active infection year published counters/income/RNG/timers")
	}
}

func TestNativeCityInfectionPrivateSourceAuthorsStrictBindingsCloneAndOwnershipReset(t *testing.T) {
	state, runtime := nativeInfectionState(t)
	if err := ApplyNativeCityBioInfection(&state, "home", 2); err != nil {
		t.Fatal(err)
	}
	clone := cloneStateForNormalization(state)
	clone.Cities[0].NativeEconomy.Infection.BioBy = 1
	if state.Cities[0].NativeEconomy.Infection.BioBy != 2 {
		t.Fatal("raw infection pointer aliased")
	}
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := inspector.OwnNativeEconomicForecast(context.Background(), OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: "player-a", CityID: "home", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(quote)
	for _, private := range []string{"bio_by", "nano_by", "bio_turns", "nano_turns"} {
		if bytes.Contains(raw, []byte(private)) {
			t.Fatal("canonical private infection metadata escaped owner numeric forecast", private)
		}
	}
	encoded, _ := json.Marshal(state.Cities[0].NativeEconomy.Infection)
	for _, bad := range []string{strings.Replace(string(encoded), `"bio_turns":5`, `"bio_turns":null`, 1), strings.Replace(string(encoded), `"nano_by":-1`, `"nano_by":-1,"nano_by":0`, 1), strings.Replace(string(encoded), `"bio_by":2`, `"bio_by":2147483648`, 1), strings.Replace(string(encoded), `"bio_turns":5,`, ``, 1)} {
		var p NativeCityInfection
		if json.Unmarshal([]byte(bad), &p) == nil {
			t.Fatal("ambiguous/null/overflow infection raw state admitted", bad)
		}
	}
	state.Cities[0].OwnerID = "player-b"
	transferNativeCityEconomy(&state, &state.Cities[0], runtime, false, "player-a")
	p := state.Cities[0].NativeEconomy.Infection
	if p.BioTurns != 0 || p.NanoTurns != 0 || p.BioBy != -1 || p.NanoBy != -1 || p.OwnerID != "player-b" || state.Cities[0].NativeEconomy.ProductionKnown {
		t.Fatal("real owner reset confused constructor -1 / old author / current production", p)
	}
}
