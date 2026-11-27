package visibility

import (
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// ContractProjection versions the projection independently of persisted state.
// Features describe supported contracts, not permission to bypass action/phase
// validation. False feature decisions must not be emulated by local mutations.
type ContractProjection struct {
	Version  int             `json:"version"`
	Features map[string]bool `json:"features"`
}

const viewerContractVersion = 2

func contractProjection(projection Projection) *ContractProjection {
	movement := projection.Rules != nil && projection.Rules.Movement != nil && projection.Rules.Movement.Configured
	routePreview := false
	if movement && projection.Rules.Movement.RetailMovementVersion == 1 {
		if geometry := projection.World.Geometry(); geometry != nil {
			routePreview = geometry.Width <= MaxFutureRouteCells/geometry.Height
		}
	}
	governor := projection.Rules != nil && len(projection.Rules.GovernorPriorities) > 0
	return &ContractProjection{Version: viewerContractVersion, Features: map[string]bool{
		"snapshot_stream":              true,
		"global_pollution_observation": projection.GlobalPollution != nil,
		"fog_metadata":                 true, "tile_inspection": true, "atomic_production_queue": true,
		"production_options": true, "production_candidate_forecasts": true, "observed_river_geometry": true,
		"source_production_queue_progress": projection.Rules != nil && projection.Rules.ProductionQueueVersion == rules.ProductionQueuePolicyVersion,
		"turn_context":                     true, "live_resolution_progress": false, "unit_route_preview": routePreview,
		"city_orders": true, "retained_sleep": true, "research_goals": true, "candidate_research_forecasts": true,
		"coordinate_move_intents": movement, "calendar": projection.Calendar != nil,
		"production_notifications": true, "own_statistics_history": true,
		"retained_movement_orders": movement, "governor": governor, "policy_optimizer": false,
		"city_culture_style": false, "ruin_rewards": movement, "foreign_statistics_history": false,
	}}
}

// WorldProjection describes the public playable coordinate graph, not hidden
// terrain or generator inputs. Wrap flags come from pinned canonical geometry.
type WorldProjection struct {
	MapShape         string `json:"map_shape,omitempty"`
	GeneratorVersion string `json:"generator_version,omitempty"`
	ResourceCatalog  string `json:"resource_catalog,omitempty"`
	MinX             int    `json:"min_x"`
	MinY             int    `json:"min_y"`
	Width            int    `json:"width"`
	Height           int    `json:"height"`
	WrapX            bool   `json:"wrap_x"`
	WrapY            bool   `json:"wrap_y"`
}

func worldProjection(state engine.State) *WorldProjection {
	if len(state.Tiles) == 0 {
		return nil
	}
	minX, maxX, minY, maxY := state.Tiles[0].X, state.Tiles[0].X, state.Tiles[0].Y, state.Tiles[0].Y
	for _, tile := range state.Tiles {
		if tile.X < minX {
			minX = tile.X
		}
		if tile.X > maxX {
			maxX = tile.X
		}
		if tile.Y < minY {
			minY = tile.Y
		}
		if tile.Y > maxY {
			maxY = tile.Y
		}
	}
	width, widthOK := worldDimension(minX, maxX)
	height, heightOK := worldDimension(minY, maxY)
	if !widthOK || !heightOK {
		return nil
	}
	result := &WorldProjection{MinX: minX, MinY: minY, Width: width, Height: height}
	if state.Topology != nil {
		result.MinX, result.MinY = 0, 0
		result.Width, result.Height = state.Topology.Width, state.Topology.Height
		result.WrapX, result.WrapY = state.Topology.WrapX(), state.Topology.WrapY()
		result.MapShape = state.Topology.Shape
	}
	if state.Generation != nil {
		result.GeneratorVersion = state.Generation.GeneratorVersion
		result.ResourceCatalog = state.Generation.ResourceCatalog
	}
	return result
}

// Geometry returns only public topology; it never consults hidden terrain.
func (world *WorldProjection) Geometry() *topology.Grid {
	if world == nil || world.MinX != 0 || world.MinY != 0 {
		return nil
	}
	shape := topology.Flat
	if world.WrapX {
		shape = topology.Earth
	}
	if world.WrapX && world.WrapY {
		shape = topology.Donut
	}
	g, err := topology.New(shape, world.Width, world.Height)
	if err != nil {
		return nil
	}
	return &g
}

func worldDimension(low, high int) (int, bool) {
	if high < low {
		return 0, false
	}
	// Unsigned subtraction represents the full nonnegative signed-coordinate
	// distance without overflowing. Check before converting/adding the endpoint.
	span := uint64(high) - uint64(low)
	if span >= uint64(math.MaxInt) {
		return 0, false
	}
	return int(span) + 1, true
}

func ruinPresence(tile engine.Tile) *bool {
	present := tile.Ruin != nil
	return &present
}

// applyInspection never reads authority: stale callers pass stored observations.
func applyInspection(tile *TileProjection, facts *engine.TileInspection) {
	if facts == nil {
		return
	}
	tile.RiverGeometry = copyValue(facts.RiverGeometry)
	tile.Yields = copyValue(facts.Yields)
	tile.YieldContext = facts.YieldContext
	tile.MovementCost = copyValue(facts.MovementCost)
	tile.Pollution = facts.Pollution
	for _, overlay := range facts.Overlays {
		tile.Overlays = append(tile.Overlays, TileOverlayProjection{Kind: overlay.Kind, ImprovementID: overlay.ImprovementID, Remaining: overlay.Remaining})
	}
}

// copyValue preserves unknown/known distinctions while preventing projected
// pointers from aliasing persistent observations or canonical state.
func copyValue[T any](value *T) *T {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

// Population zero is omitted by the existing wire schema; nil legacy observations
// therefore remain unavailable instead of being reconstructed from hidden cities.
func knownPopulation(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}
