package engine

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// CityData::GetUseGovernor also returns true for a robot owner; the retained
// toggle alone is only the human preference.
func nativeGovernorWorksEnabled(city *City, player Player) bool {
	return player.Controller == ControllerAI || city.NativeEconomy.TurnState.UseGovernor
}

type nativeGovernorWorksBudget struct {
	materials, reserve int64
	maxEval            int
	roadUtility        float64
}

func nativeGovernorWorksBudgetFor(state State, actor string, r *rules.RuntimeRules) (nativeGovernorWorksBudget, error) {
	var budget nativeGovernorWorksBudget
	n := nationForID(&state, nationForPlayer(state, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.RulesHash != state.Rules.ContentHash || n.PublicWorks < 0 || n.PublicWorks > math.MaxInt32 {
		return budget, ErrNativeEconomyUnavailable
	}
	cursor, err := nativeParticipantCursorFor(state, actor, r)
	if err != nil || cursor == nil {
		return budget, ErrNativeSourceFrameUnavailable
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return budget, err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return budget, err
	}
	budget.materials = int64(n.PublicWorks)
	// PlaceTileImprovements initializes reserve to zero, but not MaxEval.
	if raw, present := strategy.Scalar("PublicWorksReserve"); present {
		budget.reserve, err = strconv.ParseInt(raw, 10, 32)
		if err != nil || budget.reserve < 0 {
			return budget, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	if budget.materials <= budget.reserve {
		return budget, nil
	}
	raw, present := strategy.Scalar("MaxEvalTileImprovements")
	bound, err := strconv.ParseInt(raw, 10, 32)
	if !present || err != nil || bound < 0 {
		return budget, ErrNativeSourceTurnCallbacksUnavailable
	}
	budget.maxEval = int(bound)
	if raw, present := strategy.Scalar("RoadUtilityBonus"); present {
		budget.roadUtility, err = strconv.ParseFloat(raw, 64)
		if err != nil || math.IsInf(budget.roadUtility, 0) || math.IsNaN(budget.roadUtility) {
			return budget, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return budget, nil
}

type nativeGovernorWorksOffer struct {
	index      int // one-based ordinal of the actual source DB row
	definition rules.RuntimeTerrainImprovementDefinition
	record     rules.NativePublicWorksRecord
	moveCost   int
}

func nativeGovernorWorksOfferFor(r *rules.RuntimeRules, index int, terrain string, advances []string) (nativeGovernorWorksOffer, bool) {
	if r == nil || r.NativePublicWorks == nil || index < 1 || index > len(r.NativePublicWorks.Records) {
		return nativeGovernorWorksOffer{}, false
	}
	record := r.NativePublicWorks.Records[index-1]
	definition, known := r.TerrainImprovement(record.ID)
	if !known || !nativePlainImprovementRecord(record) || definition.TargetTerrain != "" || definition.PollutionDelta != 0 || record.Class&rules.NativePublicWorksClassOceanRoad != 0 ||
		containsString(record.Flags, "GLHidden") || nativeImprovementCanalTunnel(r, record.ID) ||
		r.NativeWorldUnion != nil && r.NativeWorldUnion.GaiaTowers != nil && r.NativeWorldUnion.GaiaTowers.ImprovementID == record.ID {
		return nativeGovernorWorksOffer{}, false
	}
	definition, moveCost, allowed := resolveNativeSimpleTerrainWork(r, record, definition, terrain, advances)
	// terrainutil_CanPlayerBuildAt calls HasAdvance on the real source getter.
	// An absent enable getter does not make a free or universally enabled offer.
	if !allowed || definition.RequiredAdvanceID == "" {
		return nativeGovernorWorksOffer{}, false
	}
	return nativeGovernorWorksOffer{index: index, definition: definition, record: record, moveCost: moveCost}, true
}

func nativeImprovementCanalTunnel(r *rules.RuntimeRules, id string) bool {
	connectivity := nativeImprovementConnectivity(r, id)
	return connectivity != nil && connectivity.CanalTunnel
}

func (offer nativeGovernorWorksOffer) road() bool {
	return offer.record.Class&rules.NativePublicWorksClassRoad != 0
}

func (offer nativeGovernorWorksOffer) yieldGain() int64 {
	d := offer.definition
	return int64(d.YieldFood) + int64(d.YieldProduction) + int64(d.YieldGold)
}

func (offer nativeGovernorWorksOffer) goal(tileID string, utility float64) retail.PublicWorksGoal {
	return retail.PublicWorksGoal{TileID: tileID, ImprovementID: offer.record.ID, Cost: int64(offer.definition.PublicWorksCost), Utility: utility}
}

type nativeGovernorWorksCell struct {
	tile      Tile
	city      bool
	governed  bool
	land      bool
	blocked   bool
	builtRoad bool
	nonRoad   bool
	moveCost  int
	objects   []NativeCellObject
	overlays  []TileOverlay
}

func (cell nativeGovernorWorksCell) allows(r *rules.RuntimeRules, offer nativeGovernorWorksOffer, records map[string]rules.NativePublicWorksRecord) bool {
	if cell.blocked || cell.city {
		return false
	}
	if offer.road() {
		if !cell.land || cell.builtRoad || offer.record.Level < 1 || offer.record.Level > 3 || offer.moveCost <= 0 || offer.moveCost >= cell.moveCost {
			return false
		}
	} else if !cell.governed || cell.nonRoad || offer.yieldGain() <= 0 {
		return false
	}
	for _, object := range cell.objects {
		if object.Kind == NativeCellObjectDBImprovement {
			old := records[object.ID]
			// Do not propose a duplicate or destroy a useful current DB object.
			if old.ID == offer.record.ID || old.Excludes&offer.record.Class != 0 || offer.record.Excludes&old.Class != 0 {
				return false
			}
		}
	}
	return terrainImprovementOverlayAllowed(State{Overlays: cell.overlays}, r, offer.definition, cell.tile.ID)
}

func nativeGovernorWorksCellAt(s State, r *rules.RuntimeRules, tile Tile, records map[string]rules.NativePublicWorksRecord, overlays []TileOverlay) (nativeGovernorWorksCell, error) {
	cell := nativeGovernorWorksCell{tile: tile, overlays: overlays}
	objects, err := nativeCellDBObjectsPrepared(s, r, tile)
	if err != nil {
		return cell, err
	}
	terrain, known := r.Movement.Terrain(tile.Terrain)
	if !known {
		return cell, ErrNativeEconomyUnavailable
	}
	cell.land = containsString(terrain.Domains, DomainLand)
	cell.moveCost, _ = terrainCostAtTile(s, r, tile)
	cell.objects = objects
	for _, overlay := range overlays {
		// Old transform/installation history is not a clean current source cell.
		if overlay.Kind != "improvement" || overlay.Remaining > 0 || overlay.NativeWork != nil && overlay.NativeWork.Pending {
			cell.blocked = true
		}
	}
	for _, object := range objects {
		switch object.Kind {
		case NativeCellObjectTerrainImprovement:
			cell.blocked = true
		case NativeCellObjectDBImprovement:
			record, known := records[object.ID]
			if !known {
				return cell, ErrNativePublicWorksEffectUnknown
			}
			if record.Class&rules.NativePublicWorksClassRoad != 0 {
				effect, applies := r.NativePublicWorks.Effect(record.ID, tile.Terrain)
				cell.builtRoad = cell.builtRoad || applies && effect.MovementCost != nil && *effect.MovementCost > 0 &&
					tile.NativeEnvironment != nil && tile.NativeEnvironment.Categories != nil && tile.NativeEnvironment.Categories.RoadLevel > 0
			} else {
				cell.nonRoad = true
			}
		}
	}
	return cell, nil
}

func nativeGovernorWorksRecords(r *rules.RuntimeRules) map[string]rules.NativePublicWorksRecord {
	records := make(map[string]rules.NativePublicWorksRecord, len(r.NativePublicWorks.Records))
	for _, record := range r.NativePublicWorks.Records {
		records[record.ID] = record
	}
	return records
}

// PlaceTileImprovements's retained consumer is its tail batch. Candidate utility
// deliberately uses only known actual yield gains and known missing road links,
// not global terrain averages, foreign city ranks, or synthetic threat values.
func nativeSourceTilePlacement(ctx context.Context, s State, actor string, r *rules.RuntimeRules) ([]NativeSourceEvent, error) {
	ids, err := SourceActorCityRoster(s, actor)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	player, _ := playerByIDValue(s, actor)
	cities := make(map[string]*City, len(ids))
	centers := make(map[string]bool, len(ids))
	governed := make(map[string]bool, len(ids))
	for _, id := range ids {
		city, known := cityByID(s, id)
		if !known || city.OwnerID != actor || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
			return nil, ErrNativeEconomyUnavailable
		}
		cities[id] = city
		centers[city.TileID] = true
		if nativeGovernorWorksEnabled(city, player) {
			governed[id] = true
		}
	}
	if len(governed) == 0 {
		return nil, nil
	}
	budget, err := nativeGovernorWorksBudgetFor(s, actor, r)
	if err != nil || budget.materials <= budget.reserve || budget.maxEval == 0 {
		return nil, err
	}
	if !nativeTerrainWorkEnabled(r) || r.NativePublicWorks == nil || r.NativeCellObjectsVersion != rules.NativeCellObjectsVersion {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	n := nationForID(&s, nationForPlayer(s, actor))
	if n.NativeEconomy.TerrainWork == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeTerrainWork(s, *n); err != nil {
		return nil, err
	}
	visible := MovementSight(s, actor, false)
	seen := make(map[string]bool)
	for _, tile := range s.Tiles {
		if tile.OwnerID == actor && visible[tile.ID] && cities[tile.InfluenceCityID] != nil {
			seen[tile.ID] = true
		}
	}
	overlays := make(map[string][]TileOverlay)
	for _, overlay := range s.Overlays {
		if seen[overlay.TileID] {
			overlays[overlay.TileID] = append(overlays[overlay.TileID], overlay)
		}
	}
	records := nativeGovernorWorksRecords(r)
	offers := make(map[string][]nativeGovernorWorksOffer)
	roadCells := make(map[[2]int]nativeGovernorRoadCell)
	yieldGoals := make([]retail.PublicWorksGoal, 0)
	for _, tile := range s.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !seen[tile.ID] {
			continue
		}
		cell, err := nativeGovernorWorksCellAt(s, r, tile, records, overlays[tile.ID])
		if err != nil {
			return nil, err
		}
		cell.city, cell.governed = centers[tile.ID], governed[tile.InfluenceCityID]
		roadCell := nativeGovernorRoadCell{tile: tile, city: cell.city, built: cell.builtRoad}
		if _, known := offers[tile.Terrain]; !known {
			offers[tile.Terrain] = nil
			for i := range r.NativePublicWorks.Records {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				if offer, ok := nativeGovernorWorksOfferFor(r, i+1, tile.Terrain, n.Advances); ok {
					offers[tile.Terrain] = append(offers[tile.Terrain], offer)
				}
			}
		}
		var bestYield retail.PublicWorksGoal
		for _, offer := range offers[tile.Terrain] {
			if !cell.allows(r, offer, records) {
				continue
			}
			if offer.road() {
				if roadCell.offer.index == 0 || offer.moveCost < roadCell.offer.moveCost {
					roadCell.offer = offer
				}
			} else if gain := float64(offer.yieldGain()); gain > bestYield.Utility {
				bestYield = offer.goal(tile.ID, gain)
			}
		}
		if cell.land && (roadCell.city || roadCell.built || roadCell.offer.index != 0) {
			roadCells[[2]int{tile.X, tile.Y}] = roadCell
		}
		if bestYield.TileID != "" {
			yieldGoals = append(yieldGoals, bestYield)
		}
	}
	// Source DB first ties are preserved above; stable tile-ID order avoids a
	// rank tie depending on incoming unnormalized tile storage order.
	slices.SortFunc(yieldGoals, func(a, b retail.PublicWorksGoal) int {
		return strings.Compare(a.TileID, b.TileID)
	})
	goals, used, err := nativeGovernorRoadGoals(ctx, s, ids, cities, governed, roadCells, budget.roadUtility)
	if err != nil {
		return nil, err
	}
	for _, goal := range yieldGoals {
		if !used[goal.TileID] {
			goals = append(goals, goal)
		}
	}
	plan, err := retail.SelectPublicWorks(ctx, goals, budget.materials, budget.reserve, budget.maxEval)
	if err != nil {
		return nil, err
	}
	indices := make(map[string]int, len(records))
	for i, record := range r.NativePublicWorks.Records {
		indices[record.ID] = i + 1
	}
	events := make([]NativeSourceEvent, 0, len(plan.Goals))
	for _, goal := range plan.Goals {
		events = append(events, NativeSourceEvent{Kind: NativeSourceEventCreateImprovement, Actor: actor, SubjectID: goal.TileID, ImprovementSourceIndex: indices[goal.ImprovementID]})
	}
	return events, nil
}
