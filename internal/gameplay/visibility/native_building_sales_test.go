package visibility

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeBuildingSaleActualSelectedInspectorProjectAndOrdinaryBody(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("select read-only installation")
	}
	directory := filepath.Join(root, "ctp2_data", "default", "gamedata")
	db, err := rules.LoadRetailRulesFromDirectory(directory)
	if err != nil {
		t.Fatal(err)
	}
	runtime := rules.ProjectRetailRuntime(db)
	runtime.NativeEconomy, err = rules.ImportNativeEconomicPipeline(directory, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if difficulty := runtime.DifficultyEffects(); difficulty != nil {
		difficulty.ControllerPolicy = rules.ControllerNeutralDifficultyV1
	}
	runtime.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	state := projectionStateWithRuntime(t, runtime)
	zero := 0
	state.Nations = []engine.Nation{{ID: "a", Gold: 100, GovernmentID: "GOVERNMENT_ANARCHY", Workday: &zero, Wages: &zero, Rations: &zero}, {ID: "b", GovernmentID: "GOVERNMENT_ANARCHY", Workday: &zero, Wages: &zero, Rations: &zero}}
	for n := range state.Tiles {
		state.Tiles[n].Terrain = "TERRAIN_PLAINS"
	}
	state.Cities[0].NativeEconomy = &engine.NativeCityEconomyState{Version: runtime.NativeEconomy.Version, OwnerID: "a", CityID: "city-a", RulesHash: state.Rules.ContentHash, CreatedTurn: 4, Turn: 4}
	state.Cities[0].Buildings = []engine.Building{{ID: "IMPROVE_CITY_WALLS", Upkeep: 2}}
	inspector, err := engine.NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := inspector.OwnNativeBuildingSales(context.Background(), "a", "city-a")
	if err != nil || quote == nil || len(quote.Options) != 1 {
		t.Fatal("actual owner sale", quote, err)
	}
	projection, err := ProjectContext(context.Background(), state, "a")
	if err != nil {
		t.Fatal(err)
	}
	var selected *ActionProjection
	for n := range projection.LegalActions {
		candidate := &projection.LegalActions[n]
		if candidate.Command == engine.CommandSellBuilding && candidate.TargetID == "IMPROVE_CITY_WALLS" {
			selected = candidate
		}
	}
	if selected == nil {
		t.Fatal("actual native sale missing from normal projection")
	}
	foreign, err := ProjectContext(context.Background(), state, "b")
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range foreign.LegalActions {
		if candidate.Command == engine.CommandSellBuilding && candidate.EntityID == "city-a" {
			t.Fatal("foreign owned sale disclosed")
		}
	}
	next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "visible-sale", ActorPlayerID: "a", Type: selected.Command, Payload: selected.Payload}, state.Rules, engine.Sources{Clock: topologyClock{}, IDs: &topologyIDs{}, RNG: topologyRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	if next.Nations[0].Gold != 100+quote.Options[0].Gold || len(next.Cities[0].Buildings) != 0 {
		t.Fatal("normal sale quote/body mismatch")
	}
	// Independent physical advertisements are NOT management authority. A
	// queued actor without the management profile must not gain city actions.
	runtime.ManagementTimingVersion = ""
	runtime.PhysicalQueueAdvertisementVersion = rules.OriginalPhysicalQueueAdvertisementVersion
	definitions, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = definitions, hash
	state.Cities[0].NativeEconomy.RulesHash = hash
	state.Phase.Mode = "simultaneous"
	queued, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "queue-sleep", ActorPlayerID: "a", Type: engine.CommandSleep, Payload: []byte(`{"unit_id":"scout"}`)}, state.Rules, engine.Sources{Clock: topologyClock{}, IDs: &topologyIDs{}, RNG: topologyRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	queuedProjection, err := ProjectContext(context.Background(), queued, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range queuedProjection.LegalActions {
		if candidate.Command == engine.CommandSellBuilding {
			t.Fatal("physical-only queued policy exposed unselected management action")
		}
	}
}

type nativeSaleTestReader struct {
	calls []string
	quote *engine.NativeBuildingSaleQuote
}

func (s *nativeSaleTestReader) OwnNativeBuildingSales(ctx context.Context, actor, city string) (*engine.NativeBuildingSaleQuote, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.calls = append(s.calls, actor+":"+city)
	return s.quote, nil
}
func TestNativeBuildingSaleAdvertisementsBindActualOwnedQuoteWithoutPriceOverride(t *testing.T) {
	p := Projection{ViewerPlayerID: "a", Revision: 3, Turn: 4, Rules: &RulesProjection{ContentHash: "pin"}, Cities: []CityProjection{{ID: "z", OwnerID: "a", Observed: 4}, {ID: "foreign", OwnerID: "b", Observed: 4}, {ID: "stale", OwnerID: "a", Observed: 3, Stale: true}}}
	source := &nativeSaleTestReader{quote: &engine.NativeBuildingSaleQuote{PlayerID: "a", CityID: "z", RulesHash: "pin", Revision: 3, Turn: 4, Options: []engine.NativeBuildingSaleOption{{BuildingID: "B", Gold: 10}}}}
	actions, err := nativeBuildingSaleActions(context.Background(), p, "a", source)
	if err != nil || len(actions) != 1 || len(source.calls) != 1 || source.calls[0] != "a:z" {
		t.Fatal("own current scope", actions, source.calls, err)
	}
	if actions[0].Command != engine.CommandSellBuilding || actions[0].EntityID != "z" || actions[0].TargetID != "B" {
		t.Fatal("ordinary source identity", actions)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(actions[0].Payload, &body); err != nil || len(body) != 2 || string(body["city_id"]) != `"z"` || string(body["building_id"]) != `"B"` {
		t.Fatal("caller price/authority in body", body, err)
	}
	source.quote.PlayerID = "b"
	if _, err := nativeBuildingSaleActions(context.Background(), p, "a", source); err == nil {
		t.Fatal("foreign quote rebound")
	}
	source.quote.PlayerID = "a"
	source.quote.Revision = 2
	if _, err := nativeBuildingSaleActions(context.Background(), p, "a", source); err == nil {
		t.Fatal("old quote rebound")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := nativeBuildingSaleActions(ctx, p, "a", source); err == nil {
		t.Fatal("cancellation lost")
	}
}

func TestNativeCitySaleValidationWithoutActions(t *testing.T) {
	quote := &engine.NativeBuildingSaleQuote{PlayerID: "a", CityID: "c", RulesHash: "pin", Options: []engine.NativeBuildingSaleOption{{BuildingID: "B"}, {BuildingID: "B"}}}
	for _, project := range []bool{false, true} {
		var actions []ActionProjection
		var dst *[]ActionProjection
		if project {
			dst = &actions
		}
		source := &nativeSaleTestReader{quote: quote}
		validate := func(ctx context.Context) error {
			return readNativeCitySaleOptions(ctx, dst, source, "a", "c", "pin", 0, 0)
		}
		if err := validate(context.Background()); err == nil || err.Error() != "invalid/duplicate building sale option" {
			t.Fatalf("project=%v: %v", project, err)
		}
		// Reader poll, first option, then duplicate: cancellation wins before
		// inspecting that option in either mode.
		ctx, cancel := context.WithCancel(context.Background())
		poll := &routePreviewMutationContext{Context: ctx, mutate: cancel}
		err := validate(poll)
		cancel()
		if err != context.Canceled || poll.calls != 3 {
			t.Fatalf("project=%v: polls=%d err=%v", project, poll.calls, err)
		}
	}
}

func TestNativeCitySaleValidationSkipsPayloadConstruction(t *testing.T) {
	source := &nativeSaleTestReader{quote: &engine.NativeBuildingSaleQuote{PlayerID: "a", CityID: "c", RulesHash: "pin", Options: []engine.NativeBuildingSaleOption{{BuildingID: "B"}, {BuildingID: "C"}, {BuildingID: "D"}}}}
	measure := func(project bool) float64 {
		return testing.AllocsPerRun(10, func() {
			source.calls = source.calls[:0]
			var dst *[]ActionProjection
			var actions []ActionProjection
			if project {
				dst = &actions
			}
			if err := readNativeCitySaleOptions(context.Background(), dst, source, "a", "c", "pin", 0, 0); err != nil {
				t.Fatal(err)
			}
		})
	}
	check, emit := measure(false), measure(true)
	if emit-check < float64(len(source.quote.Options)) {
		t.Fatalf("expected validation to avoid per-option payloads: validate=%v project=%v", check, emit)
	}
}
