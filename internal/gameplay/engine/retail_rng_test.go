package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"testing"
)

func TestRetailGatewayRejectsParallelDomainAdvance(t *testing.T) {
	before := []RNGDomainState{{Domain: RNGDomainSpecialAction, State: 2}, {Domain: RNGDomainCombat, State: 1}}
	after := []RNGDomainState{before[1], before[0]}
	if !sameLegacyRandomDomains(before, after) {
		t.Fatal("normalization changed the domain set")
	}
	after[0].State++
	if sameLegacyRandomDomains(before, after) {
		t.Fatal("parallel legacy draw would commit beside selected original RNG")
	}
}

func TestRetailRiotAndBarbarianRollsShareOriginalGenerator(t *testing.T) {
	state := runtimeStartedState(t)
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	if got := nextRiotRoll(&state); got != 4 {
		t.Fatalf("source first draw %%100=%d want 4", got)
	}
	if got := nextBarbarianRoll(&state, 1); got != 0 {
		t.Fatal("source modulo-one draw is not zero")
	}
	if got := nextBarbarianRoll(&state, 10000); got != 4876 {
		t.Fatalf("shared third draw=%d want 4876", got)
	}
	if state.RetailRNG.Calls != 3 {
		t.Fatal("draws used independent streams or skipped Next(1)")
	}
}

func TestNewRetailInitialResearchUsesOriginalDatabaseOrder(t *testing.T) {
	state, runtime := startingAdvanceFixture()
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	runtime.StartingAdvances.Difficulties[0].MaxHumanAdvances = 0
	for i := range runtime.Advances {
		runtime.Advances[i].SourceIndex = i + 2
	}
	runtime.Advances[3].SourceIndex = 1
	next, err := InitializeStartingAdvances(state, &runtime, nil)
	if err != nil {
		t.Fatal(err)
	}
	if nationForID(&next, "nation-a").ResearchTargetID != "research" {
		t.Fatal("initial target still uses alphabetic rather than database order")
	}
}

func TestLastBarbarianYearStopsBirthsButNotTheOriginalAnnualChanceDraw(t *testing.T) {
	state, runtime := barbarianFixture(t)
	state.Phase.Turn = runtime.Risk.LastTurn + 1
	runtime.Risk.BarbarianChanceBPS = 0
	if err := advanceBarbarians(&state, runtime); err != nil {
		t.Fatal(err)
	}
	if state.RetailRNG.Calls != 1 || len(state.Units) != 0 {
		t.Fatal("BeginYear must still consume its chance draw after AddBarbarians expires")
	}
}

func TestNativeCombatAndSpecialActionsAdvanceTheSameSavedStream(t *testing.T) {
	state := runtimeStartedState(t)
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	sources := fixtureSources()
	combat := combatRoll(&state, sources)
	// A nested accepted body owns a fresh root; the injected legacy provider
	// must not point at, or advance, the abandoned root's generator.
	child, err := copyNativeSourceCallbackState(state)
	if err != nil {
		t.Fatal(err)
	}
	special := specialActionRoll(&child, sources)
	if state.RetailRNG.Calls != 1 || child.RetailRNG.Calls != 2 {
		t.Fatal("the special draw did not belong to the current root")
	}
	state = child
	if combat != 543254104 || special != 552583698 || nextBarbarianRoll(&state, 10000) != 4876 {
		t.Fatal("native actions still use independent per-domain generators")
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if nextRiotRoll(&restored) != 46 {
		t.Fatal("shared original sequence changed after reload")
	}
}

func TestBarbarianSpawnPreservesSourceModuloOneDrawsAndOrder(t *testing.T) {
	state, runtime := barbarianFixture(t)
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	if added, err := addBarbarians(&state, fmtTile(6, 6), false, runtime); err != nil || !added {
		t.Fatal("source spawn failed")
	}
	if state.RetailRNG.Calls != 3 {
		t.Fatalf("source AddBarbarians must draw rank, count, direction: %d", state.RetailRNG.Calls)
	}
	if state.Units[0].TileID != fmtTile(6, 7) {
		t.Fatalf("source third draw selects SOUTH: %s", state.Units[0].TileID)
	}
}
