package engine

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func initialFiscalFixture(t *testing.T) (State, rules.RuntimeRules) {
	t.Helper()
	catalog, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	r, err := rules.CompileRuntime(catalog.CanonicalJSON, catalog.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	gov := func(id, advance string, science int) rules.RuntimeGovernmentDefinition {
		return rules.RuntimeGovernmentDefinition{ID: id, EnableAdvanceID: advance, Fiscal: &rules.RuntimeGovernmentFiscal{Version: rules.OriginalGovernmentFiscalVersion, MaxScienceRate: float64(science) / 100}, MaxSciencePercent: newNativeConstructorInt(science)}
	}
	if len(r.Advances) == 0 {
		t.Fatal("fixture needs a real declared discovery")
	}
	discovery := r.Advances[0].ID
	r.Governments = []rules.RuntimeGovernmentDefinition{gov("fallback", "", 0), gov("z-first", discovery, 73), gov("a-second", "", 42)}
	r.Governments[1].WorkdayExpectation = 2
	r.Governments[1].WagesExpectation = 1
	r.Governments[1].RationsExpectation = -1
	r.Governments[2].GoldPercent = 15
	r.Governments[2].PublicWorksBonus = 9
	r.PlayerFiscalInitialization = &rules.RuntimePlayerFiscalInitialization{Version: rules.PlayerFiscalInitializationVersion, GovernmentOrder: []string{"fallback", "z-first", "a-second"}, PublicWorksPercent: 37}
	r.StartingAdvances = nil
	state := task10State()
	state.Revision = 0
	state.EventSequence = 0
	state.Phase.Turn = 1
	state.Cities = nil
	state.Nations = []Nation{
		{ID: "nation-a", Gold: 100, PublicWorks: 5, Effects: []Effect{{ID: "other", Kind: EffectResearch, Value: 1}}},
		{ID: "nation-b", Gold: 90, PublicWorks: 8, Advances: []string{discovery}},
	}
	state.Players = []Player{{ID: "player-a", NationID: "nation-a", Controller: ControllerHuman, Lifecycle: PlayerActive}, {ID: "player-b", NationID: "nation-b", Controller: ControllerAI, Lifecycle: PlayerActive}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = RulesPin{Version: r.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	if _, err := rules.CompileRuntime(raw, hash); err != nil {
		t.Fatal("invalid fixture runtime", err)
	}
	if err := ValidateState(state); err != nil {
		t.Fatal("invalid fixture state", err)
	}
	return state, r
}
func TestInitialPlayerFiscalUsesEligibleSourceOrderAndPreservesBalances(t *testing.T) {
	s, _ := initialFiscalFixture(t)
	before := fiscalConstructionBytes(t, s)
	next, err := InitializePlayerFiscalState(s)
	if err != nil {
		t.Fatal(err)
	}
	for n, want := range []string{"a-second", "z-first"} {
		p := next.Nations[n]
		if p.GovernmentID != want || p.SciencePercent == nil || *p.SciencePercent != []int{42, 73}[n] || p.PublicWorksPercent == nil || *p.PublicWorksPercent != 37 {
			t.Fatal("not selected source-bound defaults", p)
		}
		if p.Gold != s.Nations[n].Gold || p.PublicWorks != s.Nations[n].PublicWorks {
			t.Fatal("fiscal initialization minted or spent funds", p)
		}
		if *p.Workday != 2 || *p.Wages != 1 || *p.Rations != -1 || p.Readiness != "war" {
			t.Fatal("initial government1 slider/readiness sequence changed", p)
		}
		if got := maxSciencePercentForNation(p); got != *p.SciencePercent {
			t.Fatalf("selected fiscal cap %d disagrees with ordinary clamp %d", *p.SciencePercent, got)
		}
	}
	if effects := next.Nations[0].Effects; !slices.Contains(effects, s.Nations[0].Effects[0]) || !slices.Contains(effects, Effect{ID: "government:a-second:gold", Kind: EffectYieldGoldPercent, Value: 15}) {
		t.Fatalf("selected and unrelated effects not preserved: %+v", effects)
	}
	after := fiscalConstructionBytes(t, s)
	if !reflect.DeepEqual(before, after) || !reflect.DeepEqual(s.RetailRNG, next.RetailRNG) || !reflect.DeepEqual(s.RNG, next.RNG) {
		t.Fatal("birth mutated input/RNG")
	}
	if _, err := InitializePlayerFiscalState(next); err == nil {
		t.Fatal("birth overwrote established player settings")
	}
}
func TestPlayerFiscalInitializationDoesNotBackfillUnselectedPin(t *testing.T) {
	state, runtime := initialFiscalFixture(t)
	runtime.PlayerFiscalInitialization = nil
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = raw, hash
	state.Revision = 1
	next, err := InitializePlayerFiscalState(state)
	if err != nil || !reflect.DeepEqual(next, state) {
		t.Fatal("unselected pin was changed or rejected", err)
	}
}

func fiscalConstructionBytes(t *testing.T, s State) []byte {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestInitialPlayerFiscalRequiresFreshUninitializedChoices(t *testing.T) {
	for name, mutate := range map[string]func(*State){
		"revision":     func(s *State) { s.Revision = 1 },
		"events":       func(s *State) { s.EventSequence = 1 },
		"turn":         func(s *State) { s.Phase.Turn = 2 },
		"city":         func(s *State) { s.Cities = []City{{ID: "home", OwnerID: "player-a", TileID: "a"}} },
		"science":      func(s *State) { s.Nations[1].SciencePercent = newNativeConstructorInt(0) },
		"public-works": func(s *State) { s.Nations[1].PublicWorksPercent = newNativeConstructorInt(0) },
		"government":   func(s *State) { s.Nations[1].GovernmentID = "a-second" },
		"government-effect": func(s *State) {
			s.Nations[1].Effects = []Effect{{ID: "government:choice:gold", Kind: EffectYieldGoldPercent, Value: 17}}
		},
		"foreign-cap-effect": func(s *State) {
			s.Nations[1].Effects = []Effect{{ID: "other:cap", Kind: EffectMaxSciencePercent, Value: 17}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := initialFiscalFixture(t)
			mutate(&s)
			before := fiscalConstructionBytes(t, s)
			if _, err := InitializePlayerFiscalState(s); err == nil {
				t.Fatal("invalid/repeated constructor accepted")
			}
			after := fiscalConstructionBytes(t, s)
			if !reflect.DeepEqual(before, after) {
				t.Fatal("rejected constructor changed input")
			}
		})
	}
}
