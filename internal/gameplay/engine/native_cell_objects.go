package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type NativeCellObjectKind string

const (
	NativeCellObjectDBImprovement      NativeCellObjectKind = "db_improvement"
	NativeCellObjectTerrainImprovement NativeCellObjectKind = "terrain_improvement"
	NativeCellObjectTradeRoute         NativeCellObjectKind = "trade_route"
)

// The ONE mixed Cell::m_objects array. DB IDs name source records; the other
// kinds name actual canonical pool objects. Order is append/stable deletion,
// never ID sort. Installations are NOT Cell::m_objects entries in the source.
type NativeCellObject struct {
	Kind NativeCellObjectKind `json:"kind"`
	ID   string               `json:"id"`
}
type NativeCellObjects struct {
	Version   string             `json:"version"`
	RulesHash string             `json:"rules_hash"`
	TileID    string             `json:"tile_id"`
	Objects   []NativeCellObject `json:"objects"`
}

// Raw category fields on the EXISTING environment cache, not a second movement
// authority. These flags can be cleared without deleting retained DB identities.
type NativeCellCategories struct {
	Version         string `json:"version"`
	RoadLevel       uint8  `json:"road_level"`
	IrrigationLevel uint8  `json:"irrigation_level"`
	MineLevel       uint8  `json:"mine_level"`
	CanalTunnel     bool   `json:"canal_tunnel"`
	Installation    bool   `json:"installation"`
	HasImprovement  bool   `json:"has_improvement"`
}

func (p *NativeCellObject) UnmarshalJSON(raw []byte) error {
	type plain NativeCellObject
	var v plain
	if err := decodeNativeEconomyCache(raw, &v); err != nil {
		return err
	}
	*p = NativeCellObject(v)
	return nil
}
func (p *NativeCellObjects) UnmarshalJSON(raw []byte) error {
	if len(raw) > 8<<20 {
		return fmt.Errorf("native cell objects exceed byte bound")
	}
	type plain NativeCellObjects
	var v plain
	if err := decodeNativeEconomyCache(raw, &v); err != nil {
		return err
	}
	*p = NativeCellObjects(v)
	return nil
}
func (p *NativeCellCategories) UnmarshalJSON(raw []byte) error {
	type plain NativeCellCategories
	var v plain
	if err := decodeNativeEconomyCache(raw, &v); err != nil {
		return err
	}
	*p = NativeCellCategories(v)
	return nil
}
func cloneNativeCellObjects(p *NativeCellObjects) *NativeCellObjects {
	if p == nil {
		return nil
	}
	v := *p
	v.Objects = append([]NativeCellObject{}, p.Objects...)
	return &v
}
func cloneNativeCellCategories(p *NativeCellCategories) *NativeCellCategories {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// Prepared once for an owned ordinary body/Inspector snapshot. No full-state
// clone, rules compilation, or per-candidate world indexing takes place here.
type nativeCellObjectsContext struct {
	state           *State
	runtime         *rules.RuntimeRules
	tiles           map[string]int
	records         map[string]int
	routes          map[string]bool
	improvements    map[string]string
	terrainMovement map[string]rules.NativeMovementMask
	advances        map[string]map[string]bool
	cityTiles       map[string]bool
}

func prepareNativeCellObjects(state *State, runtime *rules.RuntimeRules) (*nativeCellObjectsContext, error) {
	return prepareNativeCellObjectContext(state, runtime, true)
}

// A full world scan already holds every row index. Only ID-based consumers
// need a reverse index; both paths must still reject duplicate tile IDs.
func prepareNativeCellObjectContext(state *State, runtime *rules.RuntimeRules, indexTiles bool) (*nativeCellObjectsContext, error) {
	if state == nil || runtime == nil || runtime.NativeCellObjectsVersion != rules.NativeCellObjectsVersion || runtime.NativePublicWorks == nil || runtime.NativeConnectivity == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if err := rules.ValidateNativePublicWorks(runtime.NativePublicWorks); err != nil {
		return nil, err
	}
	if runtime.NativeConnectivity.Version != rules.OriginalNativeConnectivityVersion {
		return nil, ErrNativeEconomyUnavailable
	}
	p := &nativeCellObjectsContext{state: state, runtime: runtime, records: make(map[string]int, len(runtime.NativePublicWorks.Records)), routes: make(map[string]bool, len(state.TradeRoutes)), improvements: make(map[string]string, len(state.Overlays)), terrainMovement: make(map[string]rules.NativeMovementMask, len(runtime.NativeConnectivity.Terrains))}
	p.cityTiles = make(map[string]bool, len(state.Cities))
	for _, city := range state.Cities {
		p.cityTiles[city.TileID] = true
	}
	p.advances = make(map[string]map[string]bool, len(state.Players))
	nations := make(map[string]Nation, len(state.Nations))
	for _, nation := range state.Nations {
		if _, exists := nations[nation.ID]; exists {
			return nil, fmt.Errorf("duplicate native nation")
		}
		nations[nation.ID] = nation
	}
	for _, player := range state.Players {
		nation, exists := nations[player.NationID]
		if !exists {
			return nil, fmt.Errorf("native player nation missing")
		}
		owned := make(map[string]bool, len(nation.Advances))
		for _, id := range nation.Advances {
			owned[id] = true
		}
		p.advances[player.ID] = owned
	}
	for i, r := range runtime.NativePublicWorks.Records {
		if r.ID == "" {
			return nil, ErrNativeEconomyUnavailable
		}
		if _, ok := p.records[r.ID]; ok {
			return nil, fmt.Errorf("duplicate native DB record")
		}
		p.records[r.ID] = i
	}
	for _, r := range runtime.NativeConnectivity.Terrains {
		if _, ok := p.terrainMovement[r.ID]; ok {
			return nil, fmt.Errorf("duplicate native terrain")
		}
		p.terrainMovement[r.ID] = r.Movement
	}
	for _, r := range state.TradeRoutes {
		if r.ID == "" || p.routes[r.ID] {
			return nil, fmt.Errorf("invalid native route pool")
		}
		p.routes[r.ID] = true
	}
	for _, r := range state.Overlays {
		if r.ID == "" {
			return nil, fmt.Errorf("invalid native improvement pool")
		}
		if _, ok := p.improvements[r.ID]; ok {
			return nil, fmt.Errorf("duplicate native improvement pool object")
		}
		if r.Kind == "improvement" {
			p.improvements[r.ID] = r.TileID
		}
	}
	if !indexTiles {
		return p, validateNativeCellIDs(state.Tiles)
	}
	p.tiles = make(map[string]int, len(state.Tiles))
	for i, tile := range state.Tiles {
		if _, ok := p.tiles[tile.ID]; ok || tile.ID == "" {
			return nil, fmt.Errorf("duplicate native cell")
		}
		p.tiles[tile.ID] = i
	}
	return p, nil
}
func validateNativeCellIDs(tiles []Tile) error {
	for i := range tiles {
		id := tiles[i].ID
		if id == "" {
			return fmt.Errorf("duplicate native cell")
		}
		if i > 0 && tiles[i-1].ID >= id {
			seen := make(map[string]bool, len(tiles))
			for j := range tiles {
				id := tiles[j].ID
				if seen[id] || id == "" {
					return fmt.Errorf("duplicate native cell")
				}
				seen[id] = true
			}
			break
		}
	}
	return nil
}

func validNativeCellObjectID(id string) bool {
	return id != "" && len(id) <= MaxAIPhysicalReferenceBytes && !strings.ContainsRune(id, 0)
}
func (p *nativeCellObjectsContext) cell(tileID string) (int, error) {
	i, ok := p.tiles[tileID]
	if !ok {
		return 0, ErrNativeEconomyUnavailable
	}
	return p.cellAt(i)
}
func (p *nativeCellObjectsContext) cellAt(i int) (int, error) {
	tile := p.state.Tiles[i]
	objects := tile.NativeCellObjects
	env := tile.NativeEnvironment
	if objects == nil || env == nil || env.Categories == nil || env.TerrainMoveCost == nil {
		return 0, ErrNativeEconomyUnavailable
	}
	if objects.Version != rules.NativeCellObjectsVersion || objects.RulesHash != p.state.Rules.ContentHash || objects.TileID != tile.ID || objects.Objects == nil || len(objects.Objects) > 1<<20 {
		return 0, fmt.Errorf("invalid native cell objects binding")
	}
	if err := validateSourceCellEnvironment(*p.state, tile); err != nil {
		return 0, err
	}
	c := env.Categories
	seen := map[NativeCellObject]bool{}
	improvement := false
	for _, object := range objects.Objects {
		if !validNativeCellObjectID(object.ID) || seen[object] {
			return 0, fmt.Errorf("invalid/duplicate native cell object")
		}
		seen[object] = true
		switch object.Kind {
		case NativeCellObjectDBImprovement:
			if _, ok := p.records[object.ID]; !ok {
				return 0, fmt.Errorf("native DB object missing source record")
			}
		case NativeCellObjectTradeRoute:
			if !p.routes[object.ID] {
				return 0, fmt.Errorf("native cell route missing pool object")
			}
		case NativeCellObjectTerrainImprovement:
			if p.improvements[object.ID] != tile.ID {
				return 0, fmt.Errorf("native cell improvement missing pool object")
			}
			improvement = true
		default:
			return 0, fmt.Errorf("unknown native cell object kind")
		}
	}
	if improvement != c.HasImprovement {
		return 0, fmt.Errorf("native cell object/cache mismatch")
	}
	return i, nil
}
func validateNativeCellObjects(state State) error {
	_, err := validateNativeCellObjectsPrepared(state, nil)
	return err
}

// complete is true only after every tile's object AND environment bindings
// were checked against a runtime with the selected connectivity mechanics.
func validateNativeCellObjectsPrepared(state State, prepared *stateValidationRules) (complete bool, err error) {
	present, categories := 0, false
	for _, t := range state.Tiles {
		if t.NativeCellObjects != nil {
			present++
		}
		categories = categories || t.NativeEnvironment != nil && (t.NativeEnvironment.Categories != nil || t.NativeEnvironment.TerrainMoveCost != nil)
	}
	if present == 0 && !categories {
		return false, nil
	} // genuine pre-constructor/old UNKNOWN
	if present != len(state.Tiles) || present == 0 {
		return false, fmt.Errorf("partial native cell history")
	}
	rt, err := validationRuntime(state, prepared, false)
	if err != nil {
		return false, err
	}
	p, err := prepareNativeCellObjectContext(&state, rt, false)
	if err != nil {
		return false, err
	}
	for i := range state.Tiles {
		if _, err := p.cellAt(i); err != nil {
			return false, err
		}
	}
	return true, nil
}

func prepareFreshNativeCellObjects(state State, runtime *rules.RuntimeRules) ([]*NativeCellObjects, error) {
	if runtime == nil || runtime.NativeCellObjectsVersion == "" {
		return nil, nil
	}
	if runtime.NativeCellObjectsVersion != rules.NativeCellObjectsVersion || len(state.Units) != 0 || len(state.Cities) != 0 || len(state.Overlays) != 0 || len(state.TradeRoutes) != 0 || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || state.RecalculatedTurn != 0 {
		return nil, fmt.Errorf("native cell objects require genuine empty world")
	}
	result := make([]*NativeCellObjects, len(state.Tiles))
	for i, t := range state.Tiles {
		if t.NativeCellObjects != nil {
			return nil, fmt.Errorf("native cell objects cannot backfill history")
		}
		result[i] = &NativeCellObjects{Version: rules.NativeCellObjectsVersion, RulesHash: state.Rules.ContentHash, TileID: t.ID, Objects: []NativeCellObject{}}
	}
	return result, nil
}

// InitializeNativeCellObjects is the genuine pre-object world constructor only.
// The full native economy world constructor initializes the same children itself;
// callers use ONE of those constructors, never initialize again on a loaded world.
func InitializeNativeCellObjects(state *State) error {
	if state == nil || state.NativeSourcePreflight {
		return ErrNativeEconomyUnavailable
	}
	rt, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if rt == nil || rt.NativeCellObjectsVersion != rules.NativeCellObjectsVersion {
		return ErrNativeEconomyUnavailable
	}
	objects, err := prepareFreshNativeCellObjects(*state, rt)
	if err != nil {
		return err
	}
	envs, err := prepareFreshSourceCellEnvironments(*state, rt)
	if err != nil {
		return err
	}
	for i := range state.Tiles {
		state.Tiles[i].NativeCellObjects = objects[i]
		state.Tiles[i].NativeEnvironment = envs[i]
	}
	return nil
}
func nativeCellMutationContext(ctx context.Context, state *State) error {
	if ctx == nil || state == nil {
		return fmt.Errorf("native cell mutation requires context/state")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if state.NativeSourcePreflight {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

// Ordinary caller owns its admitted body, frame, purchase/progress and trial.
// This is Cell::InsertDBImprovement ONLY, not an alternate public PW builder.
func insertNativeCellDBImprovement(ctx context.Context, state *State, runtime *rules.RuntimeRules, tileID, id string) error {
	if err := nativeCellMutationContext(ctx, state); err != nil {
		return err
	}
	p, err := prepareNativeCellObjects(state, runtime)
	if err != nil {
		return err
	}
	return p.insertDBImprovement(ctx, tileID, id)
}
func (p *nativeCellObjectsContext) insertDBImprovement(ctx context.Context, tileID, id string) error {
	if err := nativeCellMutationContext(ctx, p.state); err != nil {
		return err
	}
	index, err := p.cell(tileID)
	if err != nil {
		return err
	}
	ordinal, ok := p.records[id]
	if !ok {
		return ErrNativePublicWorksEffectUnknown
	}
	record := p.runtime.NativePublicWorks.Records[ordinal]
	tile := p.state.Tiles[index]
	objects := cloneNativeCellObjects(tile.NativeCellObjects)
	env := cloneNativeCellEnvironment(tile.NativeEnvironment)
	duplicate := false
	for i := len(objects.Objects) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return err
		}
		object := objects.Objects[i]
		if object.Kind != NativeCellObjectDBImprovement {
			continue
		}
		old := p.runtime.NativePublicWorks.Records[p.records[object.ID]]
		if old.Class&record.Excludes != 0 {
			objects.Objects = append(objects.Objects[:i], objects.Objects[i+1:]...)
		} else if object.ID == id {
			duplicate = true
			break
		}
	}
	if !duplicate {
		objects.Objects = append(objects.Objects, NativeCellObject{Kind: NativeCellObjectDBImprovement, ID: id})
		if record.Class&rules.NativePublicWorksClassRoad != 0 && record.Level > 0 && record.Level < 4 {
			env.Categories.RoadLevel = uint8(record.Level)
			if err := p.setEnvTerrainMoveCost(tile, objects, env); err != nil {
				return err
			}
			if err := p.calcMovementType(tile, objects, env); err != nil {
				return err
			}
		}
		if record.Class&rules.NativePublicWorksClassOceanRoad != 0 {
			if err := p.setEnvTerrainMoveCost(tile, objects, env); err != nil {
				return err
			}
			env.Categories.CanalTunnel = true
			env.CanalTunnelCleared = false
			env.Movement |= rules.NativeMoveLand
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.state.Tiles[index].NativeCellObjects = objects
	p.state.Tiles[index].NativeEnvironment = env
	return nil
}
func (p *nativeCellObjectsContext) calcMovementType(tile Tile, objects *NativeCellObjects, env *NativeCellEnvironment) error {
	movement, ok := p.terrainMovement[tile.Terrain]
	if !ok {
		return ErrNativeEconomyUnavailable
	}
	// AI082: a retained road ID/raw category alone cannot resurrect land permission
	// after terrain conversion. Resolve the SAME current-terrain effect authority.
	for _, object := range objects.Objects {
		switch object.Kind {
		case NativeCellObjectTradeRoute:
			movement |= rules.NativeMoveTrade
		case NativeCellObjectDBImprovement:
			r := p.runtime.NativePublicWorks.Records[p.records[object.ID]]
			if r.Class&rules.NativePublicWorksClassRoad == 0 || env.Categories.RoadLevel == 0 {
				continue
			}
			_, applicable, err := currentNativeImprovementEffect(p.runtime, object.ID, tile.Terrain)
			if err != nil {
				return err
			}
			if applicable {
				movement |= rules.NativeMoveLand
			}
		}
	}
	if env.Categories.CanalTunnel {
		movement |= rules.NativeMoveLand
	}
	env.Movement = movement
	return nil
}

// Internal borrowed readonly subsequence input for one already admitted
// Inspector/body snapshot. No completed-overlay inference or query hydration.
func nativeCellDBObjectsPrepared(state State, runtime *rules.RuntimeRules, tile Tile) ([]NativeCellObject, error) {
	if runtime == nil || runtime.NativeCellObjectsVersion != rules.NativeCellObjectsVersion {
		return nil, ErrNativeEconomyUnavailable
	}
	p := tile.NativeCellObjects
	if p == nil || p.Version != rules.NativeCellObjectsVersion || p.RulesHash != state.Rules.ContentHash || p.TileID != tile.ID || p.Objects == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	return p.Objects, nil
}

// SourceCellObjects reads canonical-side actual Cell::m_objects order. It does
// not hydrate old history or authorize a controller/route/PW operation.
func SourceCellObjects(state State, tileID string) (NativeCellObjects, error) {
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return NativeCellObjects{}, err
	}
	p, err := prepareNativeCellObjects(&state, runtime)
	if err != nil {
		return NativeCellObjects{}, err
	}
	index, err := p.cell(tileID)
	if err != nil {
		return NativeCellObjects{}, err
	}
	return *cloneNativeCellObjects(state.Tiles[index].NativeCellObjects), nil
}
