package service

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func nativeLockedSourceFixture(t *testing.T) (engine.State, *rules.OriginalAIProgram) {
	t.Helper()
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("select read-only source installation")
	}
	directory := filepath.Join(root, "ctp2_data/default/gamedata")
	db, err := rules.LoadRetailRulesWithOriginalOrders(directory)
	if err != nil {
		t.Fatal(err)
	}
	runtime := rules.ProjectRetailRuntime(db)
	runtime.RandomPolicy = ctp2rng.Version
	runtime.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	for i := range runtime.StartingAdvances.Difficulties {
		runtime.StartingAdvances.Difficulties[i].Effects.ControllerPolicy = rules.ControllerNeutralDifficultyV1
	}
	runtime.NativeEconomy, err = rules.ImportNativeEconomyV2(directory, runtime)
	if err != nil {
		t.Fatal(err)
	}
	runtime.ResearchOffers = &rules.RuntimeResearchOfferPolicy{Version: rules.OriginalResearchOfferVersion, MinimumChoices: *db.Constants.AdvanceChoicesMin}
	runtime.ResearchCommandsVersion = rules.OriginalResearchCommandsVersion
	runtime.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	refs, err := rules.LoadOriginalAIReferences(directory)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := rules.LoadOriginalAI(filepath.Join(root, "ctp2_data/default/aidata"), refs)
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	civilizations, err := os.ReadFile(filepath.Join(directory, "civilisation.txt"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativePersonalities, err = rules.ImportNativeCivilizationPersonalities(civilizations, program)
	if err != nil {
		t.Fatal(err)
	}
	source, hash, err := rules.CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativeController = &rules.RuntimeNativeController{Version: rules.NativeParticipantLifecycleVersion, Catalog: source, CatalogHash: hash, GovernmentOrder: []string{}}
	for _, government := range db.Governments {
		runtime.NativeController.GovernmentOrder = append(runtime.NativeController.GovernmentOrder, government.ID)
	}
	definitions, pin, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	rng := ctp2rng.New(123)
	state := engine.State{SchemaVersion: engine.StateSchemaV1, Rules: engine.RulesPin{Version: runtime.CompatibilityVersion, ContentHash: pin, Definitions: definitions}, Phase: engine.PhaseState{Mode: "hybrid", ModeVersion: "turn-policy-v1", Turn: 1}, AIControl: &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 771, RulesHash: pin, CatalogHash: hash}, RetailRNG: &rng, Tiles: []engine.Tile{{ID: "home", Terrain: "TERRAIN_PLAINS", Open: true}}}
	state.RNG = []engine.RNGDomainState{{Domain: engine.RNGDomainCombat}, {Domain: engine.RNGDomainSpecialAction}, {Domain: engine.RNGDomainAI}, {Domain: engine.RNGDomainRiot}}
	state, err = engine.ConstructNativeParticipant(context.Background(), state, engine.NativeParticipantSetup{PlayerID: "account-7", NationID: "nation-account-7", CivilizationID: "DUTCH", NativeIndex: 1, Controller: engine.ControllerAI, Gender: rules.NativeGenderMale})
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.InitializeNativeDiplomaticGenesis(&state, program); err != nil {
		t.Fatal(err)
	}
	return state, program
}
func nativeLockedInput(t *testing.T, state engine.State) ai.ControllerInput {
	t.Helper()
	projection, err := visibility.ProjectContext(context.Background(), state, "account-7")
	if err != nil {
		t.Fatal(err)
	}
	in := ai.ControllerInput{Projection: projection, GameID: 771, EventSequence: state.EventSequence, Version: state.AIControl.Version, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash}
	for _, work := range state.AIControl.Players {
		if work.PlayerID == "account-7" {
			copy := work
			copy.Data = append([]byte(nil), work.Data...)
			in.Work = &copy
		}
	}
	return in
}

// Actual source DUTCH male -> MEDICI -> ECONOMIC_DEFAULT PW30, versus actual
// Player::InitPlayer material tax20. Original strategy gives government Tyranny
// already selected at birth. The locked factory must admit PW30, never caller7.
func TestNativeLockedSourceFactoryRecomputesActualChoiceAndOverridesConfiguredVerifier(t *testing.T) {
	state, program := nativeLockedSourceFixture(t)
	in := nativeLockedInput(t, state)
	step, err := ai.PlanNativeParticipant(context.Background(), in, program)
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandSetPublicWorksRate || string(step.Command.Payload) != `{"public_works_percent":30}` {
		t.Fatal("actual selected source literal first body", step, err)
	}
	configured := engine.Sources{Clock: fixedClock{time.Unix(100, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{}}
	configured.PrepareNativeParticipantProgress = func(engine.State, engine.NativeParticipantProgressRequest) (*engine.NativeParticipantProgressAdmission, error) {
		t.Fatal("caller-configured source verifier survived locked override")
		return nil, nil
	}
	sources := nativeParticipantSources(context.Background(), state, configured)
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, IdempotencyKey: step.CommandID, ActorPlayerID: "account-7", Type: step.Command.Type, Payload: step.Command.Payload, AI: step.Work}
	before, _ := engine.CanonicalStateJSON(state)
	forged := command
	forged.Payload = []byte(`{"public_works_percent":7}`)
	if _, _, _, err := engine.Apply(state, forged, state.Rules, sources); err == nil {
		t.Fatal("ordinary legal caller rate substituted for source choice")
	}
	next, events, _, err := engine.Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	cursor, err := engine.OwnNativeParticipantCursor(next, "account-7")
	if err != nil || cursor.Phase != engine.NativeParticipantPhaseScience || cursor.Pending != nil || *next.Nations[0].PublicWorksPercent != 30 || events[0].Type == "command.queued" {
		t.Fatal("actual hybrid immediate source management/body phase", cursor, err)
	}
	after, _ := engine.CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("source factory mutated original canonical/RNG")
	}
	raw, err := engine.CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.RetailRNG.Calls != state.RetailRNG.Calls {
		t.Fatal("source policy acquired extra RNG authority")
	}
	nextInput := nativeLockedInput(t, loaded)
	nextStep, err := ai.PlanNativeParticipant(context.Background(), nextInput, program)
	if err != nil {
		t.Fatal(err)
	}
	if nextStep.Command != nil && nextStep.Command.Type == engine.CommandSetPublicWorksRate {
		t.Fatal("accepted source body repeated after restart")
	}
}
