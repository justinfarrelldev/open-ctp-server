package engine

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Inspector reuses the game's pinned rules for read-only display calculations.
// It is canonical-side only: callers MUST gate Tile reads by current visibility.
// Remembered display facts belong in FogObservation, never in a new hidden read.
type Inspector struct {
	boardingOnce    sync.Once
	boarding        *boardingFrame
	boardingErr     error
	researchRatesMu sync.Mutex
	researchRates   map[string]researchRateResult
	// Per-snapshot read-only legacy tile rule cohorts, built only by spatial reads.
	ruleCohortsOnce          sync.Once
	ruleCities               map[string]int
	ruleOverlays             map[string][]TileOverlay
	productionCandidatesOnce sync.Once
	productionCandidates     []string
	currentYieldsMu          sync.Mutex
	currentYields            map[string]Yield
	nativeUnitSubjectsOnce   sync.Once
	nativeFoundingUnits      map[string]string
	nativeSingletonUnits     map[string]string
	nativeEconomyMu          sync.Mutex
	nativeEconomy            *NativeEconomicInspector
	state                    State
	runtime                  *rules.RuntimeRules
	controllerPin            *RulesPin // owned exact preparation key, optional controller scope only
	inspectionTilesMu        sync.RWMutex
	inspectionTiles          map[string]int
	coordinatesMu            sync.RWMutex
	coordinates              map[[2]int]Tile
	coordinateFirstTiles     map[string]int
	cities                   map[string]int
	playerBuildMu            sync.Mutex
	playerBuild              map[string]*playerUnitBuildFacts
}

// NewInspector compiles the same pinned runtime used by command execution once.
func NewInspector(state State) (*Inspector, error) {
	return NewInspectorContext(context.Background(), state)
}

// NewInspectorContext prepares one immutable canonical-side inspection index.
// Reuse it for a whole bounded search; never rebuild it for each candidate.
func NewInspectorContext(ctx context.Context, state State) (*Inspector, error) {
	return newInspectorContext(ctx, state, false)
}

// NewInspectorContextWithControllerRules additionally owns the exact static pin
// used during construction. Context callbacks may mutate borrowed pin bytes;
// controller metadata must verify that key before reusing any prepared graph.
func NewInspectorContextWithControllerRules(ctx context.Context, state State) (*Inspector, error) {
	return newInspectorContext(ctx, state, true)
}

func newInspectorContext(ctx context.Context, state State, captureControllerPin bool) (*Inspector, error) {
	if ctx == nil {
		return nil, fmt.Errorf("inspection preparation requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var controllerPin *RulesPin
	if captureControllerPin {
		pin := state.Rules
		pin.Definitions = append([]byte(nil), state.Rules.Definitions...)
		controllerPin = &pin
	}
	runtime, err := readOnlyRuntimeForState(state)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return inspectorWithRuntime(ctx, state, runtime, controllerPin)
}

func inspectorWithRuntime(ctx context.Context, state State, runtime *rules.RuntimeRules, controllerPin *RulesPin) (*Inspector, error) {
	cities := make(map[string]int, len(state.Cities))
	for index, city := range state.Cities {
		if index%256 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if _, exists := cities[city.ID]; !exists {
			cities[city.ID] = index
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &Inspector{state: state, runtime: runtime, cities: cities, controllerPin: controllerPin}, nil
}

// Nonspatial quotes must not index every map cell. Prepare immutable neighbor
// geometry only when river/native-economy inspection actually needs it. Build
// outside the lock: contexts are callbacks and cancelled partial maps must not
// poison subsequent callers or be published to concurrent readers.
func (i *Inspector) coordinateIndex(ctx context.Context) (map[[2]int]Tile, error) {
	if ctx == nil {
		return nil, fmt.Errorf("coordinate indexing requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	i.coordinatesMu.RLock()
	cached := i.coordinates
	i.coordinatesMu.RUnlock()
	if cached != nil {
		return cached, nil
	}
	next := make(map[[2]int]Tile, len(i.state.Tiles))
	first := make(map[string]int, len(i.state.Tiles))
	for index, tile := range i.state.Tiles {
		if index%256 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		next[[2]int{tile.X, tile.Y}] = tile
		if _, known := first[tile.ID]; !known {
			first[tile.ID] = index
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	i.coordinatesMu.Lock()
	if i.coordinates == nil {
		i.coordinates = next
		i.coordinateFirstTiles = first
	} else {
		next = i.coordinates
	}
	i.coordinatesMu.Unlock()
	return next, nil
}

// PrepareTileInspections indexes only requested current tile handles for a batch
// of already-authorized reads. It does not grant visibility or body permission.
// A narrow quote retains no unrelated geometry. Unknown handles stay absent;
// unprepared reads keep their original lookup behavior. Immutable publication
// permits concurrent/disjoint preparation without borrowing the caller's IDs.
func (i *Inspector) PrepareTileInspections(ctx context.Context, ids []string) error {
	if ctx == nil {
		return fmt.Errorf("invalid tile inspection preparation")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Cache limits bound derived storage, never ordinary request availability.
	if len(ids) > 1<<20 {
		return nil
	}
	wanted := make(map[string]bool, len(ids))
	i.inspectionTilesMu.RLock()
	for _, id := range ids {
		if _, known := i.inspectionTiles[id]; !known {
			wanted[id] = true
		}
	}
	i.inspectionTilesMu.RUnlock()
	if len(wanted) == 0 {
		return ctx.Err()
	}
	next := make(map[string]int, len(wanted))
	for index, tile := range i.state.Tiles {
		if index%256 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		if wanted[tile.ID] {
			next[tile.ID] = index
			delete(wanted, tile.ID)
			if len(wanted) == 0 {
				break
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(next) == 0 {
		return nil
	}
	i.inspectionTilesMu.Lock()
	if len(i.inspectionTiles)+len(next) > 1<<20 {
		i.inspectionTilesMu.Unlock()
		return nil
	}
	joined := make(map[string]int, len(i.inspectionTiles)+len(next))
	for id, index := range i.inspectionTiles {
		joined[id] = index
	}
	for id, index := range next {
		joined[id] = index
	}
	i.inspectionTiles = joined
	i.inspectionTilesMu.Unlock()
	return nil
}
func (i *Inspector) inspectionTile(id string) (Tile, bool) {
	i.inspectionTilesMu.RLock()
	index, known := i.inspectionTiles[id]
	i.inspectionTilesMu.RUnlock()
	if known {
		return i.state.Tiles[index], true
	}
	return tileByID(i.state, id)
}

// tileRuleState prepares only the city/overlay inputs consumed by legacy located
// tile rules. FIRST city and overlay precedence, every completed improvement and
// original overlay order are retained. All other state remains unchanged. This is
// private read preparation, never a canonical trial, observer grant or knownness
// producer. Like the Inspector itself, its borrowed state is immutable for life.
// Native source validation MUST receive the original complete state instead.
func (i *Inspector) tileRuleState(tileID string) State {
	i.ruleCohortsOnce.Do(func() {
		if len(i.state.Cities) != 0 {
			i.ruleCities = make(map[string]int, len(i.state.Cities))
			for index, city := range i.state.Cities {
				if _, exists := i.ruleCities[city.TileID]; !exists {
					i.ruleCities[city.TileID] = index
				}
			}
		}
		if len(i.state.Overlays) != 0 {
			counts := make(map[string]int)
			for _, overlay := range i.state.Overlays {
				counts[overlay.TileID]++
			}
			// One owned backing buffer avoids per-cell geometric slice growth.
			// Full slice bounds keep an accidental append out of the next cohort.
			values := make([]TileOverlay, len(i.state.Overlays))
			i.ruleOverlays = make(map[string][]TileOverlay, len(counts))
			start := 0
			for id, count := range counts {
				i.ruleOverlays[id] = values[start : start : start+count]
				start += count
			}
			for _, overlay := range i.state.Overlays {
				i.ruleOverlays[overlay.TileID] = append(i.ruleOverlays[overlay.TileID], overlay)
			}
		}
	})
	scoped := i.state
	scoped.Cities = nil
	if index, known := i.ruleCities[tileID]; known {
		scoped.Cities = i.state.Cities[index : index+1]
	}
	scoped.Overlays = i.ruleOverlays[tileID]
	return scoped
}

// Native environment/history validation is deliberately NOT scoped: keep every
// full-state invariant and source cache check, even if legacy cohorts are ready.
func (i *Inspector) tileRuleMovementCost(tile Tile, scoped State) (int, bool) {
	if i.runtime != nil && i.runtime.NativeCellObjectsVersion == rules.NativeCellObjectsVersion {
		return terrainCostAtTile(i.state, i.runtime, tile)
	}
	return terrainCostAtTile(scoped, i.runtime, tile)
}

// CityNuclearProtection exposes only the owner's current effective protection
// marker (source SafeFromNukes). It does not disclose a foreign city's private
// buildings or assert the separate force-field/global nuclear-ban conditions.
func (i *Inspector) CityNuclearProtection(cityID, actor string) *bool {
	if i == nil || actor == "" {
		return nil
	}
	index, known := i.cities[cityID]
	if !known {
		return nil
	}
	city := i.state.Cities[index]
	if city.OwnerID != actor {
		return nil
	}
	protected := hasEffect(cityLocalEffects(i.state, city), EffectProtectFromNukes)
	return &protected
}

// TileYield is an inspectable tile's pre-city-policy output. All three values are
// explicit, including zero; nil TileInspection.Yields denotes unavailable data.
type TileYield struct {
	Food       int `json:"food"`
	Production int `json:"production"`
	Gold       int `json:"gold"`
}

// ObservedOverlay contains public art/inspection facts, not hidden effect rules.
type ObservedOverlay struct {
	Kind          string `json:"kind"`
	ImprovementID string `json:"improvement_id,omitempty"`
	Remaining     int    `json:"remaining,omitempty"`
}

// TileInspection is a last-observable snapshot. MovementCost is general terrain
// cost, not unit access, occupancy, domain legality or current enemy ZOC.
type TileInspection struct {
	RiverGeometry *RiverGeometry    `json:"river_geometry,omitempty"`
	Yields        *TileYield        `json:"yields,omitempty"`
	YieldContext  string            `json:"yield_context,omitempty"`
	MovementCost  *int              `json:"movement_cost,omitempty"`
	Pollution     int               `json:"pollution"`
	Overlays      []ObservedOverlay `json:"overlays,omitempty"`
}

// Tile returns only display facts derived from the actual effective engine rules.
// Unsupported yields/costs are absent, never invented zeroes or fresh fog values.
func (i *Inspector) Tile(tileID string) *TileInspection {
	tile, ok := i.inspectionTile(tileID)
	if !ok {
		return nil
	}
	result := &TileInspection{Pollution: tile.Pollution, YieldContext: "terrain", RiverGeometry: i.riverGeometry(tile)}
	scoped := i.tileRuleState(tileID)
	var yield Yield
	var err error
	if len(scoped.Cities) != 0 {
		result.YieldContext = "city-center"
		yield, err = cityTileYieldAtTile(scoped, tile, i.runtime)
	} else {
		yield, err = terrainYieldAtTile(scoped, tile, i.runtime)
	}
	if err == nil {
		result.Yields = &TileYield{Food: yield.Food, Production: yield.Production, Gold: yield.Gold}
	} else {
		result.YieldContext = ""
	}
	if cost, known := i.tileRuleMovementCost(tile, scoped); known {
		result.MovementCost = &cost
	}
	for _, overlay := range scoped.Overlays {
		if overlay.TileID == tileID {
			result.Overlays = append(result.Overlays, ObservedOverlay{Kind: overlay.Kind, ImprovementID: overlay.ImprovementID, Remaining: overlay.Remaining})
		}
	}
	sort.Slice(result.Overlays, func(a, b int) bool {
		left, right := result.Overlays[a], result.Overlays[b]
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		if left.ImprovementID != right.ImprovementID {
			return left.ImprovementID < right.ImprovementID
		}
		return left.Remaining < right.Remaining
	})
	return result
}

// EffectiveTerrain shares the actual overlay precedence with ordinary execution.
// Like Tile, this canonical-side getter requires the caller's visibility gate.
func (i *Inspector) EffectiveTerrain(tileID string) string {
	tile, known := i.inspectionTile(tileID)
	if !known {
		return ""
	}
	return effectiveTerrainAtTile(i.tileRuleState(tileID), tile)
}

// MovementCost uses execution's terrain/river/city/improvement calculation. It
// does not certify legality or reveal unit-specific obstacles.
func (i *Inspector) MovementCost(tileID string) *int {
	if i.runtime == nil || !i.runtime.Movement.Configured && i.runtime.NativeCellObjectsVersion != rules.NativeCellObjectsVersion {
		return nil
	}
	tile, known := i.inspectionTile(tileID)
	if !known {
		return nil
	}
	if cost, ok := i.tileRuleMovementCost(tile, i.tileRuleState(tileID)); ok {
		return &cost
	}
	return nil
}

// CityArt contains semantic observed facts. AgeID is the current owner's
// canonical age, not a guessed founder culture or client sprite recipe.
type CityArt struct {
	AgeID   string `json:"age_id,omitempty"`
	Capital bool   `json:"capital"`
}

// CityArt requires the same current-visibility gate as Tile. Stale cities must
// use their stored CityArt observation, including a nil legacy unknown.
func (i *Inspector) CityArt(cityID string) *CityArt {
	city, ok := cityByID(i.state, cityID)
	if !ok {
		return nil
	}
	art := &CityArt{Capital: hasEffect(cityEffects(i.state, *city), EffectCapitol)}
	if nation := nationForID(&i.state, nationForPlayer(i.state, city.OwnerID)); nation != nil {
		art.AgeID = nation.CurrentAgeID
	}
	return art
}

// CalendarDisplay is an authoritative year; localization/BC-AD formatting remain
// client presentation. Absent displays indicate no versioned timescale in the pin.
type CalendarDisplay struct {
	Version string `json:"version"`
	Turn    int    `json:"turn"`
	Year    int64  `json:"year"`
}

func (i *Inspector) Calendar() *CalendarDisplay {
	if i.runtime == nil {
		return nil
	}
	year, ok := i.runtime.Calendar.YearAtTurn(i.state.Phase.Turn)
	if !ok {
		return nil
	}
	return &CalendarDisplay{Version: "ctp2-timescale-v1", Turn: i.state.Phase.Turn, Year: year}
}

// RushBuyQuote is display-only. A cost is not an executable command field, and
// purchasing must still satisfy the service's expected revision and engine checks.
type RushBuyQuote struct {
	Revision int64  `json:"revision"`
	Status   string `json:"status"`
	Cost     *int   `json:"cost,omitempty"`
}

// RushBuy returns owner-only quotes using the exact execution calculation.
func (i *Inspector) RushBuy(cityID, actor string) *RushBuyQuote {
	city, ok := cityByID(i.state, cityID)
	if !ok || city.OwnerID != actor {
		return nil
	}
	nation := nationForID(&i.state, nationForPlayer(i.state, actor))
	if nation == nil {
		return nil
	}
	quote := &RushBuyQuote{Revision: i.state.Revision, Status: "empty-queue"}
	if city.PaidRush != nil {
		quote.Status = "paid"
		return quote
	}
	if len(city.Queue) == 0 {
		return quote
	}
	if city.PaidRush != nil {
		quote.Status = "paid"
		return quote
	}
	item := city.Queue[0]
	if item.Kind != ProductionUnit && item.Kind != ProductionBuilding && item.Kind != ProductionWonder {
		quote.Status = "not-rushable"
		return quote
	}
	if i.runtime != nil && i.runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		productionCost, cost, err := nativeSourceRushBuyPrice(&i.state, actor, city, i.runtime)
		if err != nil {
			quote.Status = "unavailable"
			return quote
		}
		quote.Cost = &cost
		quote.Status = "available"
		if city.StoredProduction >= productionCost {
			quote.Status = "completed"
		} else if nation.Gold < cost {
			quote.Status = "insufficient-gold"
		}
		return quote
	}
	price, known := observableProductionCost(i.state, actor, item, i.runtime)
	if !known {
		quote.Status = "unavailable"
		return quote
	}
	item.Cost = price
	cost := rushBuyCost(*city, item, rushBuyTypeCoefficient(i.state, actor, item, i.runtime))
	if cost < 1 && city.StoredProduction < item.Cost {
		// Execution rejects nonpositive prices for unfinished production, e.g.
		// overflow or an unrepresentably small coefficient. Never display a
		// negative purchase price or claim that this item is already funded.
		quote.Status = "unavailable"
		return quote
	}
	quote.Cost = &cost
	quote.Status = "available"
	if cost == 0 {
		quote.Status = "completed"
	} else if nation.Gold < cost {
		quote.Status = "insufficient-gold"
	}
	return quote
}
