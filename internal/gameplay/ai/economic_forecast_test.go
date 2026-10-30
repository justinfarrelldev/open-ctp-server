package ai

import (
	"bytes"
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type economicTestSource struct {
	inspector *engine.Inspector
	identity  ControllerIdentity
	calls     int
	change    func(*engine.OwnEconomicForecast)
}

func (s *economicTestSource) EconomicForecast(ctx context.Context, identity ControllerIdentity, req engine.OwnEconomicForecastRequest) (*engine.OwnEconomicForecast, error) {
	if identity != s.identity {
		panic("foreign economic query")
	}
	s.calls++
	quote, err := s.inspector.OwnEconomicForecast(ctx, req)
	if quote != nil && s.change != nil {
		s.change(quote)
	}
	return quote, err
}
func economicInputFixture(t *testing.T) (engine.State, ControllerInput, *economicTestSource) {
	t.Helper()
	state, _ := ownedGovernorBuildFixture(t)
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	runtime.PopulationVersion = rules.SharedPopulationVersion
	runtime.Movement.Terrains[0].Food = 4
	runtime.Movement.Terrains[0].Production = 2
	runtime.Movement.Terrains[0].Gold = 20
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	zero := 0
	for i := range state.Nations {
		if state.Nations[i].ID == "own" {
			state.Nations[i].Workday = &zero
			state.Nations[i].Wages = &zero
			state.Nations[i].Rations = &zero
			state.Nations[i].Gold = 100
		}
	}
	state.Cities[0].Population = 3
	state.Cities[0].Specialists = map[string]int{"POP_SLAVE": 1}
	state.Cities[0].WorkedTileIDs = []string{"w1", "w2", "w3"}
	state.Cities[0].StoredFood = 17
	state.Cities[0].StoredProduction = 11
	state.Units = nil
	state.Armies = nil
	for n, id := range []string{"w1", "w2", "w3"} {
		state.Tiles = append(state.Tiles, engine.Tile{ID: id, X: n + 1, Terrain: engine.TerrainPlains, Open: true, OwnerID: "own"})
	}
	in := ownedRallyPassInput(t, state)
	inspector, err := engine.NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	return state, in, &economicTestSource{inspector: inspector, identity: in.Identity()}
}

// Native TestSliderSettings resource gates fed by actual current shared rules,
// not supplied city economics. This deliberately does not certify native yields.
func TestOwnedEconomicForecastFeedsSourceSliderAssessment(t *testing.T) {
	_, input, source := economicInputFixture(t)
	result, err := AssessOwnedSliderEconomy(context.Background(), input, source, retail.SliderSetting{}, retail.SliderExpectations{}, retail.SliderEconomyPolicy{MinimumHappiness: 75, MaximumWagePercent: .15})
	if err != nil || result.Known || result.Version != engine.SharedEconomicForecastVersion || result.KnownTests != (retail.SliderTests{Production: true, Food: true, Happiness: true}) || result.Tests != result.KnownTests || result.Assessment != nil {
		t.Fatalf("literal fresh source gates: %+v %v", result, err)
	}
	if result.NetProduction != 8 {
		t.Fatalf("literal shared physical pipeline: %+v", result.Assessment)
	}
	// Delta+2 means expectation0 minus2 => actual Workday/Wages/Rations -2.
	// Workday production ceil(8*130/100)=11, wages3*2=6, food16-3=13.
	result, err = AssessOwnedSliderEconomy(context.Background(), input, source, retail.SliderSetting{Production: 2, Gold: 2, Food: 2}, retail.SliderExpectations{}, retail.SliderEconomyPolicy{MinimumHappiness: 75, MaximumWagePercent: .15})
	if err != nil || result.Known || result.NetProduction != 11 || result.Assessment != nil {
		t.Fatalf("source delta-to-actual conversion: %+v %v", result, err)
	}
	evaluator, err := OwnedSliderEvaluator(context.Background(), input, source, retail.SliderExpectations{}, retail.SliderEconomyPolicy{MinimumHappiness: 75, MaximumWagePercent: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = evaluator(context.Background(), retail.SliderSetting{}); err != ErrEconomicForecastUnavailable {
		t.Fatal("unknown cash entered source optimization", err)
	}
	if _, err = retail.OptimizeSliderSettings(context.Background(), retail.SliderSetting{}, retail.SliderExpectations{}, []retail.SliderPreference{{Production: true, Delta: 2}}, evaluator); err != ErrEconomicForecastUnavailable {
		t.Fatal("source search fabricated missing monetary test", err)
	}
}

func TestOwnedEconomicForecastRejectsStaleForeignCandidateAndMissingFacts(t *testing.T) {
	for _, change := range []func(*engine.OwnEconomicForecast){
		func(q *engine.OwnEconomicForecast) { q.CashAvailable = true }, func(q *engine.OwnEconomicForecast) { q.Request.Revision++ }, func(q *engine.OwnEconomicForecast) { q.Request.PlayerID = "enemy" }, func(q *engine.OwnEconomicForecast) { q.Request.RulesHash = "other" }, func(q *engine.OwnEconomicForecast) { q.Request.Social.Workday++ }, func(q *engine.OwnEconomicForecast) { q.Cities[0].ID = "enemy" }, func(q *engine.OwnEconomicForecast) { q.Cities = append(q.Cities, q.Cities[0]) },
	} {
		_, input, source := economicInputFixture(t)
		source.change = change
		if _, err := AssessOwnedSliderEconomy(context.Background(), input, source, retail.SliderSetting{}, retail.SliderExpectations{}, retail.SliderEconomyPolicy{}); err == nil {
			t.Fatal("substituted forecast accepted")
		}
	}
	state, input, source := economicInputFixture(t)
	for i := range state.Nations {
		if state.Nations[i].ID == "own" {
			state.Nations[i].Wages = nil
		}
	}
	source.inspector, _ = engine.NewInspector(state)
	result, err := AssessOwnedSliderEconomy(context.Background(), input, source, retail.SliderSetting{}, retail.SliderExpectations{}, retail.SliderEconomyPolicy{})
	if err != nil || result.Known {
		t.Fatal("missing current own wages became known", err)
	}
}

func TestOwnedPopulationSourceBenefitOrdinaryRejectAcceptCASAndRestart(t *testing.T) {
	state, input, source := economicInputFixture(t)
	ctx := context.Background()
	bounds := OwnedPopulationBounds{MinimumWorkers: 0, MaximumWorkers: 3, Entertainers: retail.EntertainerBounds{}, Available: [5]bool{true, true, true, true, true}}
	rule := retail.SpecialistRule{Fraction: .5, Percent: [5]float64{0, 1, 1, 1, 1}}
	before, _ := engine.CanonicalStateJSON(state)
	plan, err := PlanOwnedPopulation(ctx, input, source, "city", &bounds, rule)
	// Farmer1 loses terrain4 but adds3 => refused. Laborer1 loses terrain2
	// but adds3 => accepted. Slaves never enter discretionary specialist counts.
	if err != nil || !plan.Known || plan.Command == nil || plan.Assignment.Counts != (retail.SpecialistCounts{0, 0, 1, 0, 0}) || plan.Assignment.Workers != 1 {
		t.Fatalf("native category/strict benefit chronology %+v %v", plan, err)
	}
	after, _ := engine.CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("planning changed ordinary state/RNG")
	}
	work, err := engine.NewAIPlayerWork("own", state.Phase.Turn, 1, []byte(`{"phase":"governor","schema":"`+engine.AIControllerVersion+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "population", ActorPlayerID: "own", Type: plan.Command.Type, Payload: plan.Command.Payload, AI: &engine.AIWorkTransition{Next: work}}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("population"), RNG: noSettlementCheckpointRNG{}}
	rejected := command
	rejected.Payload = []byte(`{"city_id":"city","specialists":{"POP_SLAVE":0,"POP_LABORER":1}}`)
	if _, _, _, err := engine.Apply(state, rejected, state.Rules, sources); err == nil || len(state.AIControl.Players) != 0 {
		t.Fatal("rejected ordinary conservation committed work")
	}
	next, _, _, err := engine.Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
		t.Fatal("stale sequence/hash CAS accepted")
	}
	raw, _ := engine.CanonicalStateJSON(next)
	next, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next.RNG, state.RNG) || next.Cities[0].Specialists["POP_SLAVE"] != 1 || next.Cities[0].Specialists["POP_LABORER"] != 1 || next.Cities[0].StoredFood != 17 || next.Cities[0].StoredProduction != 11 || next.AIControl.Players[0].Sequence != 1 {
		t.Fatal("ordinary accepted physical assignment/restart/work not conserved")
	}
	fresh := ownedRallyPassInput(t, next)
	source.inspector, _ = engine.NewInspector(next)
	source.identity = fresh.Identity()
	same, err := PlanOwnedPopulation(ctx, fresh, source, "city", &bounds, rule)
	if err != nil || !same.Known || same.Command != nil {
		t.Fatal("actual accepted assignment repeated after restart", same, err)
	}
	// Header freshness rejects the old controller snapshot against current authority.
	if _, err := PlanOwnedPopulation(ctx, input, source, "city", &bounds, rule); err == nil {
		t.Fatal("old snapshot forecast accepted")
	}
}
