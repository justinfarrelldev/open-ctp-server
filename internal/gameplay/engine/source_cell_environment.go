package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"strings"
)

const NativeCellEnvironmentVersion = "ctp2-source-cell-environment-v1"
const sourceAllMovement = rules.NativeMoveLand | rules.NativeMoveSea | rules.NativeMoveAir | rules.NativeMoveMountain | rules.NativeMoveTrade | rules.NativeMoveShallowWater | rules.NativeMoveSpace

// NativeCellEnvironment retains actual environment mutations that cannot be
// recovered from terrain or retained improvement identities after restart.
// Absence is not evidence that a historical ConvertToShallow cleared a canal.
type NativeCellEnvironment struct {
	Categories         *NativeCellCategories    `json:"categories,omitempty"`
	TerrainMoveCost    *int                     `json:"terrain_move_cost,omitempty"`
	Version            string                   `json:"version"`
	RulesHash          string                   `json:"rules_hash"`
	TileID             string                   `json:"tile_id"`
	TerrainID          string                   `json:"terrain_id"`
	Movement           rules.NativeMovementMask `json:"movement"`
	CanalTunnelCleared bool                     `json:"canal_tunnel_cleared"`
}

func (p *NativeCellEnvironment) UnmarshalJSON(raw []byte) error {
	type plain NativeCellEnvironment
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeCellEnvironment(next)
	return nil
}
func cloneNativeCellEnvironment(p *NativeCellEnvironment) *NativeCellEnvironment {
	if p == nil {
		return nil
	}
	next := *p
	next.Categories = cloneNativeCellCategories(p.Categories)
	if p.TerrainMoveCost != nil {
		cost := *p.TerrainMoveCost
		next.TerrainMoveCost = &cost
	}
	return &next
}
func validateSourceCellEnvironment(state State, tile Tile) error {
	p := tile.NativeEnvironment
	if p == nil {
		return nil
	}
	if p.Version != NativeCellEnvironmentVersion || p.RulesHash != state.Rules.ContentHash || p.TileID != tile.ID || p.TerrainID != tile.Terrain || p.Movement&^sourceAllMovement != 0 {
		return fmt.Errorf("native cell environment binding/version/movement mismatch")
	}
	if p.TerrainMoveCost != nil && (*p.TerrainMoveCost <= 0 || *p.TerrainMoveCost > 32767) {
		return fmt.Errorf("invalid native cell movement cost cache")
	}
	if p.Categories != nil {
		c := p.Categories
		if c.Version != rules.NativeCellObjectsVersion || c.RoadLevel > 3 || c.IrrigationLevel > 3 || c.MineLevel > 3 || c.CanalTunnel && p.CanalTunnelCleared {
			return fmt.Errorf("invalid native cell categories")
		}
	}
	return nil
}

func sourceCurrentPermissionImprovements(state State, runtime *rules.RuntimeRules, prepared *rules.PreparedNativeConnectivity, tile Tile, cleared bool) ([]string, error) {
	if runtime == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if runtime.NativeCellObjectsVersion == rules.NativeCellObjectsVersion {
		objects, err := nativeCellDBObjectsPrepared(state, runtime, tile)
		if err != nil {
			return nil, err
		}
		env, err := sourceCellEnvironmentPrepared(state, tile, runtime)
		if err != nil || env.Categories == nil {
			return nil, ErrNativeEconomyUnavailable
		}
		ids := []string{}
		for _, object := range objects {
			if object.Kind != NativeCellObjectDBImprovement {
				continue
			}
			var record *rules.NativePublicWorksRecord
			for n := range runtime.NativePublicWorks.Records {
				if runtime.NativePublicWorks.Records[n].ID == object.ID {
					record = &runtime.NativePublicWorks.Records[n]
					break
				}
			}
			if record == nil {
				return nil, ErrNativePublicWorksEffectUnknown
			}
			road := record.Class&rules.NativePublicWorksClassRoad != 0 && env.Categories.RoadLevel > 0
			canal := record.Class&rules.NativePublicWorksClassOceanRoad != 0 && env.Categories.CanalTunnel && !cleared
			if !road && !canal {
				continue
			}
			_, applicable, err := currentNativeImprovementEffect(runtime, object.ID, tile.Terrain)
			if err != nil {
				return nil, err
			}
			if applicable {
				ids = append(ids, object.ID)
			}
		}
		return ids, nil
	}
	if prepared == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	base, known := prepared.Cell(tile.Terrain, nil)
	if !known {
		return nil, ErrNativeEconomyUnavailable
	}
	ids := []string{}
	for _, overlay := range state.Overlays {
		if overlay.TileID != tile.ID || overlay.Kind != "improvement" || overlay.Remaining != 0 {
			continue
		}
		candidate, known := prepared.Cell(tile.Terrain, []string{overlay.ImprovementID})
		if !known {
			return nil, ErrNativeEconomyUnavailable
		}
		if candidate.Movement == base.Movement && !candidate.CanalTunnel {
			continue
		}
		if cleared && candidate.CanalTunnel {
			continue
		}
		applicable := false
		if runtime.NativePublicWorks == nil {
			if nativeSourceTurnSelected(runtime) || runtime.NativeCellObjectsVersion != "" ||
				runtime.NativeEconomy != nil || runtime.NativeSourceEventsVersion != "" ||
				runtime.NativeUnitHealthVersion != "" {
				return nil, ErrNativePublicWorksEffectUnknown
			}
			// This explicit legacy connectivity profile constructs ordinary
			// overlays from its pinned definitions, not native PW effect rows.
			definition, known := runtime.TerrainImprovement(overlay.ImprovementID)
			if !known {
				return nil, ErrNativePublicWorksEffectUnknown
			}
			applicable = len(definition.AllowedTerrains) == 0 || containsString(definition.AllowedTerrains, tile.Terrain)
		} else {
			var err error
			_, applicable, err = nativeCurrentOverlayEffect(runtime, overlay, tile.Terrain)
			if err != nil {
				return nil, err
			}
		}
		if applicable {
			ids = append(ids, overlay.ImprovementID)
		}
	}
	return ids, nil
}

// RecalculateSourceCellEnvironment is ONLY an actual ordinary completed-PW or
// source CalcMovementType callback. Queries/loading must never call it. Parent
// PW execution uses this same resolver; real recalculation ends a prior clear.
func RecalculateSourceCellEnvironment(state *State, runtime *rules.RuntimeRules, tileID string) error {
	if state == nil || runtime == nil {
		return ErrNativeEconomyUnavailable
	}
	if runtime.NativeCellObjectsVersion == rules.NativeCellObjectsVersion {
		if state.NativeSourcePreflight {
			return ErrNativeSourceFrameUnavailable
		}
		p, err := prepareNativeCellObjects(state, runtime)
		if err != nil {
			return err
		}
		i, err := p.cell(tileID)
		if err != nil {
			return err
		}
		tile := state.Tiles[i]
		env := cloneNativeCellEnvironment(tile.NativeEnvironment)
		if err := p.calcMovementType(tile, tile.NativeCellObjects, env); err != nil {
			return err
		}
		state.Tiles[i].NativeEnvironment = env
		return nil
	}
	if len(state.TradeRoutes) > 0 {
		return fmt.Errorf("native environment recalculation requires actual cell trade-route membership")
	}
	prepared, err := rules.PrepareNativeConnectivity(runtime.NativeConnectivity)
	if err != nil || prepared == nil {
		return ErrNativeEconomyUnavailable
	}
	for n := range state.Tiles {
		tile := state.Tiles[n]
		if tile.ID != tileID {
			continue
		}
		ids, err := sourceCurrentPermissionImprovements(*state, runtime, prepared, tile, false)
		if err != nil {
			return err
		}
		cell, known := prepared.Cell(tile.Terrain, ids)
		if !known {
			return ErrNativeEconomyUnavailable
		}
		state.Tiles[n].NativeEnvironment = &NativeCellEnvironment{Version: NativeCellEnvironmentVersion, RulesHash: state.Rules.ContentHash, TileID: tile.ID, TerrainID: tile.Terrain, Movement: cell.Movement}
		return nil
	}
	return ErrNativeEconomyUnavailable
}

func setSourceCellEnvironment(state *State, index int, movement rules.NativeMovementMask, clearCanal bool) error {
	if state == nil || index < 0 || index >= len(state.Tiles) || movement&^sourceAllMovement != 0 {
		return ErrNativeEconomyUnavailable
	}
	tile := &state.Tiles[index]
	var categories *NativeCellCategories
	var terrainMoveCost *int
	if tile.NativeEnvironment != nil {
		terrainMoveCost = cloneNativeCellEnvironment(tile.NativeEnvironment).TerrainMoveCost
		categories = cloneNativeCellCategories(tile.NativeEnvironment.Categories)
		if categories != nil && clearCanal {
			categories.CanalTunnel = false
		}
	}
	tile.NativeEnvironment = &NativeCellEnvironment{Version: NativeCellEnvironmentVersion, RulesHash: state.Rules.ContentHash, TileID: tile.ID, TerrainID: tile.Terrain, Movement: movement, CanalTunnelCleared: clearCanal, Categories: categories, TerrainMoveCost: terrainMoveCost}
	return nil
}

// Only this new optional marker gains strict admission; legacy Tile fields
// retain their existing decoder behavior.
func (tile *Tile) UnmarshalJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("tile requires object")
	}
	seen := map[string]bool{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		name := strings.ToLower(key.(string))
		if name == "native_environment" || name == "native_cell_objects" {
			if seen[name] || key.(string) != name || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("duplicate/null/noncanonical native cell metadata")
			}
			seen[name] = true
		}
	}
	type plain Tile
	var next plain
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	*tile = Tile(next)
	return nil
}

// Reject a repeated tiles envelope only when it could erase actual retained
// native environment. Legacy nonnative duplicate decoding remains unchanged.
func validateSourceCellEnvironmentJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	// Keep the protected-key check inside the audited raw guard body.
	containsProtected := func(raw json.RawMessage) bool {
		if len(raw) == 0 {
			return false
		}
		var tiles []map[string]json.RawMessage
		if json.Unmarshal(raw, &tiles) != nil {
			return false
		}
		for _, tile := range tiles {
			for name := range tile {
				if strings.EqualFold(name, "native_environment") || strings.EqualFold(name, "native_cell_objects") {
					return true
				}
			}
		}
		return false
	}
	var first json.RawMessage
	seen := false
	protected := false
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		if !strings.EqualFold(key.(string), "tiles") {
			continue
		}
		if !seen {
			seen = true
			first = value // a singleton cannot erase another tile list
			continue
		}
		if !protected {
			protected = containsProtected(first) || containsProtected(value)
			first = nil // never decode the first list twice
		}
	}
	if protected {
		return fmt.Errorf("duplicate source environment tile envelope")
	}
	return nil
}

func validateSourceCellEnvironments(state State) error {
	return validateSourceCellEnvironmentsPrepared(state, nil)
}

func validateSourceCellEnvironmentsPrepared(state State, prepared *stateValidationRules) error {
	found := false
	for _, tile := range state.Tiles {
		if tile.NativeEnvironment == nil {
			continue
		}
		found = true
		if err := validateSourceCellEnvironment(state, tile); err != nil {
			return err
		}
	}
	if !found {
		return nil
	}
	runtime, err := validationRuntime(state, prepared, false)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativeConnectivity == nil {
		return ErrNativeEconomyUnavailable
	}
	return nil
}

func prepareFreshSourceCellEnvironments(state State, runtime *rules.RuntimeRules) ([]*NativeCellEnvironment, error) {
	if len(state.Overlays) != 0 || state.Topology == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if err := state.Topology.Validate(); err != nil {
		return nil, err
	}
	width, height := state.Topology.Width, state.Topology.Height
	if width <= 0 || height <= 0 || height > len(state.Tiles) || width > len(state.Tiles)/height || width*height != len(state.Tiles) {
		return nil, fmt.Errorf("fresh native environment requires complete actual world grid")
	}
	prepared, err := rules.PrepareNativeConnectivity(runtime.NativeConnectivity)
	if err != nil || prepared == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	environments := make([]*NativeCellEnvironment, len(state.Tiles))
	positions := make(map[[2]int]bool, len(state.Tiles))
	ids := make(map[string]bool, len(state.Tiles))
	for n, tile := range state.Tiles {
		key := [2]int{tile.X, tile.Y}
		if tile.NativeEnvironment != nil || tile.ID == "" || ids[tile.ID] || positions[key] || tile.X < 0 || tile.X >= width || tile.Y < 0 || tile.Y >= height {
			return nil, fmt.Errorf("fresh native environment has prior/invalid cell")
		}
		cell, known := prepared.Cell(tile.Terrain, nil)
		if !known {
			return nil, ErrNativeEconomyUnavailable
		}
		ids[tile.ID] = true
		positions[key] = true
		environments[n] = &NativeCellEnvironment{Version: NativeCellEnvironmentVersion, RulesHash: state.Rules.ContentHash, TileID: tile.ID, TerrainID: tile.Terrain, Movement: cell.Movement}
		if runtime.NativeCellObjectsVersion == rules.NativeCellObjectsVersion {
			environments[n].Categories = &NativeCellCategories{Version: rules.NativeCellObjectsVersion}
			cost, err := sourceCellTerrainMoveCost(runtime, tile, nil, false)
			if err != nil {
				return nil, err
			}
			environments[n].TerrainMoveCost = &cost
		}
	}
	return environments, nil
}

// SourceCellEnvironment reads an actual retained Cell::m_env cache. It never
// runs CalcMovementType or infers missing history from terrain/improvements.
// The returned scalar value owns its data; unrelated route membership is not
// needed by World::EnvIsLand/Water/Mountain/Space.
func SourceCellEnvironment(state State, tileID string) (NativeCellEnvironment, error) {
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return NativeCellEnvironment{}, err
	}
	var tile *Tile
	for n := range state.Tiles {
		if state.Tiles[n].ID != tileID {
			continue
		}
		if tile != nil {
			return NativeCellEnvironment{}, ErrNativeEconomyUnavailable
		}
		tile = &state.Tiles[n]
	}
	if tile == nil {
		return NativeCellEnvironment{}, ErrNativeEconomyUnavailable
	}
	return sourceCellEnvironmentPrepared(state, *tile, runtime)
}

// runtime and tile belong to one already admitted canonical execution/Inspector
// snapshot. This avoids rule compilation or another world scan per candidate.
func sourceCellEnvironmentPrepared(state State, tile Tile, runtime *rules.RuntimeRules) (NativeCellEnvironment, error) {
	if runtime == nil || runtime.NativeConnectivity == nil || runtime.NativeConnectivity.Version != rules.OriginalNativeConnectivityVersion || tile.NativeEnvironment == nil {
		return NativeCellEnvironment{}, ErrNativeEconomyUnavailable
	}
	if (tile.NativeEnvironment.Categories != nil || tile.NativeEnvironment.TerrainMoveCost != nil) && runtime.NativeCellObjectsVersion != rules.NativeCellObjectsVersion {
		return NativeCellEnvironment{}, ErrNativeEconomyUnavailable
	}
	if _, known := runtime.Movement.Terrain(tile.Terrain); !known {
		return NativeCellEnvironment{}, ErrNativeEconomyUnavailable
	}
	if err := validateSourceCellEnvironment(state, tile); err != nil {
		return NativeCellEnvironment{}, err
	}
	return *cloneNativeCellEnvironment(tile.NativeEnvironment), nil
}
