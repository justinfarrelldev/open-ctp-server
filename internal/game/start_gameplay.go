package game

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	gameplaystore "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"github.com/justinfarrelldev/open-ctp-server/internal/world"
)

const startRulesVersion = "ctp2-supported-v2"

const (
	retailRulesModeEnv = "OPEN_CTP_RULES_MODE"
	retailGameDataEnv  = "OPEN_CTP_RETAIL_GAMEDATA"
)

type startClock struct{}

func (startClock) Now() time.Time { return time.Now().UTC() }

type startIDs struct{ next uint64 }

func (s *startIDs) Next() string { s.next++; return fmt.Sprintf("start-%d", s.next) }

type startRNG struct{}

func (startRNG) Next(_ string, state uint64) (uint64, uint64) {
	next := state + 0x9e3779b97f4a7c15
	return next, next
}

func defaultStartGameplaySources() engine.Sources {
	return engine.Sources{Clock: startClock{}, IDs: &startIDs{}, RNG: startRNG{}}
}

func serverRuntimePin() (engine.RulesPin, error) {
	return serverRuntimePinForSetupRules(defaultRulesJSON)
}

func serverRuntimePinForSetupRules(setupRules string) (engine.RulesPin, error) {
	var options []string
	if err := json.Unmarshal([]byte(setupRules), &options); err != nil {
		return engine.RulesPin{}, fmt.Errorf("%w: game rule options must be strings", errStartingAdvanceSetup)
	}
	if strings.EqualFold(os.Getenv(retailRulesModeEnv), "retail") {
		return retailRuntimePin(os.Getenv(retailGameDataEnv), options...)
	}
	if os.Getenv(nativeProductionProfileEnv) != "" {
		return engine.RulesPin{}, fmt.Errorf("%s requires %s=retail", nativeProductionProfileEnv, retailRulesModeEnv)
	}
	selected := make([]string, 0)
	for _, option := range options {
		if isRetailSetupOption(option) {
			return engine.RulesPin{}, fmt.Errorf("%w: retail rules are required", errStartingAdvanceSetup)
		}
		if !strings.HasPrefix(option, "victory:") {
			continue
		}
		evaluatorID := strings.TrimPrefix(option, "victory:")
		if evaluatorID == "" {
			return engine.RulesPin{}, fmt.Errorf("game rules configuration contains an empty victory evaluator")
		}
		selected = append(selected, evaluatorID)
	}
	ruleset, err := rules.ServerOwnedSyntheticRuleset(selected...)
	if err != nil {
		return engine.RulesPin{}, err
	}
	return engine.RulesPin{Version: ruleset.CompatibilityVersion, ContentHash: ruleset.ContentHash, Definitions: json.RawMessage(append([]byte(nil), ruleset.CanonicalJSON...))}, nil
}

func retailRuntimePin(dataDir string, options ...string) (engine.RulesPin, error) {
	if strings.TrimSpace(dataDir) == "" {
		return engine.RulesPin{}, fmt.Errorf("%s is required when %s=retail", retailGameDataEnv, retailRulesModeEnv)
	}
	switch profile := os.Getenv(nativeProductionProfileEnv); profile {
	case "": // Existing retail pins retain their exact legacy composition.
	case nativeProductionProfileSourceV1:
		return nativeProductionRuntimePin(dataDir, options)
	default:
		return engine.RulesPin{}, fmt.Errorf("unsupported %s %q", nativeProductionProfileEnv, profile)
	}
	db, err := rules.LoadRetailRulesFromDirectory(dataDir)
	if err != nil {
		return engine.RulesPin{}, err
	}
	runtime := rules.ProjectRetailRuntime(db)
	if db.Constants.ProductionQueuePolicy == nil {
		return engine.RulesPin{}, fmt.Errorf("retail startup requires source production queue penalty")
	}
	runtime.ProductionQueuePolicy = db.Constants.ProductionQueuePolicy
	runtime.ProductionTimingVersion = rules.OwnerProductionCadenceVersion
	runtime.ManagementTimingVersion = rules.OriginalManagementTimingVersion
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
	definitions, contentHash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		return engine.RulesPin{}, err
	}
	if _, err := rules.CompileRuntime(definitions, contentHash); err != nil {
		return engine.RulesPin{}, err
	}
	return engine.RulesPin{Version: runtime.CompatibilityVersion, ContentHash: contentHash, Definitions: json.RawMessage(append([]byte(nil), definitions...))}, nil
}

func loadStartControllers(tx *sqlx.Tx, players []GamePlayer) error {
	return loadStartControllersContext(context.Background(), tx, players)
}

func loadStartControllersContext(ctx context.Context, tx *sqlx.Tx, players []GamePlayer) error {
	if ctx == nil {
		return fmt.Errorf("start controller load requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if tx == nil {
		return fmt.Errorf("start controller load requires a transaction")
	}
	if len(players) == 0 {
		return fmt.Errorf("start controller load requires at least one persisted player")
	}
	var rows []struct {
		AccountID  int64  `db:"account_id"`
		Controller string `db:"controller_kind"`
	}
	if err := tx.SelectContext(ctx, &rows, `SELECT account_id, controller_kind FROM game_players WHERE game_id = $1`, players[0].GameID); err != nil {
		return fmt.Errorf("load start controllers: %w", err)
	}
	controllers := make(map[int64]string, len(rows))
	for _, row := range rows {
		controllers[row.AccountID] = row.Controller
	}
	for index := range players {
		controller, ok := controllers[players[index].AccountID]
		if !ok {
			return fmt.Errorf("missing persisted controller for account %d", players[index].AccountID)
		}
		players[index].Controller = controller
	}
	return nil
}

func initialGameplayState(snapshot world.WorldSnapshot, style string, pin engine.RulesPin, players []GamePlayer) (engine.State, error) {
	return initialGameplayStateWithNativeSetup(context.Background(), snapshot, style, pin, players, NativeConstructionOptions{})
}

func initialGameplayStateWithNativeSetup(ctx context.Context, snapshot world.WorldSnapshot, style string, pin engine.RulesPin, players []GamePlayer, native NativeConstructionOptions) (engine.State, error) {
	if ctx == nil {
		return engine.State{}, fmt.Errorf("game construction requires context")
	}
	if err := ctx.Err(); err != nil {
		return engine.State{}, err
	}
	if snapshot.Config.StartingSettlers > MaxStartingSettlers {
		return engine.State{}, fmt.Errorf("%w: starting_settlers must not exceed 12", errStartingAdvanceSetup)
	}
	if len(players) == 0 || len(snapshot.Spawns) == 0 || len(snapshot.Tiles) == 0 {
		return engine.State{}, fmt.Errorf("generated world must contain players, spawns, and tiles")
	}
	runtime, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
	if err != nil {
		return engine.State{}, fmt.Errorf("compile server runtime rules: %w", err)
	}
	// Stable palette slots must not depend on SQL/roster input order, and this
	// constructor must not reorder its caller's player slice.
	players = append([]GamePlayer(nil), players...)
	sort.Slice(players, func(i, j int) bool { return players[i].AccountID < players[j].AccountID })
	spawnTileIDs := make(map[int64]string, len(snapshot.Spawns))
	for _, spawn := range snapshot.Spawns {
		spawnTileIDs[spawn.AccountID] = tileID(spawn.X, spawn.Y)
	}
	state := engine.State{
		SchemaVersion: engine.StateSchemaV1,
		Rules:         pin,
		Generation:    &engine.GenerationMetadata{GeneratorVersion: snapshot.GeneratorVersion, ResourceCatalog: world.ResourceCatalogForGenerator(snapshot.GeneratorVersion)},
		Phase:         engine.PhaseState{Mode: style, ModeVersion: "turn-policy-v1", Turn: 1},
		RNG:           []engine.RNGDomainState{{Domain: engine.RNGDomainCombat, State: 1}, {Domain: engine.RNGDomainSpecialAction, State: 2}, {Domain: engine.RNGDomainAI, State: 3}, {Domain: engine.RNGDomainRiot, State: 4}},
	}
	if runtime.RandomPolicy == ctp2rng.Version {
		original := ctp2rng.New(int32(snapshot.Turn.RNGState))
		if snapshot.Turn.OriginalRNG != nil {
			original = *snapshot.Turn.OriginalRNG
		}
		state.RetailRNG = &original
	}
	if snapshot.Config.MapShape != "" {
		width, height := 0, 0
		for _, tile := range snapshot.Tiles {
			width = max(width, tile.X+1)
			height = max(height, tile.Y+1)
		}
		geometry, err := topology.New(snapshot.Config.MapShape, width, height)
		if err != nil {
			return engine.State{}, err
		}
		state.Topology = &geometry
	}
	for _, tile := range snapshot.Tiles {
		if err := ctx.Err(); err != nil {
			return engine.State{}, err
		}
		var ruin *engine.Ruin
		if tile.Ruin {
			rng := world.NewDeterministicRNG(int64(snapshot.Turn.RNGState)).Split("ruin-roll:" + tileID(tile.X, tile.Y))
			next, typeRoll := rng.Intn(100)
			_, valueRoll := next.Intn(10000)
			if state.RetailRNG != nil {
				if tile.RuinRolls != nil {
					typeRoll, valueRoll = tile.RuinRolls.TypeRoll, tile.RuinRolls.ValueRoll
				} else {
					typeRoll, valueRoll = state.RetailRNG.Next(100), state.RetailRNG.Next(10000)
				}
			}
			ruin = &engine.Ruin{Profile: engine.VillageRuinProfile, TypeRoll: typeRoll, ValueRoll: valueRoll}
		}
		terrain := engineTerrainForRuntime(tile.Terrain, runtime)
		if terrain == "" {
			return engine.State{}, fmt.Errorf("generated terrain %q is unsupported by pinned rules", tile.Terrain)
		}
		if world.ResourceCatalogForGenerator(snapshot.GeneratorVersion) == world.OriginalResourceCatalogVersion && !world.OriginalResourceAllowed(tile.Terrain, tile.GoodID) {
			return engine.State{}, fmt.Errorf("generated resource is outside pinned original catalog")
		}
		state.Tiles = append(state.Tiles, engine.Tile{ID: tileID(tile.X, tile.Y), X: tile.X, Y: tile.Y, Terrain: terrain, River: tile.River, GoodID: tile.GoodID, Ruin: ruin, Open: true})
	}
	if runtime.NativeGoods != nil {
		if err := engine.InitializeNativeWorldGoods(ctx, &state); err != nil {
			return engine.State{}, err
		}
	}
	if runtime.NativeController != nil {
		return initialNativeGameplayState(ctx, state, snapshot, players, spawnTileIDs, runtime, native)
	}
	nativeCreationOrder := make([]string, 0, len(players))
	for index, player := range players {
		playerID := fmt.Sprintf("account-%d", player.AccountID)
		if _, ok := spawnTileIDs[player.AccountID]; !ok {
			return engine.State{}, fmt.Errorf("missing generated spawn for account %d", player.AccountID)
		}
		controller, err := startController(player.Controller)
		if err != nil {
			return engine.State{}, err
		}
		state.Phase.ActivePlayerOrder = append(state.Phase.ActivePlayerOrder, playerID)
		nativeCreationOrder = append(nativeCreationOrder, playerID)
		state.Players = append(state.Players, engine.Player{ID: playerID, NationID: "nation-" + playerID, Lifecycle: engine.PlayerActive, Controller: controller, ColorIndex: &index})
		nation := engine.Nation{ID: "nation-" + playerID, PublicWorks: snapshot.Config.StartingGold, Gold: snapshot.Config.StartingGold}
		if difficulty := runtime.DifficultyEffects(); difficulty != nil {
			nation.PublicWorks = 0
			if controller == engine.ControllerAI && difficulty.ControllerPolicy != rules.ControllerNeutralDifficultyV1 {
				nation.Gold = difficulty.AIStartingGold
				nation.PublicWorks = difficulty.AIStartingPublicWorks
			}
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
		if runtime.CityNaming != nil && country != "" {
			civilization, ok := runtime.CityNaming.Resolve(country)
			if !ok {
				return engine.State{}, errCivilizationSetup
			}
			nation.CivilizationID = civilization.ID
			nation.LeaderName = civilization.LeaderName
		}
		leaderName, err := rules.NormalizeLeaderName(player.LeaderName)
		if err != nil {
			return engine.State{}, err
		}
		if leaderName != "" {
			nation.LeaderName = leaderName
		}
		state.Nations = append(state.Nations, nation)
	}
	starterCounts := retailStartingUnitCounts(snapshot, runtime, players)
	expectedStarters := 0
	for _, player := range players {
		playerID := fmt.Sprintf("account-%d", player.AccountID)
		tileID := spawnTileIDs[player.AccountID]
		expectedStarters += starterCounts[player.AccountID]
		for ordinal := 0; ordinal < starterCounts[player.AccountID]; ordinal++ {
			state.Units = append(state.Units, engine.Unit{ID: fmt.Sprintf("settler-%d-%d", player.AccountID, ordinal+1), TypeID: runtime.Starter.TypeID, OwnerID: playerID, TileID: tileID, Domain: runtime.Starter.Domain, Movement: runtime.Starter.Movement, MaxMovement: runtime.Starter.Movement, FirstMove: engine.NewFirstMove(&runtime), ActionState: engine.NewUnitActionState(&runtime), Fuel: runtime.Starter.MaxFuel, MaxFuel: runtime.Starter.MaxFuel, CargoCapacity: runtime.Starter.TransportCapacity, CargoDomains: append([]string(nil), runtime.Starter.CargoDomains...), ZOC: runtime.Starter.ZOC, Effects: starterEffects(runtime.Starter), Attack: runtime.Starter.Attack, Defense: runtime.Starter.Defense, Ranged: runtime.Starter.Ranged, Strength: runtime.Starter.Strength, Armor: runtime.Starter.Armor, Firepower: runtime.Starter.Firepower, Health: runtime.Starter.Health, MaxHealth: runtime.Starter.Health, VisibilityRange: runtime.Starter.VisibilityRange})
		}
	}
	if len(state.Units) != expectedStarters {
		return engine.State{}, fmt.Errorf("initial gameplay state has %d starter units for %d players", len(state.Units), len(players))
	}
	for _, player := range state.Players {
		owned := false
		for _, unit := range state.Units {
			owned = owned || unit.OwnerID == player.ID
		}
		if !owned {
			return engine.State{}, fmt.Errorf("initial gameplay state has no starter unit for %s", player.ID)
		}
	}
	sort.Strings(state.Phase.ActivePlayerOrder)
	// Original gameinit constructs player 0 (Vandals) before empire players.
	// Its starting discoveries consume the same RNG even in villages-only games.
	if state.RetailRNG != nil {
		state, err = engine.InitializeBarbarianPolicy(state, &runtime, "barbarian", nil)
		if err != nil {
			return engine.State{}, fmt.Errorf("initialize barbarian civilization: %w", err)
		}
	}
	state, err = engine.InitializeNativePlayerIndices(state, nativeCreationOrder)
	if err != nil {
		return engine.State{}, err
	}
	state, err = engine.InitializeStartingAdvances(state, &runtime, startingAdvanceRolls(snapshot.Turn.RNGState))
	if err != nil {
		return engine.State{}, fmt.Errorf("initialize starting advances: %w", err)
	}
	if runtime.PlayerFiscalInitialization != nil {
		state, err = engine.InitializePlayerFiscalState(state)
		if err != nil {
			return engine.State{}, fmt.Errorf("initialize player fiscal state: %w", err)
		}
	} else if err := engine.ValidateState(state); err != nil {
		return engine.State{}, err
	}
	// Initial vision must be canonical before the first command can move its
	// sources away. Current snapshots are read-only and cannot repair lost sight.
	return visibility.Update(state)
}

func tileID(x, y int) string { return fmt.Sprintf("tile-%d-%d", x, y) }

func engineTerrainForRuntime(terrain string, runtime rules.RuntimeRules) string {
	if _, ok := runtime.Movement.Terrain("TERRAIN_PLAINS"); ok {
		return retailEngineTerrain(terrain, runtime)
	}
	if _, ok := runtime.Movement.Terrain(terrain); ok {
		return terrain
	}
	if runtime.Movement.Configured {
		return ""
	}
	return engineTerrain(terrain)
}

func retailEngineTerrain(terrain string, runtime rules.RuntimeRules) string {
	candidates := map[string]string{
		"water_shallow":  "TERRAIN_WATER_SHALLOW",
		"water_kelp":     "TERRAIN_WATER_KELP",
		"water_reef":     "TERRAIN_WATER_REEF",
		"water_beach":    "TERRAIN_WATER_BEACH",
		"hill":           "TERRAIN_HILL",
		"jungle":         "TERRAIN_JUNGLE",
		"glacier":        "TERRAIN_GLACIER",
		"white_hill":     "TERRAIN_WHITE_HILL",
		"white_mountain": "TERRAIN_WHITE_MOUNTAIN",
		"brown_hill":     "TERRAIN_BROWN_HILL",
		"brown_mountain": "TERRAIN_BROWN_MOUNTAIN",
		"plains":         "TERRAIN_PLAINS",
		"grassland":      "TERRAIN_GRASSLAND",
		"forest":         "TERRAIN_FOREST",
		"swamp":          "TERRAIN_SWAMP",
		"desert":         "TERRAIN_DESERT",
		"mountain":       "TERRAIN_MOUNTAIN",
		"tundra":         "TERRAIN_TUNDRA",
		"shelf":          "TERRAIN_WATER_SHELF",
		"ocean":          "TERRAIN_WATER_DEEP",
	}
	if candidate, ok := candidates[terrain]; ok {
		if _, exists := runtime.Movement.Terrain(candidate); exists {
			return candidate
		}
	}
	return ""
}

func engineTerrain(terrain string) string {
	switch terrain {
	case engine.TerrainOcean, "shelf":
		return engine.TerrainOcean
	case engine.TerrainForest:
		return engine.TerrainForest
	default:
		return engine.TerrainPlains
	}
}

func starterEffects(starter rules.RuntimeStarter) []engine.Effect {
	effects := make([]engine.Effect, len(starter.Effects))
	for index, effect := range starter.Effects {
		effects[index] = engine.Effect{ID: effect.ID, Kind: effect.Kind, Value: effect.Value}
	}
	return effects
}

func startController(value string) (string, error) {
	switch value {
	case "", engine.ControllerHuman:
		return engine.ControllerHuman, nil
	case engine.ControllerAI:
		return engine.ControllerAI, nil
	default:
		return "", fmt.Errorf("unsupported persisted controller kind %q", value)
	}
}

func createStartedGameplay(tx *sqlx.Tx, snapshot world.WorldSnapshot, game *Game, players []GamePlayer, sources engine.Sources) error {
	return createStartedGameplayContext(context.Background(), tx, snapshot, game, players, sources)
}

func createStartedGameplayContext(ctx context.Context, tx *sqlx.Tx, snapshot world.WorldSnapshot, game *Game, players []GamePlayer, sources engine.Sources) error {
	if ctx == nil {
		return fmt.Errorf("gameplay startup requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := loadStartControllersContext(ctx, tx, players); err != nil {
		return err
	}
	pin, err := serverRuntimePinForSetupRules(game.RulesJSON)
	if err != nil {
		return fmt.Errorf("select server runtime rules: %w", err)
	}
	pin, err = runtimePinForRoster(pin, players)
	if err != nil {
		return err
	}
	return persistStartedGameplayContext(ctx, tx, snapshot, game, players, pin, sources)
}

// The caller selected/roster-bound this immutable server pin and loaded actual
// persisted controllers. This is the SAME startup transaction/body for every
// profile; the private seam does not expose a request-selected native profile.
func persistStartedGameplayContext(ctx context.Context, tx *sqlx.Tx, snapshot world.WorldSnapshot, game *Game, players []GamePlayer, pin engine.RulesPin, sources engine.Sources) error {
	if ctx == nil || tx == nil || game == nil || len(players) == 0 {
		return fmt.Errorf("gameplay startup persistence requires original context/transaction/game/roster")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	rulesJSON := []byte(pin.Definitions)
	runtime, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
	if err != nil {
		return err
	}
	var state engine.State
	if runtime.NativeController != nil {
		if snapshot.GameID != game.ID {
			return fmt.Errorf("native startup world/game identity mismatch")
		}
		state, err = initialNativeGameplayStateInTx(ctx, tx, snapshot, game.Style, pin, players)
	} else {
		state, err = initialGameplayStateWithNativeSetup(ctx, snapshot, game.Style, pin, players, NativeConstructionOptions{})
	}
	if err != nil {
		return fmt.Errorf("derive initial gameplay state: %w", err)
	}
	if runtime.NativeController == nil {
		if err := provisionBarbarians(tx, game.ID, &state, &runtime); err != nil {
			return err
		}
	}
	initialJSON, err := engine.CanonicalStateJSON(state)
	if err != nil {
		return fmt.Errorf("canonical initial gameplay state: %w", err)
	}
	initialRoundTrip, err := engine.DecodeCanonicalStateJSON(initialJSON)
	if err != nil || len(initialRoundTrip.Units) != len(state.Units) {
		return fmt.Errorf("initial gameplay canonical round trip lost starter units")
	}
	if err := world.CreateV1InTxContext(ctx, tx, snapshot, world.RulesetPin{CanonicalJSON: rulesJSON, ContentHash: pin.ContentHash, Version: pin.Version}, initialJSON); err != nil {
		return err
	}
	next, events, result, err := engine.ApplyContext(ctx, state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "game-start", ActorPlayerID: state.Phase.ActivePlayerOrder[0], Type: engine.CommandNoop}, pin, sources)
	if err != nil {
		return fmt.Errorf("initialize gameplay event: %w", err)
	}
	nextJSON, err := engine.CanonicalStateJSON(next)
	if err != nil {
		return err
	}
	nextRoundTrip, err := engine.DecodeCanonicalStateJSON(nextJSON)
	if err != nil || len(nextRoundTrip.Units) != len(next.Units) {
		return fmt.Errorf("game-start canonical round trip lost starter units")
	}
	payload, err := json.Marshal(events[0])
	if err != nil {
		return err
	}
	resultJSON, err := json.Marshal(result)
	if err != nil {
		return err
	}
	commandHash := sha256.Sum256([]byte("game-start"))
	return gameplaystore.PersistCommandInTxContext(ctx, tx, 0, gameplaystore.Aggregate{GameID: snapshot.GameID, StateSchemaVersion: gameplaystore.StateSchemaV1, Revision: next.Revision, LastEventSequence: next.EventSequence, CanonicalStateJSON: nextJSON, Ruleset: gameplaystore.RulesetPin{CanonicalJSON: rulesJSON, ContentHash: pin.ContentHash, Version: pin.Version}}, gameplaystore.CommandReceipt{GameID: snapshot.GameID, ActorPlayerID: players[0].ID, IdempotencyKey: "game-start", PayloadSHA256: hex.EncodeToString(commandHash[:]), ResultJSON: resultJSON, ResultingRevision: next.Revision, ResultingEventSequence: next.EventSequence}, []gameplaystore.Event{{GameID: snapshot.GameID, Sequence: events[0].Sequence, Revision: next.Revision, Ordinal: events[0].Ordinal, ID: events[0].ID, Type: events[0].Type, PayloadJSON: payload}})
}
