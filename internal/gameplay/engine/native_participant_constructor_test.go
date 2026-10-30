package engine

import (
	"bytes"
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeParticipantConstructorFixture(t *testing.T) State {
	t.Helper()
	state, _ := nativeIdentityFixture(t)
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	input := rules.OriginalAIInput{Files: map[string][]byte{
		"UnitBuildLists.txt": []byte(`UNITS {}`), "BuildingBuildLists.txt": []byte(`BUILDINGS {}`), "WonderBuildLists.txt": []byte(`WONDERS {}`), "AdvanceLists.txt": []byte(`ADVANCES {}`), "ImprovementLists.txt": []byte(`IMPROVEMENTS {}`), "BuildListSequences.txt": []byte(`SEQUENCE {}`), "Goals.txt": []byte(`GOAL {}`), "strategies.txt": []byte(`STRATEGY {}`), "personalities.txt": []byte(`MALE { Discovery:Scientist } FEMALE { Discovery:Diplomatic }`), "diplomacyproposal.txt": []byte(`PROPOSAL {}`), "diplomacythreat.txt": []byte(`THREAT {}`), "diplomacy.txt": []byte(`DIPLOMACY {}`),
	}}
	catalog, err := rules.CompileOriginalAI(input)
	if err != nil {
		t.Fatal(err)
	}
	source, catalogHash, err := rules.CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativeController = &rules.RuntimeNativeController{Version: rules.NativeConstructorVersion, Catalog: source, CatalogHash: catalogHash, GovernmentOrder: []string{"Z_ANARCHY", "B_TYRANNY", "A_REPUBLIC"}}
	runtime.RandomPolicy = ctp2rng.Version
	runtime.StartAgeID, runtime.EndAgeID = "ONE", "ONE"
	runtime.Ages = []rules.RuntimeAgeDefinition{{ID: "ONE", Index: 0}}
	runtime.Advances = []rules.RuntimeAdvanceDefinition{{ID: "A", SourceIndex: 1, AgeID: "ONE", Cost: 1}, {ID: "B", SourceIndex: 2, AgeID: "ONE", Cost: 1}, {ID: "C", SourceIndex: 3, AgeID: "ONE", Cost: 1}, {ID: "D", SourceIndex: 4, AgeID: "ONE", Cost: 1}}
	runtime.StartingAdvances = &rules.RuntimeStartingAdvances{Version: rules.StartingAdvancePolicyVersion, DifficultyID: "medium", Difficulties: []rules.StartingAdvanceDifficulty{{ID: "medium", MaxHumanAdvances: 2, MaxAIAdvances: 2, Chances: []rules.StartingAdvanceChance{{AdvanceID: "A", HumanChance: 100, AIChance: 100}, {AdvanceID: "B", HumanChance: 0, AIChance: 0}, {AdvanceID: "C", HumanChance: 50, AIChance: 50}}}}}
	bands := make([]rules.DifficultyAIBand, 5)
	for i := range bands {
		bands[i] = rules.DifficultyAIBand{MinBehind: 1, MaxBehind: 1, MinAhead: 1, MaxAhead: 1}
	}
	runtime.StartingAdvances.Difficulties[0].Effects = &rules.DifficultyEffects{ControllerPolicy: rules.ControllerNeutralDifficultyV1, StartingGold: 75, MinBehind: .5, MaxBehind: 0, MinAhead: 1.5, MaxAhead: 2, Technology: bands, Production: append([]rules.DifficultyAIBand(nil), bands...), Gold: append([]rules.DifficultyAIBand(nil), bands...)}
	minimum := 1
	runtime.Constants.AdvanceChoicesMin = &minimum
	runtime.ResearchOffers = &rules.RuntimeResearchOfferPolicy{Version: rules.OriginalResearchOfferVersion, MinimumChoices: minimum}
	runtime.Governments = []rules.RuntimeGovernmentDefinition{{ID: "Z_ANARCHY", Fiscal: &rules.RuntimeGovernmentFiscal{Version: rules.OriginalGovernmentFiscalVersion, MaxScienceRate: .2}}, {ID: "B_TYRANNY", Fiscal: &rules.RuntimeGovernmentFiscal{Version: rules.OriginalGovernmentFiscalVersion, MaxScienceRate: .5}, EnableAdvanceID: "A", WorkdayExpectation: 1, WagesExpectation: -1}, {ID: "A_REPUBLIC", Fiscal: &rules.RuntimeGovernmentFiscal{Version: rules.OriginalGovernmentFiscalVersion, MaxScienceRate: .7}, EnableAdvanceID: "A"}}
	// Complete small SOURCE fixture, not inferred raw history or a v1 migration.
	runtime.NativeEconomy = &rules.RuntimeNativeEconomy{Version: rules.NativeEconomyVersionV2, Geometry: rules.NativeEconomyGeometry, ModPolicy: rules.NativeEconomyDefaultMod, Constants: rules.NativeEconomyConstants{BaseWorkday: 1, MaxAbsoluteGrowthRate: 2500}, Pops: []rules.NativeEconomyPop{{ID: "POP"}}, Sizes: []rules.NativeEconomyCitySize{{ID: "ZERO", MaxSurplusFood: 1, BaseMaxPop: 1}}, Governments: []rules.NativeEconomyGovernment{}, Buildings: []rules.NativeEconomyAsset{}, Wonders: []rules.NativeEconomyAsset{}}
	for _, id := range runtime.NativeController.GovernmentOrder {
		values := map[string]float64{}
		for _, key := range rules.NativeEconomyGovernmentFields() {
			values[key] = 0
		}
		for _, key := range []string{"HomeDefeatDecay", "HomeDefeatCoef", "OverseasDefeatDecay", "OverseasDefeatCoef"} {
			values[key] = 0
		}
		runtime.NativeEconomy.Governments = append(runtime.NativeEconomy.Governments, rules.NativeEconomyGovernment{ID: id, Values: values})
	}
	filtered := []rules.RuntimeProduction{}
	for _, row := range runtime.Production {
		if row.Kind != "building" && row.Kind != "wonder" {
			filtered = append(filtered, row)
		}
	}
	runtime.Production = filtered
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rules.CompileRuntime(raw, hash); err != nil {
		t.Fatal(err)
	}
	state.Rules = RulesPin{Version: runtime.CompatibilityVersion, Definitions: raw, ContentHash: hash}
	state.AIControl.RulesHash, state.AIControl.CatalogHash = hash, catalogHash
	state.AIControl.Players = nil
	state.Players, state.Nations, state.Cities, state.Units = nil, nil, nil, nil
	state.Phase.ActivePlayerOrder = nil
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	return state
}

func TestNativeParticipantConstructorSourceInterleavesResearchThenGenderForEachActor(t *testing.T) {
	state := nativeParticipantConstructorFixture(t)
	before := *state.RetailRNG
	for index, controller := range []string{ControllerHuman, ControllerAI} {
		actor := []string{"human", "robot"}[index]
		next, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: actor, NationID: "nation-" + actor, CivilizationID: "CIV", NativeIndex: index + 1, Controller: controller})
		if err != nil {
			t.Fatal(err)
		}
		state = next
	}
	// RandGen.cpp seed123: 543254104,552583698,347644876,520752946,
	// 93023196,563682743,258930849,36957683,965762996. InitPlayer grants A;
	// actor1 chance0/50 fail, research removes C then B, THEN gender male.
	// actor2 chance0 fails/chance50 grants C, research removes D, THEN male.
	if state.RetailRNG.Calls != 9 || before.Calls != 0 {
		t.Fatal("per-actor source draw chronology", state.RetailRNG.Calls)
	}
	for index, want := range []string{"D", "B"} {
		n := state.Nations[index]
		if n.ResearchTargetID != want || n.ResearchOffers == nil || *n.ResearchOffers.LastAdvanceID != []string{"A", "C"}[index] || n.NativeIdentity == nil || n.NativeIdentity.Gender != rules.NativeGenderMale || n.NativeIdentity.NativeIndex != index+1 {
			t.Fatalf("actor%d source research/gender: %+v", index, n)
		}
		if n.GovernmentID != "B_TYRANNY" || *n.SciencePercent != 50 || *n.PublicWorksPercent != 20 || *n.Workday != 1 || *n.Wages != -1 || *n.Rations != 0 || n.Readiness != "war" || n.Gold != 75 || n.PublicWorks != 0 || n.NativeEconomy == nil || n.NativeEconomy.Evaluated {
			t.Fatalf("actual source constructor baseline: %+v", n)
		}
	}
	if state.Revision != 0 || state.EventSequence != 0 || len(state.Notifications) != 0 || len(state.AIControl.Players) != 0 {
		t.Fatal("constructor fabricated ordinary actions/history/private work")
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	repeated, _ := CanonicalStateJSON(restored)
	if !bytes.Equal(raw, repeated) {
		t.Fatal("constructor baseline changed on restart")
	}
}

func TestNativeParticipantConstructorSourceZeroExplicitMaleBeforeEmpireDraws(t *testing.T) {
	state := nativeParticipantConstructorFixture(t)
	state.Barbarians = &BarbarianState{PlayerID: "real-managed-neutral"}
	var err error
	state, err = ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "real-managed-neutral", NationID: "nation-barbarian", CivilizationID: "BARBARIAN", NativeIndex: 0, Controller: ControllerAI, Gender: rules.NativeGenderMale})
	if err != nil {
		t.Fatal(err)
	}
	if state.RetailRNG.Calls != 4 || state.Nations[0].ResearchTargetID != "D" || state.Nations[0].NativeIdentity.NativeIndex != 0 {
		t.Fatal("source0 missing InitPlayer draws or invented random-gender draw")
	}
	for index, actor := range []string{"human", "robot"} {
		controller := ControllerHuman
		if index == 1 {
			controller = ControllerAI
		}
		state, err = ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: actor, NationID: "nation-" + actor, CivilizationID: "CIV", NativeIndex: index + 1, Controller: controller})
		if err != nil {
			t.Fatal(err)
		}
		if state.Nations[index+1].NativeIdentity.Gender != rules.NativeGenderFemale || state.Nations[index+1].ResearchTargetID != "B" {
			t.Fatal("source0 chronology did not reach actual empire constructor", state.Nations[index+1])
		}
	}
	if state.RetailRNG.Calls != 12 {
		t.Fatal("source0/each empire draws not interleaved", state.RetailRNG.Calls)
	}
}

func TestNativeParticipantConstructorExplicitGenderAndFailuresDoNotConsumeOrPublish(t *testing.T) {
	state := nativeParticipantConstructorFixture(t)
	setup := NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman, Gender: rules.NativeGenderFemale}
	next, err := ConstructNativeParticipant(context.Background(), state, setup)
	if err != nil {
		t.Fatal(err)
	}
	if next.RetailRNG.Calls != 4 || next.Nations[0].NativeIdentity.Gender != rules.NativeGenderFemale || state.RetailRNG.Calls != 0 || len(state.Players) != 0 {
		t.Fatal("explicit source gender consumed draw or input mutated")
	}
	for _, kind := range []string{"old-frontier", "bad-gender", "bad-civ", "reused-actor", "canceled"} {
		candidate := next
		proposed := setup
		proposed.PlayerID = "new"
		proposed.NationID = "nation-new"
		proposed.NativeIndex = 2
		ctx := context.Background()
		switch kind {
		case "old-frontier":
			candidate.Revision = 1
		case "bad-gender":
			proposed.Gender = "unknown"
		case "bad-civ":
			proposed.CivilizationID = "missing"
		case "reused-actor":
			proposed = setup
		case "canceled":
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			cancel()
		}
		before, _ := CanonicalStateJSON(candidate)
		if _, err := ConstructNativeParticipant(ctx, candidate, proposed); err == nil {
			t.Fatal("invalid actual birth accepted", kind)
		}
		after, _ := CanonicalStateJSON(candidate)
		if !bytes.Equal(before, after) {
			t.Fatal("rejected birth changed state/RNG", kind)
		}
	}
}
