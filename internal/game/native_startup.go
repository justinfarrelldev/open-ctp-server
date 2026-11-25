package game

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"github.com/justinfarrelldev/open-ctp-server/internal/world"
)

// Trusted new-game-only options. These are not HTTP/DB gender settings or a
// migration API. NeutralPlayerID comes from the SAME startup SQL transaction.
type NativeConstructionOptions struct {
	SourceHostPolicy engine.NativeSourceHostPolicy
	NeutralPlayerID  string
	Genders          map[int64]string
}

// World geometry/ruins and their actual RNG have already been assembled. The
// source constructor branch precedes EVERY legacy player/grant/unit initializer.
func initialNativeGameplayState(ctx context.Context, state engine.State, snapshot world.WorldSnapshot, players []GamePlayer, spawns map[int64]string, runtime rules.RuntimeRules, options NativeConstructionOptions) (engine.State, error) {
	if err := ctx.Err(); err != nil {
		return engine.State{}, err
	}
	if snapshot.GameID < 1 || options.NeutralPlayerID == "" || !strings.HasPrefix(options.NeutralPlayerID, "account-") || runtime.NativeController == nil || runtime.NativeController.Version != rules.NativeParticipantLifecycleVersion || runtime.NativePhysicalOrderVersion != rules.NativePhysicalOrderVersion || runtime.CityNaming == nil || state.RetailRNG == nil {
		return engine.State{}, fmt.Errorf("native startup requires actual game/managed neutral/source lifecycle/physical/civilization/RNG setup")
	}
	counts, err := nativeStartingUnitCounts(snapshot, runtime, players)
	if err != nil {
		return engine.State{}, err
	}
	// Select the ordinary research-stop protocol at genuine world birth;
	// native startup bypasses the legacy initializer that normally sets it.
	// This declares the actual empty new-game relation baseline, not a load-time
	// repair of missing agreement/compliance history.
	state.ResearchStopsVersion = runtime.ResearchStopsVersion
	state.AIControl = &engine.AIControlState{Version: engine.AIControllerVersion, GameID: snapshot.GameID, RulesHash: state.Rules.ContentHash, CatalogHash: runtime.NativeController.CatalogHash}
	state.Barbarians = &engine.BarbarianState{PlayerID: options.NeutralPlayerID}
	// Native gameinit constructs source0 first, explicitly male. Older
	// non-source-event profiles retain only the dormant template. The selected
	// full source-event profile keeps this actual participant for the yearly ring.
	sourceZero, err := engine.ConstructNativeParticipant(ctx, state, engine.NativeParticipantSetup{PlayerID: options.NeutralPlayerID, NationID: "nation-barbarian", CivilizationID: "BARBARIAN", NativeIndex: 0, Controller: engine.ControllerAI, Gender: rules.NativeGenderMale})
	if err != nil {
		return engine.State{}, fmt.Errorf("construct actual source0 template: %w", err)
	}
	template := sourceZero.Nations[0]
	template.NativeIdentity, template.NativeEconomy, template.NativeParticipant = nil, nil, nil
	template.PeaceMovement = nil
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		// The full source phase driver needs the actual live slot0 participant
		// at its yearly invocation, not a stripped template re-born from a census.
		state = sourceZero
	}
	state.Barbarians.NationTemplate = &template
	state.RetailRNG = sourceZero.RetailRNG
	for index, player := range players {
		if err := ctx.Err(); err != nil {
			return engine.State{}, err
		}
		actor := fmt.Sprintf("account-%d", player.AccountID)
		if actor == options.NeutralPlayerID {
			return engine.State{}, fmt.Errorf("native neutral account collides with empire roster")
		}
		if _, known := spawns[player.AccountID]; !known {
			return engine.State{}, fmt.Errorf("missing actual native spawn for account%d", player.AccountID)
		}
		controller, err := startController(player.Controller)
		if err != nil {
			return engine.State{}, err
		}
		country := strings.TrimSpace(player.Country)
		if country == "" {
			for _, spawn := range snapshot.Spawns {
				if spawn.AccountID == player.AccountID {
					country = strings.TrimSpace(spawn.Country)
					break
				}
			}
		}
		civilization, known := runtime.CityNaming.Resolve(country)
		if !known {
			return engine.State{}, errCivilizationSetup
		}
		state, err = engine.ConstructNativeParticipant(ctx, state, engine.NativeParticipantSetup{PlayerID: actor, NationID: "nation-" + actor, CivilizationID: civilization.ID, NativeIndex: index + 1, Controller: controller, Gender: options.Genders[player.AccountID], LeaderName: player.LeaderName, ColorIndex: &index})
		if err != nil {
			return engine.State{}, fmt.Errorf("construct actual native participant%s: %w", actor, err)
		}
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return engine.State{}, err
	}
	if err := engine.InitializeNativeDiplomaticGenesis(&state, program); err != nil {
		return engine.State{}, err
	}
	// Real physical order is initialized EMPTY after all actual participant birth
	// entries, BEFORE the first actual unit/army append. No census reconstruction.
	if err := engine.InitializeNativePhysicalOrder(&state); err != nil {
		return engine.State{}, err
	}
	if runtime.NativeTurnLifecycleVersion != "" {
		if err := engine.InitializeNativeSourceTurnWithOptions(ctx, &state, engine.NativeSourceTurnOptions{HostPolicy: options.SourceHostPolicy}); err != nil {
			return engine.State{}, err
		}
	}
	if runtime.DiplomaticCommandsVersion != "" {
		state, err = engine.InitializeDiplomaticProtocol(state, program)
		if err != nil {
			return engine.State{}, err
		}
	}
	if runtime.NativeDiplomaticParticipantVersion != "" {
		if err := engine.InitializeNativeDiplomaticParticipants(ctx, &state, program); err != nil {
			return engine.State{}, err
		}
	}
	if runtime.NativeArmyRosterVersion != "" {
		if err := engine.InitializeNativeArmyRoster(&state); err != nil {
			return engine.State{}, err
		}
	}
	// Fresh world/trade histories require actual participant and physical
	// roots, but must precede every initial unit append. Never backfill on load.
	if err := engine.InitializeNativeEconomyWorldContext(ctx, &state); err != nil {
		return engine.State{}, err
	}
	// Select lossless compound history only at explicit capable world birth.
	// Old/unselected pins retain V2; decoded states are never upgraded.
	// The empty baseline precedes every actual starter contact effect.
	if runtime.NativeInitialCompoundVersion == rules.NativeInitialCompoundVersion {
		state, err = engine.InitializeDiplomaticHistoryV3(state)
	} else {
		state, err = engine.InitializeDiplomaticHistoryV2(state)
	}
	if err != nil {
		return engine.State{}, err
	}
	starterDefinition, known := runtime.Unit(runtime.Starter.TypeID)
	if !known {
		return engine.State{}, fmt.Errorf("native starter definition is unavailable")
	}
	for _, player := range players {
		actor := fmt.Sprintf("account-%d", player.AccountID)
		if counts[player.AccountID] < 1 {
			return engine.State{}, fmt.Errorf("native participant%s has no actual initial unit", actor)
		}
		for ordinal := 0; ordinal < counts[player.AccountID]; ordinal++ {
			if err := ctx.Err(); err != nil {
				return engine.State{}, err
			}
			id := fmt.Sprintf("settler-%d-%d", player.AccountID, ordinal+1)
			armyID := ""
			if runtime.NativeArmyRosterVersion == "" {
				armyID = "army:" + id
			}
			state.Units = append(state.Units, engine.Unit{ID: id, ArmyID: armyID, TypeID: runtime.Starter.TypeID, SettleCityTypeID: starterDefinition.SettleCityTypeID, OwnerID: actor, TileID: spawns[player.AccountID], Domain: runtime.Starter.Domain, Movement: runtime.Starter.Movement, MaxMovement: runtime.Starter.Movement, FirstMove: engine.NewFirstMove(&runtime), ActionState: engine.NewUnitActionState(&runtime), Fuel: runtime.Starter.MaxFuel, MaxFuel: runtime.Starter.MaxFuel, CargoCapacity: runtime.Starter.TransportCapacity, CargoDomains: append([]string(nil), runtime.Starter.CargoDomains...), ZOC: runtime.Starter.ZOC, Effects: starterEffects(runtime.Starter), Attack: runtime.Starter.Attack, Defense: runtime.Starter.Defense, Ranged: runtime.Starter.Ranged, Strength: runtime.Starter.Strength, Armor: runtime.Starter.Armor, Firepower: runtime.Starter.Firepower, Health: runtime.Starter.Health, MaxHealth: runtime.Starter.Health, VisibilityRange: runtime.Starter.VisibilityRange})
			if runtime.NativeArmyRosterVersion == "" {
				state.Armies = append(state.Armies, engine.Army{MemberOrderVersion: rules.OriginalArmyMemberOrderVersion, ID: armyID, OwnerID: actor, UnitIDs: []string{id}})
			}
			if err := engine.NativePhysicalUnitAppended(&state, id); err != nil {
				return engine.State{}, err
			}
		}
	}
	// Initial CreatedArmy/army-agent construction precedes the first captured
	// Begin event in the source. Installing that queue earlier falsely makes
	// these genuine initial appends look like unjoined live births.
	if runtime.NativeSourceEventsVersion != "" {
		if err := engine.InitializeNativeSourceEvents(&state); err != nil {
			return engine.State{}, err
		}
	}
	// The observer journal's baseline is a genuine source constructor callback,
	// once per actor after real initial appends, never a read-time snapshot repair.
	for _, player := range players {
		actor := fmt.Sprintf("account-%d", player.AccountID)
		if err := engine.InitializeNativeObserverLifecycle(&state, actor); err != nil {
			return engine.State{}, err
		}
		if runtime.NativePhysicalQueueVersion != "" {
			if err := engine.InitializeNativeLifecycleJournal(&state, actor); err != nil {
				return engine.State{}, err
			}
		}
	}
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		if err := engine.InitializeNativeObserverLifecycle(&state, options.NeutralPlayerID); err != nil {
			return engine.State{}, err
		}
		if runtime.NativePhysicalQueueVersion != "" {
			if err := engine.InitializeNativeLifecycleJournal(&state, options.NeutralPlayerID); err != nil {
				return engine.State{}, err
			}
		}
	}
	state.StartingAdvancesInitialized = true
	if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		sort.Strings(state.Phase.ActivePlayerOrder)
	}
	state, err = engine.InitializeAIOrdinaryBodyHistory(state)
	if err != nil {
		return engine.State{}, err
	}
	state, err = engine.InitializeAIEvidenceVerification(state)
	if err != nil {
		return engine.State{}, err
	}
	state, err = engine.InitializeAIPhysicalBodyHistory(state)
	if err != nil {
		return engine.State{}, err
	}

	if err := engine.ValidateState(state); err != nil {
		return engine.State{}, err
	}
	for _, player := range state.Players {
		if _, err := engine.SourceActorUnitRoster(state, player.ID); err != nil {
			return engine.State{}, err
		}
	}
	return visibility.Update(state)
}
