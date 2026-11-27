package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"strings"
	"sync"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

var ErrNativeEconomyUnavailable = errors.New("native economic state unavailable")

const NativeEconomicForecastVersion = "ctp2-source-own-economic-forecast-v1"

// Only a genuine ordinary fresh-city boundary creates this state. Nil legacy
// caches are unknown, never reconstructed from integer Happiness/CrimePercent.
// All fields are required in persisted nonnil state, including explicit zeros.
type NativeCityEconomyState struct {
	Vision              *NativeUnitVision             `json:"vision,omitempty"`
	TurnState           *NativeCityTurnState          `json:"turn_state,omitempty"`
	SourceCollection    *NativeSourceCityCollection   `json:"source_collection,omitempty"`
	Federal             *NativeCityFederalFlags       `json:"federal,omitempty"`
	SourcePreProduction *NativeCityPreProductionState `json:"source_pre_production,omitempty"`
	Size                *NativeCitySizeState          `json:"size,omitempty"`
	Slavery             *NativeCitySlaveryState       `json:"slavery,omitempty"`
	Goods               *NativeCityGoods              `json:"goods,omitempty"`
	GoodDistances       *NativeCityGoodDistances      `json:"good_distances,omitempty"`
	Infection           *NativeCityInfection          `json:"infection,omitempty"`
	ProductionKnown     bool                          `json:"production_known,omitempty"`
	OwnerTransition     bool                          `json:"owner_transition,omitempty"`
	ManualSaleTurn      *int                          `json:"manual_sale_turn,omitempty"`
	Capital             *NativeCapitalCostState       `json:"capital,omitempty"`
	Ecology             *NativeCityEcologyState       `json:"ecology,omitempty"`
	Version             string                        `json:"version"`
	OwnerID             string                        `json:"owner_id"`
	CityID              string                        `json:"city_id"`
	RulesHash           string                        `json:"rules_hash"`
	CreatedTurn         int                           `json:"created_turn"`
	Turn                int                           `json:"turn"`
	Happiness           float64                       `json:"happiness"`
	Crime               float64                       `json:"crime"`
	TooManyCities       float64                       `json:"too_many_cities"`
	ConquestDistress    float64                       `json:"conquest_distress"`
	EmpireDistance      float64                       `json:"empire_distance"`
	Timed               float64                       `json:"timed"`
	FoodConsumed        float64                       `json:"food_consumed"`
	FoodDelta           float64                       `json:"food_delta"`
	GrowthRate          int                           `json:"growth_rate"`
	PartialPopulation   int                           `json:"partial_population"`
	ProducedFood        int                           `json:"produced_food"`
	GrossProduction     int                           `json:"gross_production"`
	NetProduction       int                           `json:"net_production"`
	GrossGold           int                           `json:"gross_gold"`
	NetGold             int                           `json:"net_gold"`
	Science             int                           `json:"science"`
	ConvertedGold       int                           `json:"converted_gold"`
	ConvertedToPlayerID string                        `json:"converted_to_player_id"`
	Value               int                           `json:"value"`
	RouteGold           int                           `json:"route_gold"`
	Evaluated           bool                          `json:"evaluated"`
}

func (p *NativeCityEconomyState) UnmarshalJSON(raw []byte) error {
	type plain NativeCityEconomyState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeCityEconomyState(next)
	return nil
}

// Both canonical native cache types require every scalar; absent/null is not0.
func decodeNativeEconomyCache(raw []byte, target any) error {
	if matchesNativeJSONShape(raw, nativeGenesisShapeFor(reflect.TypeOf(target).Elem())) {
		return json.Unmarshal(raw, target)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("native city cache requires object")
	}
	expected := map[string]bool{}
	required := map[string]bool{}
	typ := reflect.TypeOf(target).Elem()
	for n := 0; n < typ.NumField(); n++ {
		tag := typ.Field(n).Tag.Get("json")
		name := strings.Split(tag, ",")[0]
		expected[name] = true
		required[name] = !strings.Contains(tag, ",omitempty")
	}
	seen := map[string]bool{}
	for decoder.More() {
		token, err = decoder.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok || !expected[key] || seen[key] {
			return fmt.Errorf("unknown/duplicate native city field")
		}
		seen[key] = true
		var value json.RawMessage
		if err = decoder.Decode(&value); err != nil || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("null/invalid native city field")
		}
	}
	if _, err = decoder.Token(); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return fmt.Errorf("trailing native economy cache")
	}
	for name, needed := range required {
		if needed && !seen[name] {
			return fmt.Errorf("incomplete native economy cache")
		}
	}
	return json.Unmarshal(raw, target)
}
func cloneNativeCityEconomy(p *NativeCityEconomyState) *NativeCityEconomyState {
	if p == nil {
		return nil
	}
	next := *p
	next.SourcePreProduction = copyMapValue(p.SourcePreProduction)
	next.SourceCollection = copyMapValue(p.SourceCollection)
	next.TurnState = cloneNativeCityTurnState(p.TurnState)
	next.Vision = copyMapValue(p.Vision)
	next.Federal = copyMapValue(p.Federal)
	next.Size = cloneNativeCitySize(p.Size)
	next.Slavery = cloneNativeCitySlavery(p.Slavery)
	next.GoodDistances = cloneNativeCityGoodDistances(p.GoodDistances)
	next.Goods = cloneNativeCityGoods(p.Goods)
	next.Infection = cloneNativeCityInfection(p.Infection)
	if p.ManualSaleTurn != nil {
		turn := *p.ManualSaleTurn
		next.ManualSaleTurn = &turn
	}
	if p.Capital != nil {
		capital := *p.Capital
		next.Capital = &capital
	}
	if p.Ecology != nil {
		ecology := *p.Ecology
		next.Ecology = &ecology
	}
	return &next
}

// Shared cache namespace only. A source goods lookup must not require unrelated
// infection/capital/happiness history merely to read retained collecting counts.
func validateNativeCityEconomyIdentity(state State, city City, runtime *rules.RuntimeRules) error {
	p := city.NativeEconomy
	if p == nil {
		return ErrNativeEconomyUnavailable
	}
	if runtime == nil || runtime.NativeEconomy == nil || p.Version != runtime.NativeEconomy.Version || p.OwnerID != city.OwnerID || p.CityID != city.ID || p.RulesHash != state.Rules.ContentHash || p.CreatedTurn < 0 || p.Turn < p.CreatedTurn || p.Turn > state.Phase.Turn {
		return fmt.Errorf("invalid/unpinned native city cache")
	}
	return nil
}
func validateNativeCityEconomy(state State, city City, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeCityEconomy(city)
}

func (read *participantValidationRead) validateNativeCityEconomy(city City) error {
	state, runtime := *read.state, read.runtime
	p := city.NativeEconomy
	if p == nil {
		return nil
	}
	if err := validateNativeCityEconomyIdentity(state, city, runtime); err != nil {
		return err
	}
	if p.Vision != nil {
		definition, known := runtime.Unit(city.TypeID)
		if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p.Vision.Version != nativeUnitVisionVersion || !known || definition.OriginalClass == nil {
			return ErrNativeEconomyUnavailable
		}
	}
	if (!nativePipeline(runtime) && (p.PartialPopulation < 0 || p.PartialPopulation >= 10000)) || p.PartialPopulation < math.MinInt32 || p.PartialPopulation > math.MaxInt32 || p.Crime < 0 || p.Crime > 1 {
		return fmt.Errorf("invalid/unpinned native city cache")
	}
	for _, value := range []float64{p.Happiness, p.Crime, p.TooManyCities, p.ConquestDistress, p.EmpireDistance, p.Timed, p.FoodConsumed, p.FoodDelta} {
		if math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > 1<<53 {
			return fmt.Errorf("nonfinite/unbounded native city cache")
		}
	}
	if err := validateNativeCitySize(city, runtime); err != nil {
		return err
	}
	if err := validateNativeCitySlavery(city); err != nil {
		return err
	}
	if err := validateNativeCityGoods(p.Goods, runtime); err != nil {
		return err
	}
	if err := validateNativeCityGoodDistances(p.GoodDistances, runtime); err != nil {
		return err
	}
	if err := validateNativeCityInfection(state, city, runtime); err != nil {
		return err
	}
	if p.ProductionKnown && (!nativeCityInfectionEnabled(runtime) || p.Infection == nil) {
		return fmt.Errorf("unbound native source production certification")
	}
	if p.Ecology != nil && !nativePipeline(runtime) {
		return fmt.Errorf("unbound native ecology")
	}
	if p.ManualSaleTurn != nil && (!nativePipeline(runtime) || *p.ManualSaleTurn < p.CreatedTurn || *p.ManualSaleTurn > state.Phase.Turn) {
		return fmt.Errorf("invalid native manual sale turn")
	}
	if p.Capital != nil && !nativePipeline(runtime) {
		return fmt.Errorf("unbound native capital cost")
	}
	if err := validateNativeCapitalCost(state, city); err != nil {
		return err
	}
	if err := read.validateNativeCityPreProduction(city); err != nil {
		return err
	}
	if err := read.validateNativeSourceCityCollection(city); err != nil {
		return err
	}
	if err := read.validateNativeCityTurnState(city); err != nil {
		return err
	}
	return validateNativeCityEcology(state, city)
}

func initializeNativeCityEconomy(state *State, cityID string, runtime *rules.RuntimeRules) error {
	return initializeNativeCityEconomyContext(context.Background(), state, cityID, runtime)
}

func initializeNativeCityEconomyContext(ctx context.Context, state *State, cityID string, runtime *rules.RuntimeRules, birthSources ...*Sources) error {
	if ctx == nil || state == nil {
		return fmt.Errorf("native city constructor requires state/context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if runtime == nil || runtime.NativeEconomy == nil {
		return nil
	}
	if state.NativeSourcePreflight || state.NativePhysicalOrderError != nil {
		return ErrNativeSourceFrameUnavailable
	}
	city, ok := cityByID(*state, cityID)
	if !ok || city.NativeEconomy != nil {
		return fmt.Errorf("native economy constructor requires fresh city")
	}
	if city.Population == 0 && runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		for kind, count := range city.Specialists {
			if !supportedSpecialist(kind) || count != 0 {
				return fmt.Errorf("source city constructor0 requires zero specialist slots")
			}
		}
	}
	difficulty := runtime.DifficultyEffects()
	if difficulty == nil {
		return ErrNativeEconomyUnavailable
	}
	if runtime.NativeEconomy.Version == rules.NativeEconomyVersionV2 {
		nation := nationForID(state, nationForPlayer(*state, city.OwnerID))
		if nation == nil || nation.NativeEconomy == nil {
			return ErrNativeEconomyUnavailable
		}
		if err := validateNativeNationEconomy(*state, *nation, runtime); err != nil {
			return err
		}
		if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && nativePipeline(runtime) {
			if nation.NativeEconomy.CapitalIdentity == nil {
				return fmt.Errorf("source city birth requires actual capital constructor history")
			}
			if nation.NativeEconomy.CapitalIdentity.FirstCity {
				if _, err := firstNativeCapitolBuilding(runtime); err != nil {
					return err
				}
			}
		}
	}
	// Constructor preparation can call borrowed cancellation methods. Retain
	// owned bytes of its full data dependencies, never an admission decision.
	// This rare birth boundary must not publish stale goods/history after a
	// callback replaces the canonical root or mutates the supplied runtime.
	birthSnapshot, err := nativeWorldRuntimeSnapshot(*state, runtime)
	if err != nil {
		return err
	}
	tradeBirth, err := prepareNativeTradeCityBirth(*state, *city, runtime)
	if err != nil {
		return err
	}
	goods, err := freshNativeCityGoods(*state, *city, runtime)
	if err != nil {
		return err
	}
	var placedSize *NativeCitySizeState
	var placedFog []FogObservation
	if city.Population == 0 && runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		if len(runtime.NativeEconomy.Sizes) == 0 || state.Topology != nil && state.Topology.Validate() != nil {
			return ErrNativeEconomyUnavailable
		}
		// Prepare the Place footprint separately from object discovery; it is
		// published only when this constructor can establish actual placement.
		placedSize = &NativeCitySizeState{Version: NativeCitySizeVersion, VisionAdded: true, VisionRadius: runtime.NativeEconomy.Sizes[0].VisionRadius}
		placed := *city
		placed.NativeEconomy = &NativeCityEconomyState{Size: placedSize}
		fogTrial := *state
		fogTrial.Fog = append([]FogObservation(nil), state.Fog...)
		if state.Topology != nil {
			if err := addNativeCityVisionExploration(ctx, &fogTrial, placed); err != nil {
				return err
			}
		}
		placedFog = fogTrial.Fog
	}
	var goodDistances *NativeCityGoodDistances
	var foundingTiles []Tile
	if runtime.NativeGoods != nil && runtime.NativeCellObjectsVersion == rules.NativeCellObjectsVersion {
		if state.NativeSourcePreflight {
			return fmt.Errorf("probe cannot construct city good distances")
		}
		founding, err := prepareNativeCityFoundingCell(ctx, *state, *city, runtime)
		if err != nil {
			return err
		}
		finder, err := PrepareNativeGoodDistances(ctx, founding)
		if err != nil {
			return err
		}
		distances, err := finder.Find(ctx, city.TileID)
		if err != nil {
			return err
		}
		goodDistances = &NativeCityGoodDistances{Version: NativeCityGoodDistancesVersion, Distances: distances}
		foundingTiles = founding.Tiles
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	currentSnapshot, err := nativeWorldRuntimeSnapshot(*state, runtime)
	if err != nil {
		return err
	}
	if state.NativeSourcePreflight || state.NativePhysicalOrderError != nil {
		return ErrNativeSourceFrameUnavailable
	}
	if !bytes.Equal(birthSnapshot, currentSnapshot) {
		return fmt.Errorf("native city constructor dependencies changed")
	}
	// Equal world data may still reside in entirely new owned slices.
	city, ok = cityByID(*state, cityID)
	if !ok || city.NativeEconomy != nil {
		return fmt.Errorf("native city constructor lost fresh city")
	}
	if foundingTiles != nil {
		state.Tiles = foundingTiles
	}
	if tradeBirth != nil {
		state.NativeTradeRoutes = tradeBirth
	}
	city.NativeEconomy = &NativeCityEconomyState{Goods: goods, GoodDistances: goodDistances, Version: runtime.NativeEconomy.Version, OwnerID: city.OwnerID, CityID: city.ID, RulesHash: state.Rules.ContentHash, CreatedTurn: state.Phase.Turn, Turn: state.Phase.Turn, Happiness: float64(difficulty.BaseContentment)}
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		city.NativeEconomy.Federal = &NativeCityFederalFlags{Version: nativeCityFederalFlagsVersion, Military: true, Materials: true}
		city.NativeEconomy.TurnState = newNativeCityTurnState(city.ID)
		if len(birthSources) > 0 && birthSources[0] != nil && !nativePhysicalCityBirthBound(state, city, runtime, birthSources[0]) {
			return ErrNativeSourceFrameUnavailable
		}
		initializeNativeCityVisionAtBirth(state, city, runtime, birthSources...)
		if len(birthSources) > 0 && birthSources[0] != nil && city.NativeEconomy.Vision == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	if city.Population == 0 && runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		// CityData starts at size 0. At a supported placed birth, Place has
		// already added terrain sight at that size's radius before MakePop.
		// A detached constructor without a joined Place retains no such proof.
		if city.NativeEconomy.Vision != nil && state.Topology != nil {
			city.NativeEconomy.Size = placedSize
			state.Fog = placedFog
		} else {
			city.NativeEconomy.Size = &NativeCitySizeState{Version: NativeCitySizeVersion}
		}
	}
	if city.Specialists["POP_SLAVE"] == 0 {
		// Actual fresh cache construction, not inference/repair when loading an old
		// city with missing history. Existing slaves without origins stay unknown.
		city.NativeEconomy.Slavery = &NativeCitySlaveryState{Version: NativeCitySlaveryVersion}
	}
	initializeNativeCityInfection(state, city, runtime)
	if nativeWorldEcologyEnabled(runtime) {
		nation := nationForID(state, nationForPlayer(*state, city.OwnerID))
		nation.MaxCityCount = max(nation.MaxCityCount, ownedCityCount(*state, city.OwnerID))
	}
	if nativePipeline(runtime) {
		appendNativeOwnedCity(state, city.OwnerID, city.ID)
		if state.NativePhysicalOrderError != nil {
			return state.NativePhysicalOrderError
		}
		city.StarvationTurns = runtime.NativeEconomy.PipelineConstants.BaseStarvationProtection
		city.NativeEconomy.Capital = &NativeCapitalCostState{Version: NativeCapitalCostVersion, OwnerID: city.OwnerID, CityID: city.ID, RulesHash: state.Rules.ContentHash, Turn: state.Phase.Turn}
		city.NativeEconomy.Ecology = &NativeCityEcologyState{Version: NativeCityEcologyVersion, OwnerID: city.OwnerID, CityID: city.ID, RulesHash: state.Rules.ContentHash, Turn: state.Phase.Turn}
	}
	// Founding/starting-age and first-capital grants precede this actual
	// insertion boundary. Register their complete built mask exactly once;
	// launches consume satellite bits just like ordinary source production.
	if err := recordNativeGaiaCityBuildingsChange(state, city, 1, runtime); err != nil {
		return err
	}
	return nil
}

// Conservative JSON-data dependency snapshot for rare owned construction/event
// trials. It is not validation, a permission seal or a hot-path authority cache.
// Callers separately retain/check private traces, preflight and physical denial.
func nativeWorldRuntimeSnapshot(state State, runtime *rules.RuntimeRules) ([]byte, error) {
	return json.Marshal(struct {
		World     State
		Runtime   *rules.RuntimeRules
		Preflight bool
	}{state, runtime, state.NativeSourcePreflight})
}

type NativeCityEconomicResult struct {
	ProductionKnown                                                                                                                          bool
	ProducedFood, GrossProduction, NetProduction, GrossGold, NetGold, Science, Wages, Upkeep, RouteGold, ConvertedGold, FranchiseLoss, Value int
	FoodConsumed, FoodDelta, Happiness, NextCrime                                                                                            float64
	GrowthRate                                                                                                                               int
	FranchiseOwnerID                                                                                                                         string
	HappinessKnown                                                                                                                           bool
	Unavailable                                                                                                                              []string
	cache                                                                                                                                    NativeCityEconomyState
}

func (r NativeCityEconomicResult) State() *NativeCityEconomyState {
	if !r.HappinessKnown || !r.ProductionKnown {
		return nil
	}
	next := r.cache
	next.ProductionKnown = r.ProductionKnown && next.Infection != nil
	next.Evaluated = true
	next.RouteGold = r.RouteGold
	next.ProducedFood = r.ProducedFood
	next.GrossProduction = r.GrossProduction
	next.NetProduction = r.NetProduction
	next.GrossGold = r.GrossGold
	next.NetGold = r.NetGold
	next.Science = r.Science
	next.ConvertedGold = r.ConvertedGold
	next.FoodConsumed = r.FoodConsumed
	next.FoodDelta = r.FoodDelta
	next.Happiness = r.Happiness
	next.Crime = r.NextCrime
	next.GrowthRate = r.GrowthRate
	next.Value = r.Value
	return cloneNativeCityEconomy(&next)
}
func (r NativeCityEconomicResult) Yield() Yield {
	return Yield{Food: r.ProducedFood, Production: r.NetProduction, Gold: r.NetGold, Science: r.Science}
}

// NativeEconomicInspector stays canonical-side, like Inspector. It returns only
// authorized own city facts. Prepared coordinate/static indexes are reused for
// all absolute candidates; neither State nor this object is controller input.
type NativeEconomicInspector struct {
	collected          map[string]Yield // actual source CityData totals at a bound city callback only
	actualSupport      map[string]nativeSupportResult
	live               *nativeAnnualContext
	state              State
	runtime            *rules.RuntimeRules
	coordinates        map[[2]int]Tile
	cities             map[string]int
	centers            map[string]Tile
	overlays           map[string][]TileOverlay
	effectiveTerrain   map[string]string
	buildings, wonders map[string]rules.NativeEconomyAsset
	effectsMu          sync.Mutex
	ownUnits           map[string][]Unit
	unitPositions      map[string]Tile
	peace              map[string]nativeOwnPeaceTerms
	effects            map[string]nativeEconomicEffects
}

func NewNativeEconomicInspector(state State) (*NativeEconomicInspector, error) {
	return NewNativeEconomicInspectorContext(context.Background(), state)
}

// NewNativeEconomicInspectorContext prepares owned immutable indices. A failed
// or cancelled build returns no inspector and never publishes partial maps.
func NewNativeEconomicInspectorContext(ctx context.Context, state State) (*NativeEconomicInspector, error) {
	if ctx == nil {
		return nil, fmt.Errorf("native inspector requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	return newNativeEconomicInspectorContext(ctx, state, runtime, nil)
}
func newNativeEconomicInspector(state State, runtime *rules.RuntimeRules, coordinates map[[2]int]Tile) (*NativeEconomicInspector, error) {
	return newNativeEconomicInspectorContext(context.Background(), state, runtime, coordinates)
}
func newNativeEconomicInspectorContext(ctx context.Context, state State, runtime *rules.RuntimeRules, coordinates map[[2]int]Tile) (*NativeEconomicInspector, error) {
	return prepareNativeEconomicInspector(ctx, state, runtime, coordinates, nil)
}

func prepareNativeEconomicInspector(ctx context.Context, state State, runtime *rules.RuntimeRules, coordinates map[[2]int]Tile, annual *nativeAnnualContext) (*NativeEconomicInspector, error) {
	if ctx == nil {
		return nil, fmt.Errorf("native inspector requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if runtime == nil || runtime.NativeEconomy == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if err := rules.ValidateNativeEconomy(*runtime); err != nil {
		return nil, err
	}
	if err := validateNativeHappinessTimerScopesContext(ctx, state, runtime); err != nil {
		return nil, err
	}
	if annual != nil {
		// The annual reader uses its live offsets for both reads and writes;
		// an independent coordinate -> Tile snapshot would never be read.
		annual.initTileIndex(len(state.Tiles))
		for n, tile := range state.Tiles {
			if _, duplicate := annual.tileIndices[[2]int{tile.X, tile.Y}]; duplicate {
				return nil, fmt.Errorf("duplicate native economic cell")
			}
			annual.indexTile(n, tile)
		}
	} else if coordinates == nil {
		coordinates = map[[2]int]Tile{}
		for _, tile := range state.Tiles {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			key := [2]int{tile.X, tile.Y}
			if _, duplicate := coordinates[key]; duplicate {
				return nil, fmt.Errorf("duplicate native economic cell")
			}
			coordinates[key] = tile
		}
	}
	out := &NativeEconomicInspector{state: state, runtime: runtime, coordinates: coordinates, cities: map[string]int{}, buildings: map[string]rules.NativeEconomyAsset{}, wonders: map[string]rules.NativeEconomyAsset{}, effects: map[string]nativeEconomicEffects{}, centers: map[string]Tile{}, overlays: map[string][]TileOverlay{}, effectiveTerrain: map[string]string{}, ownUnits: map[string][]Unit{}, unitPositions: map[string]Tile{}, peace: map[string]nativeOwnPeaceTerms{}}
	wanted := map[string]string{}
	unitTiles := map[string]bool{}
	for _, unit := range state.Units {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if unit.TransportID == "" && !unit.InSpace {
			out.ownUnits[unit.OwnerID] = append(out.ownUnits[unit.OwnerID], unit)
			unitTiles[unit.TileID] = true
		} else if unit.InSpace {
			a, _ := armyByID(&state, unit.ArmyID)
			if sourceOrbitalMember(state, unit, a) {
				unitTiles[a.NativeBegin.LaunchTileID] = true
			}
		}
	}
	for n, city := range state.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out.cities[city.ID] = n
		wanted[city.TileID] = city.ID
	}
	for _, tile := range state.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if city, ok := wanted[tile.ID]; ok {
			out.centers[city] = tile
		}
		if unitTiles[tile.ID] {
			out.unitPositions[tile.ID] = tile
		}
	}
	seenOverlay := map[string]bool{}
	for _, overlay := range state.Overlays {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !seenOverlay[overlay.TileID] {
			seenOverlay[overlay.TileID] = true
			if overlay.Kind == "terraform" && overlay.Remaining == 0 {
				out.effectiveTerrain[overlay.TileID] = overlay.TargetTerrain
			}
		}
		if overlay.Kind == "improvement" && overlay.Remaining == 0 {
			out.overlays[overlay.TileID] = append(out.overlays[overlay.TileID], overlay)
		}
	}
	for _, a := range runtime.NativeEconomy.Buildings {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out.buildings[a.ID] = a
	}
	for _, a := range runtime.NativeEconomy.Wonders {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out.wonders[a.ID] = a
	}
	return out, nil
}

func nativeInt(value float64) (int, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < math.MinInt32 || value > math.MaxInt32 {
		return 0, fmt.Errorf("native economic integer exceeds source range")
	}
	return int(value), nil
}
func nativeStep(value float64, err *error) int {
	if *err != nil {
		return 0
	}
	next, e := nativeInt(value)
	if e != nil {
		*err = e
	}
	return next
}

func (i *NativeEconomicInspector) City(ctx context.Context, cityID, actor string, counts map[string]int, social *EconomicSocialSettings) (*NativeCityEconomicResult, error) {
	if ctx == nil {
		return nil, fmt.Errorf("native forecast requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	n, ok := i.cities[cityID]
	if !ok || i.state.Cities[n].OwnerID != actor {
		return nil, nil
	}
	city := i.state.Cities[n]
	if city.NativeEconomy == nil {
		return nil, nil
	}
	if err := validateNativeCityEconomy(i.state, city, i.runtime); err != nil {
		return nil, err
	}
	nation := nationForID(&i.state, nationForPlayer(i.state, actor))
	if nation == nil || nation.Workday == nil || nation.Wages == nil || nation.Rations == nil || nation.SciencePercent == nil {
		return nil, nil
	}
	for _, effect := range city.Effects {
		switch effect.Kind {
		case EffectWatchful, EffectInjunction, EffectCapitol, EffectFranchise, EffectTemporaryFullHappiness, EffectHappiness:
		default:
			return nil, fmt.Errorf("unsupported active native city effect %s", effect.Kind)
		}
	}
	if counts != nil {
		if _, err := conservedPopulation(city, counts); err != nil {
			return nil, err
		}
		city.Specialists = cloneIntMap(counts)
	}
	workers, err := conservedPopulation(city, city.Specialists)
	if err != nil {
		return nil, err
	}
	workers -= city.Specialists["POP_SLAVE"]
	settings := EconomicSocialSettings{Workday: *nation.Workday, Wages: *nation.Wages, Rations: *nation.Rations}
	if social != nil {
		settings = *social
	}
	for _, v := range []int{settings.Workday, settings.Wages, settings.Rations} {
		if v < -2 || v > 2 {
			return nil, fmt.Errorf("invalid native social setting")
		}
	}
	var government map[string]float64
	for _, g := range i.runtime.NativeEconomy.Governments {
		if g.ID == nation.GovernmentID {
			government = g.Values
			break
		}
	}
	if government == nil {
		return nil, nil
	}
	effects, err := i.cityEffects(city, *nation)
	if err != nil {
		return nil, err
	}
	basis, err := i.collect(ctx, city, workers)
	if err != nil {
		return nil, err
	}
	specialists := i.specialists(*nation)
	c := i.runtime.NativeEconomy.Constants
	result := &NativeCityEconomicResult{GrossGold: basis.Gold, ProductionKnown: true, cache: *city.NativeEconomy}
	result.cache.Turn = i.state.Phase.Turn
	result.cache.ConvertedToPlayerID = city.ConvertedToPlayerID
	// citydata.h declares gross/produced food DOUBLE. Preserve the building
	// fraction until the separate source wonder-int and government-ceil steps.
	// Food crime uses FLOOR, unlike production's ceil loss.
	grossFood := float64(basis.Food)
	grossFood += float64(basis.Food) * effects.food
	grossFood += float64(nativeStep(math.Ceil(grossFood*effects.wonderFood*.01), &err))
	grossFood += float64(nativeStep(float64(city.Specialists["POP_FARMER"]*specialists[1]), &err))
	food := nativeStep(math.Ceil(grossFood*government["FoodCoef"]), &err)
	food -= max(0, nativeStep(math.Floor(float64(food)*city.NativeEconomy.Crime), &err))
	result.ProducedFood = food
	result.FoodConsumed = float64(city.Population-city.Specialists["POP_SLAVE"]) * (float64(settings.Rations)*c.UnitRations + c.BaseRations)
	result.FoodDelta = float64(food) - result.FoodConsumed
	workday := -float64(settings.Workday)*c.UnitWorkday + c.BaseWorkday
	production := nativeStep(math.Ceil(float64(basis.Production)*workday), &err)
	production += nativeStep(math.Ceil(float64(production)*effects.production), &err)
	production += nativeStep(math.Ceil(float64(production)*effects.featProduction*.01), &err)
	production += nativeStep(math.Ceil(float64(production)*effects.wonderProduction*.01), &err)
	production = nativeStep(math.Ceil(float64(production)*government["ProductionCoef"]), &err)
	production += nativeStep(float64(city.Specialists["POP_LABORER"]*specialists[2]), &err)
	if nativeCityInfectionEnabled(i.runtime) {
		if city.NativeEconomy.Infection == nil {
			result.ProductionKnown = false
			result.Unavailable = append(result.Unavailable, "missing native raw bio infection history")
			production = 0
		} else if city.NativeEconomy.Infection.BioTurns > 0 {
			production -= nativeStep(math.Ceil(float64(production)*c.BioInfectionProductionCoef), &err)
		}
	}
	result.GrossProduction = production
	production -= max(0, nativeStep(math.Ceil(float64(production)*city.NativeEconomy.Crime), &err))
	result.FranchiseOwnerID = cityFranchiseOwnerID(city)
	if result.FranchiseOwnerID != "" {
		result.FranchiseLoss = nativeStep(math.Ceil(float64(production)*c.FranchiseEffect), &err)
		production -= result.FranchiseLoss
	}
	result.NetProduction = production
	wage := nativeStep(float64(settings.Wages)*c.UnitWages+c.BaseWages, &err)
	result.Wages = nativeStep(float64(wage*(city.Population-city.Specialists["POP_SLAVE"])), &err)
	result.Upkeep = effects.upkeep
	trade := basis.Gold - result.Wages - result.Upkeep
	// Source shortage/sale callbacks are not approximated by clamping a forecast.
	if actual, known := i.actualSupport[city.ID]; known {
		trade = actual.Trade
	} else if trade < 0 && !nativePipeline(i.runtime) {
		return nil, fmt.Errorf("native wage/building shortfall callbacks unsupported")
	}

	percent := nationSciencePercent(*nation, maxSciencePercentForNation(*nation))
	science := nativeStep(math.Ceil(float64(max(0, trade))*float64(percent)/100), &err)
	trade -= science
	science += nativeStep(math.Ceil(float64(science)*effects.science), &err)
	science += nativeStep(math.Ceil(float64(science)*effects.wonderKnowledge*.01), &err)
	// CityData::GetScienceFromPops applies the bonus-only science path BEFORE
	// actual scientist citizens, then SplitScience applies final crime/government.
	popScience := nativeStep((effects.localScientists+effects.wonderSpecialists)*float64(specialists[4]), &err)
	popScience += nativeStep(effects.sciencePerPop*float64(city.Population-city.Specialists["POP_SLAVE"]), &err)
	popScience += nativeStep(float64(popScience)*effects.science, &err)
	popScience = nativeStep(float64(popScience)*government["KnowledgeCoef"], &err)
	popScience += nativeStep(float64(popScience)*effects.wonderKnowledge*.01, &err)
	popScience += nativeStep(float64(city.Specialists["POP_SCIENTIST"]*specialists[4]), &err)
	science += popScience
	science -= nativeStep(math.Ceil(float64(science)*city.NativeEconomy.Crime), &err)
	result.Science = nativeStep(math.Ceil(float64(science)*government["KnowledgeCoef"]), &err)
	if trade > 0 {
		trade += nativeStep(float64(trade)*effects.commerce, &err)
		trade += nativeStep(float64(trade)*effects.featCommerce*.01, &err)
	}
	trade += nativeStep(float64(effects.goldPerCitizen*city.Population+city.Specialists["POP_MERCHANT"]*specialists[3]), &err)
	for _, route := range i.state.TradeRoutes {
		if route.SourceCityID != city.ID {
			continue
		}
		pirated, e := nativeEconomicRoutePirated(i.state, i.runtime, route.PiratingArmyID)
		if e != nil {
			return nil, e
		}
		if !pirated {
			if route.Gold < 0 {
				return nil, fmt.Errorf("invalid native trade receipt")
			}
			result.RouteGold += route.Gold
		}
	}
	if nativeSocialPolicySelected(i.runtime) {
		var e error
		result.RouteGold, e = nativeSocialTradeGold(result.RouteGold, effects.localTradeMultiplier)
		if e != nil {
			return nil, e
		}
	} else {
		result.RouteGold += nativeStep(float64(result.RouteGold)*effects.localTradeMultiplier*.01, &err)
	}
	trade += result.RouteGold
	if trade > 0 {
		trade = nativeStep(float64(trade)*government["GoldCoef"], &err)
	}
	if city.ConvertedToPlayerID != "" {
		factor := c.ClericConversionFactor
		switch city.ConvertedBy {
		case "cleric":
		case "televangelist":
			if effects.doubleTelevangelists {
				factor = c.TelevangelistConversionFactor
			}
		default:
			return nil, fmt.Errorf("unsupported native conversion origin")
		}
		result.ConvertedGold = max(1, nativeStep(float64(trade)*factor, &err))
		trade -= result.ConvertedGold
	}
	trade -= max(0, nativeStep(float64(trade)*city.NativeEconomy.Crime, &err))
	result.NetGold = trade
	if err != nil {
		return nil, err
	}
	result.GrowthRate, err = i.growth(city, result.FoodDelta, effects)
	if err != nil {
		return nil, err
	}
	if result.ProductionKnown {
		result.Value = nativeStep(float64(effects.value+result.NetProduction+result.NetGold+result.RouteGold), &err)
	}
	if err != nil {
		return nil, err
	}
	result.Happiness, result.NextCrime, result.cache, err = i.happiness(ctx, city, *nation, settings, government, effects, result.cache, false)
	if err != nil {
		result.Unavailable = append(result.Unavailable, err.Error())
	} else {
		result.HappinessKnown = true
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (i *NativeEconomicInspector) specialists(nation Nation) [5]int {
	var result [5]int
	known := map[string]bool{"": true}
	for _, id := range nation.Advances {
		known[id] = true
	}
	for _, p := range i.runtime.NativeEconomy.Pops {
		if !known[p.EnableAdvance] {
			continue
		}
		for n, v := range [5]int{p.Happiness, p.Food, p.Production, p.Commerce, p.Science} {
			if v > result[n] {
				result[n] = v
			}
		}
	}
	return result
}
func (i *NativeEconomicInspector) collect(ctx context.Context, city City, workers int) (Yield, error) {
	if basis, known := i.collected[city.ID]; known {
		return basis, nil
	}
	if i.live != nil {
		if basis, known := i.live.collected[city.ID]; known {
			return basis, nil
		}
	}
	rings, err := i.terrainCollectionRings(city, workers)
	if err != nil {
		return Yield{}, err
	}
	fullRadius, partRadius, radius, ratio := rings.fullRadius, rings.partialRadius, rings.radius, rings.ratio
	center, ok := i.centers[city.ID]
	if !ok {
		return Yield{}, fmt.Errorf("native city center missing")
	}
	fullYield, partYield := Yield{}, Yield{}
	seen := map[string]bool{}
	for dy := -radius; dy <= radius; dy++ {
		if err := ctx.Err(); err != nil {
			return Yield{}, err
		}
		for dx := -radius; dx <= radius; dx++ {
			point, valid := i.state.coordinate(center.X+dx, center.Y+dy)
			if !valid {
				continue
			}
			tile, ok := i.tileAt(point)
			if !ok || seen[tile.ID] || tile.InfluenceCityID != city.ID {
				continue
			}
			seen[tile.ID] = true
			x, y := i.state.TileDelta(center, tile)
			distance := x*x + y*y
			if distance > fullRadius && !(partRadius > 0 && distance <= partRadius) {
				continue
			}
			// Native cells use ordinary pre-policy terrain/river/improvement output;
			// no legacy per-city center free resource is added a second time.
			output, err := i.cellYield(tile, tile.ID == city.TileID)
			if err != nil {
				return Yield{}, err
			}
			if distance <= fullRadius {
				fullYield = addYield(fullYield, output)
			} else {
				partYield = addYield(partYield, output)
			}
		}
	}
	if city.Rioting {
		fullYield.Gold = 0
		partYield.Gold = 0
	}
	err = nil
	result := Yield{Food: nativeStep(float64(fullYield.Food)+math.Ceil(ratio*float64(partYield.Food)), &err), Production: nativeStep(float64(fullYield.Production)+math.Ceil(ratio*float64(partYield.Production)), &err), Gold: nativeStep(float64(fullYield.Gold)+math.Ceil(ratio*float64(partYield.Gold)), &err)}
	return result, err
}
