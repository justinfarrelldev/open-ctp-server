package engine

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"strings"
	"testing"
)

// Uses the existing genuine identity/genesis/physical constructor APIs. It does
// not stand in for the driver's separate participant-progress constructor.
func diplomaticSourceFrameFixture(t *testing.T, state State) State {
	return diplomaticSourceFrameConfiguredFixture(t, state, nil)
}
func diplomaticSourceFrameConfiguredFixture(t *testing.T, state State, configure func(*rules.RuntimeRules)) State {
	t.Helper()
	r, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, name := range rules.OriginalAIFilenames() {
		files[name] = []byte("ROOT {}")
	}
	var proposals strings.Builder
	for _, d := range rules.NativeDiplomaticTermDefinitions() {
		fmt.Fprintf(&proposals, "%s { Type %q", d.RecordID, strings.TrimPrefix(d.RecordID, "PROPOSAL_"))
		if d.Argument != "" {
			fmt.Fprintf(&proposals, " Arg1:%s", d.Argument)
		}
		proposals.WriteString(" }\n")
	}
	files["diplomacyproposal.txt"] = []byte(proposals.String())
	files["personalities.txt"] = []byte("P0 {} P1 { Trustworthiness:Lawful ThreatFollowThrough 0.5 } P2 { Trustworthiness:Chaotic ThreatFollowThrough 0.5 }")
	files["strategies.txt"] = []byte("STRATEGY_DEFAULT {} STRATEGY_BARBARIAN {} STRATEGY_DIPLOMATIC_DEFAULT {}")
	files["diplomacy.txt"] = []byte("DIPLOMACY_DEFAULT {} DIPLOMACY_MAKE_FRIEND {} DIPLOMACY_PROVOKE_WAR {}")
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	p, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	source, hash, err := rules.CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	r.NativePersonalities, err = rules.ImportNativeCivilizationPersonalities([]byte("CIV_FIXTURE {\n CIV_PERSONALITY_MALE P1\n CIV_PERSONALITY_FEMALE P2\n}"), p)
	if err != nil {
		t.Fatal(err)
	}
	r.NativeController = &rules.RuntimeNativeController{Version: rules.NativeParticipantLifecycleVersion, Catalog: source, CatalogHash: hash, GovernmentOrder: []string{"G0", "G1"}}
	r.Governments = []rules.RuntimeGovernmentDefinition{{ID: "G0", Fiscal: &rules.RuntimeGovernmentFiscal{Version: rules.OriginalGovernmentFiscalVersion, MaxScienceRate: .2}}, {ID: "G1", Fiscal: &rules.RuntimeGovernmentFiscal{Version: rules.OriginalGovernmentFiscalVersion, MaxScienceRate: .5}}}
	r.NativeEconomy = &rules.RuntimeNativeEconomy{Version: rules.NativeEconomyVersionV2, Geometry: rules.NativeEconomyGeometry, ModPolicy: rules.NativeEconomyDefaultMod, Constants: rules.NativeEconomyConstants{MaxAbsoluteGrowthRate: 2500}, Pops: []rules.NativeEconomyPop{{ID: "POP"}}, Sizes: []rules.NativeEconomyCitySize{{ID: "ZERO", MaxSurplusFood: 1, BaseMaxPop: 1}}, Governments: []rules.NativeEconomyGovernment{}, Buildings: []rules.NativeEconomyAsset{}, Wonders: []rules.NativeEconomyAsset{}}
	for _, id := range []string{"G0", "G1"} {
		values := map[string]float64{}
		for _, key := range rules.NativeEconomyGovernmentFields() {
			values[key] = 0
		}
		for _, key := range []string{"HomeDefeatDecay", "HomeDefeatCoef", "OverseasDefeatDecay", "OverseasDefeatCoef"} {
			values[key] = 0
		}
		r.NativeEconomy.Governments = append(r.NativeEconomy.Governments, rules.NativeEconomyGovernment{ID: id, Values: values})
	}
	production := []rules.RuntimeProduction{}
	for _, row := range r.Production {
		if row.Kind != "building" && row.Kind != "wonder" {
			production = append(production, row)
		}
	}
	r.Production = production
	r.StartAgeID, r.EndAgeID = "ONE", "ONE"
	r.Ages = []rules.RuntimeAgeDefinition{{ID: "ONE", Index: 0}}
	for n := range r.Advances {
		r.Advances[n].AgeID = "ONE"
		r.Advances[n].SourceIndex = n + 1
	}
	bands := make([]rules.DifficultyAIBand, 5)
	for n := range bands {
		bands[n] = rules.DifficultyAIBand{MinBehind: 1, MaxBehind: 1, MinAhead: 1, MaxAhead: 1}
	}
	r.StartingAdvances = &rules.RuntimeStartingAdvances{Version: rules.StartingAdvancePolicyVersion, DifficultyID: "medium", Difficulties: []rules.StartingAdvanceDifficulty{{ID: "medium", MaxHumanAdvances: 1, MaxAIAdvances: 1, Chances: []rules.StartingAdvanceChance{{AdvanceID: r.Advances[0].ID, HumanChance: 100, AIChance: 100}}, Effects: &rules.DifficultyEffects{ControllerPolicy: rules.ControllerNeutralDifficultyV1, MinBehind: .5, MaxBehind: 0, MinAhead: 1.5, MaxAhead: 2, Technology: bands, Production: append([]rules.DifficultyAIBand{}, bands...), Gold: append([]rules.DifficultyAIBand{}, bands...)}}}}
	minimum := 1
	r.Constants.AdvanceChoicesMin = &minimum
	r.ResearchOffers = &rules.RuntimeResearchOfferPolicy{Version: rules.OriginalResearchOfferVersion, MinimumChoices: 1}
	r.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	r.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	r.NativeTurnLifecycleVersion = rules.NativeTurnLifecycleVersion
	if configure != nil {
		configure(r)
	}
	raw, pin, err := rules.CanonicalRuntimeDefinitions(*r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = raw, pin
	state.AIControl.RulesHash, state.AIControl.CatalogHash = pin, hash
	state.NativeDiplomaticGenesis = nil
	state.NativePhysicalOrder = nil
	state.DiplomaticProtocol = nil
	state.Revision, state.EventSequence = 0, 0
	state.Diplomacy = nil
	state.Policy.Wars = nil
	units, cities, armies := state.Units, state.Cities, state.Armies
	state.Units, state.Cities, state.Armies = nil, nil, nil
	for n := range state.Nations {
		state.Nations[n].NativeIdentity = nil
		state.Nations[n].ResearchOffers = nil
		state.Nations[n].ResearchTargetID = ""
		state.Nations[n].GovernmentID = ""
	}
	for n, gender := range []string{rules.NativeGenderMale, rules.NativeGenderFemale} {
		if err := InitializeNativePlayerIdentity(&state, state.Players[n].ID, gender, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := InitializeNativeDiplomaticGenesis(&state, p); err != nil {
		t.Fatal(err)
	}
	state, err = InitializeDiplomaticProtocol(state, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativePhysicalOrder(&state); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeSourceTurn(&state); err != nil {
		t.Fatal(err)
	}
	state.Cities = cities
	for _, u := range units {
		u.ArmyID = ""
		state.Units = append(state.Units, u)
		if err := NativePhysicalUnitAppended(&state, u.ID); err != nil {
			t.Fatal(err)
		}
	}
	if len(armies) != 0 {
		t.Fatal("source frame fixture requires actual standalone births")
	}
	if err := ValidateState(state); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestDiplomaticSourceFrameCurrentAndProbeDenyScope(t *testing.T) {
	s, _ := diplomaticProtocolFixture(t)
	s.Units = []Unit{{ID: "mover", OwnerID: "player-a", TileID: s.Tiles[0].ID, Domain: DomainLand, Health: 10, MaxHealth: 10}}
	s = diplomaticSourceFrameFixture(t, s)
	frame, err := CurrentNativeSourceExecutionFrame(s)
	if err != nil {
		t.Fatal(err)
	}
	if frame.Stage() != NativeSourceStagePlayerBegin || frame.Actor() != "player-a" {
		t.Fatal(frame)
	}
	if err := ValidateNativeSourceExecutionFrame(s, frame, NativeSourceStagePhysicalResolution, "player-a"); err == nil {
		t.Fatal("birth grants physical scope")
	}
	runtime, _ := runtimeRulesForState(s)
	sources := fixtureSources()
	sources.context = context.Background()
	command := Command{SchemaVersion: CommandSchemaV1, ID: "real", ActorPlayerID: "player-a", Type: CommandSleep, Payload: []byte(`{"unit_id":"unit-a"}`)}
	if len(s.Units) > 0 {
		command.Payload = []byte(`{"unit_id":"` + s.Units[0].ID + `"}`)
	}
	actual, _, _, err := planningCommandTrial(s, command, runtime, sources)
	if err != nil {
		t.Fatal(err)
	}
	frame, err = CurrentNativeSourceExecutionFrame(actual)
	if err != nil {
		t.Fatal(err)
	}
	sources.nativePreflight = true
	probe, _, _, err := planningCommandTrial(actual, command, runtime, sources)
	if err != nil {
		t.Fatal(err)
	}
	clone, err := canonicalClone(probe)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CurrentNativeSourceExecutionFrame(clone); err == nil {
		t.Fatal("probe minted frame")
	}
	if err := ValidateNativeSourceExecutionFrame(clone, frame, NativeSourceStagePhysicalResolution, "player-a"); err == nil {
		t.Fatal("probe borrowed actual frame")
	}
	if _, err := CanonicalStateJSON(clone); err == nil {
		t.Fatal("probe persisted")
	}
	if _, err := GameplayStateJSON(clone); err == nil {
		t.Fatal("probe hashed")
	}
	if _, _, _, err := ApplyContext(context.Background(), clone, command, clone.Rules, fixtureSources()); err == nil {
		t.Fatal("normal apply laundered denial")
	}
}
