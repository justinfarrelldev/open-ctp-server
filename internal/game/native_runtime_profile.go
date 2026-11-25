package game

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const (
	nativeProductionProfileEnv      = "OPEN_CTP_NATIVE_PROFILE"
	nativeProductionProfileSourceV1 = "source-v1"
)

// Only the server's retail root selects this new-game profile. It pins source
// policy, not successful execution of every AI family: unsupported histories and
// callbacks remain unavailable. Existing pins and the default are never upgraded.
func nativeProductionRuntimePin(directory string, options []string) (engine.RulesPin, error) {
	db, err := rules.LoadRetailRulesWithOriginalOrders(directory)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime := rules.ProjectNativeRetailRuntime(db)
	runtime.PlayerFiscalInitialization, err = rules.ProjectPlayerFiscalInitialization(db)
	if err != nil {
		return engine.RulesPin{}, err
	}
	if err := configureRetailStartingAdvances(&runtime, options); err != nil {
		return engine.RulesPin{}, err
	}
	if err := configureRetailGameSettings(&runtime, options); err != nil {
		return engine.RulesPin{}, err
	}
	for i := range runtime.StartingAdvances.Difficulties {
		difficulty := &runtime.StartingAdvances.Difficulties[i]
		if difficulty.Effects == nil {
			return engine.RulesPin{}, fmt.Errorf("native profile requires gameplay DiffDB record %q", difficulty.ID)
		}
		difficulty.Effects.ControllerPolicy = rules.ControllerNeutralDifficultyV1
	}
	if db.Constants.AdvanceChoicesMin == nil {
		return engine.RulesPin{}, fmt.Errorf("native profile requires source research offer minimum")
	}
	runtime.ResearchOffers = &rules.RuntimeResearchOfferPolicy{Version: rules.OriginalResearchOfferVersion, MinimumChoices: *db.Constants.AdvanceChoicesMin}
	runtime.ResearchCommandsVersion = rules.OriginalResearchCommandsVersion
	runtime.ResearchStopsVersion = rules.OriginalResearchStopsVersion
	runtime.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	refs, err := rules.LoadOriginalAIReferences(directory)
	if err != nil {
		return engine.RulesPin{}, err
	}
	catalog, err := rules.LoadOriginalAI(filepath.Join(directory, "..", "aidata"), refs)
	if err != nil {
		return engine.RulesPin{}, err
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		return engine.RulesPin{}, err
	}
	read := func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(directory, name)) }
	featSource, err := read("feat.txt")
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeBuildingProduction, err = rules.CompileNativeBuildingProduction(featSource)
	if err != nil {
		return engine.RulesPin{}, err
	}
	civilizations, err := read("civilisation.txt")
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativePersonalities, err = rules.ImportNativeCivilizationPersonalities(civilizations, program)
	if err != nil {
		return engine.RulesPin{}, err
	}
	source, hash, err := rules.CanonicalOriginalAI(catalog)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeController = &rules.RuntimeNativeController{Version: rules.NativeParticipantLifecycleVersion, Catalog: source, CatalogHash: hash, GovernmentOrder: []string{}}
	for _, government := range db.Governments {
		runtime.NativeController.GovernmentOrder = append(runtime.NativeController.GovernmentOrder, government.ID)
	}
	runtime.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	runtime.NativeArmyRosterVersion = rules.NativeArmyRosterVersion
	runtime.NativePhysicalQueueVersion = rules.NativePhysicalQueueVersion
	runtime.NativeTransitVersion = rules.NativeTransitVersion
	runtime.NativeTurnLifecycleVersion = rules.NativeTurnLifecycleVersion
	runtime.NativeActorEventsVersion = rules.NativeActorEventsVersion
	runtime.NativeSourceEventsVersion = rules.NativeSourceEventsVersion
	runtime.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion
	runtime.NativeAdvanceKnowledgeVersion = rules.NativeAdvanceKnowledgeVersion
	runtime.NativeTerrainWorkVersion = rules.NativeTerrainWorkVersion
	runtime.NativePlayerContactsVersion = rules.NativePlayerContactsVersion
	runtime.NativeStrategicCityMetricsVersion = rules.NativeStrategicCityMetricsVersion
	runtime.NativeCellObjectsVersion = rules.NativeCellObjectsVersion
	runtime.FoundingHistoryVersion = rules.OriginalFoundingHistoryVersion
	runtime.NativeUnitMovementVersion = rules.NativeUnitMovementVersion
	runtime.NativeUnitHealthVersion = rules.NativeUnitHealthVersion
	runtime.NativeUnitResetVersion = rules.NativeUnitResetVersion
	runtime.DiplomaticCommandsVersion = rules.OriginalDiplomaticCommandsVersion
	runtime.NativeDiplomaticParticipantVersion = rules.NativeDiplomaticParticipantVersion
	runtime.NativeDiplomaticTermsVersion = rules.NativeDiplomaticTermsVersion
	runtime.NativeInitialCompoundVersion = rules.NativeInitialCompoundVersion
	runtime.NativeMapSharingVersion = rules.NativeMapSharingVersion
	runtime.NativeFairMotivationsVersion = rules.NativeFairMotivationsVersion
	runtime.NativeHumanDiplomaticDeferralVersion = rules.NativeHumanDiplomaticDeferralVersion
	runtime.NativeRobotDiplomaticDeferralVersion = rules.NativeRobotDiplomaticDeferralVersion
	runtime.NativeKnownDiplomaticStatesVersion = rules.NativeKnownDiplomaticStatesVersion
	runtime.NativeColdwarHistoryVersion = rules.NativeColdwarHistoryVersion
	runtime.NativeEconomy, err = rules.ImportNativeEconomicPipeline(directory, runtime)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeEconomy.GoldStatsVersion = rules.NativeGoldStatsVersion
	runtime.NativeEconomy.SocialPolicyVersion = rules.NativeSocialPolicyVersion
	constants, err := read("Const.txt")
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeDifficultyPolicy, err = rules.CompileNativeDifficultyPolicy(constants)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.ProductionQueuePolicy, err = rules.CompileProductionQueuePolicy(constants)
	if err != nil {
		return engine.RulesPin{}, err
	}
	if runtime.ProductionQueuePolicy == nil {
		return engine.RulesPin{}, fmt.Errorf("native profile requires source production queue penalty")
	}
	runtime.PositionDefense, err = rules.CompilePositionDefense(constants)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.CellCombatAftermath, err = rules.CompileCellCombatAftermath(constants)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeEconomy.PlayerHappiness, err = rules.CompileNativePlayerHappiness(constants)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeTurnConstants, err = rules.CompileNativeTurnConstants(constants)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeEconomy.Revolt, err = rules.CompileNativeRevoltConstants(constants)
	if err != nil {
		return engine.RulesPin{}, err
	}
	goods, err := read("goods.txt")
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeGoods, err = rules.CompileNativeGoods(goods, constants)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeGovernmentTransitions, err = rules.CompileNativeGovernmentTransitions(constants)
	if err != nil {
		return engine.RulesPin{}, err
	}
	endgame, err := read("EndGameObjects.txt")
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeWorldUnion, err = rules.CompileNativeWorldUnion(endgame)
	if err != nil {
		return engine.RulesPin{}, err
	}
	improvementsSource, err := read("tileimp.txt")
	if err != nil {
		return engine.RulesPin{}, err
	}
	improvements, err := rules.ParseRetailRawRecords("tileimp.txt", improvementsSource, rules.RetailCatalog{Kind: "terrain_improvement", Prefixes: []string{"TILEIMP_"}})
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativePublicWorks, err = rules.ImportNativePublicWorks(improvements)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeReadiness, err = rules.ImportNativeReadiness(directory, runtime)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeReadiness.Version = rules.NativeReadinessAllCitiesVersion
	runtime.NativeReadiness.Material, err = rules.ImportNativeReadinessMaterial(directory, runtime)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeTradeRoutes, err = rules.ImportNativeTradeRoutes(directory)
	if err != nil {
		return engine.RulesPin{}, err
	}
	// Select the existing RECT governor quote, separate from execution A*.
	runtime.NativeTradeRoutes.GovernorDistanceVersion = rules.NativeTradeGovernorDistanceVersion
	runtime.NativeTradeRoutes.Lifecycle, err = rules.ImportNativeTradeLifecycle(directory)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeUnitLifecyclePollution, err = rules.ImportNativeUnitLifecyclePollution(directory, runtime)
	if err != nil {
		return engine.RulesPin{}, err
	}
	unitsSource, err := read("Units.txt")
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime.NativeUnitVision, err = rules.CompileNativeUnitVision(unitsSource)
	if err != nil {
		return engine.RulesPin{}, err
	}
	if err := bindNativeProductionUnitPolicies(&runtime, unitsSource); err != nil {
		return engine.RulesPin{}, err
	}
	runtime.CombatModifierAbsence, err = rules.CompileCombatModifierAbsence("script.slc", read)
	if err != nil {
		return engine.RulesPin{}, err
	}
	definitions, contentHash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		return engine.RulesPin{}, err
	}
	if _, err := rules.CompileRuntime(definitions, contentHash); err != nil {
		return engine.RulesPin{}, err
	}
	return engine.RulesPin{Version: runtime.CompatibilityVersion, ContentHash: contentHash, Definitions: definitions}, nil
}

// Bind every projected unit to the same actual Units.txt, retaining source
// ordinals separately from canonical ID order; missing rows fail closed.
func bindNativeProductionUnitPolicies(runtime *rules.RuntimeRules, source []byte) error {
	begins, err := rules.CompileNativeUnitBegin(source)
	if err != nil {
		return err
	}
	settlements, err := rules.CompileNativeUnitSettlement(source)
	if err != nil {
		return err
	}
	movements, err := rules.CompileNativeUnitMovement(source)
	if err != nil {
		return err
	}
	health, err := rules.CompileNativeUnitHealth(source)
	if err != nil {
		return err
	}
	for i := range runtime.Units {
		unit := &runtime.Units[i]
		for _, row := range begins {
			if row.UnitID == unit.ID {
				copy := row
				unit.NativeBegin = &copy
				break
			}
		}
		for _, row := range settlements {
			if row.UnitID == unit.ID {
				copy := row
				unit.NativeSettlement = &copy
				break
			}
		}
		for _, row := range movements {
			if row.UnitID == unit.ID {
				copy := row
				unit.NativeMovement = &copy
				break
			}
		}
		for _, row := range health {
			if row.UnitID == unit.ID {
				copy := row
				unit.NativeHealth = &copy
				unit.SourceIndex = row.SourceIndex + 1
				break
			}
		}
		if unit.NativeBegin == nil || unit.NativeSettlement == nil || unit.NativeMovement == nil || unit.NativeHealth == nil {
			return fmt.Errorf("native profile missing source unit policies for %s", unit.ID)
		}
	}
	return nil
}
