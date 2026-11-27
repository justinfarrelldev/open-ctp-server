package engine

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// Historical producer observations, captured only by the current private Begin
// writer. This is not a State checkpoint, callback grant or execution schedule.
// Geometry is public; cell payloads and blockers are ONLY actually observed.
// Load replays these observations, never current sight/terrain/census.
type NativeSourceHumanSortProvenance sortProvenanceFields[frozenSortGeometry]

// One field list also describes the original plain-array wire decoder used
// to preserve encoding/json's error order on malformed input.
type sortProvenanceFields[G any] struct {
	Callback  NativeSourceCallbackReference    `json:"callback"`
	Map       *NativeParticipantMapAnalysis    `json:"map"`
	Strategy  rules.OriginalAIRetainedStrategy `json:"strategy"`
	Goals     []NativeSourceGoal               `json:"goals"`
	CityIDs   []string                         `json:"city_ids"`
	Bounds    NativeSourceEmpireBoundsSlot     `json:"bounds"`
	Grid      topology.Grid                    `json:"grid"`
	Geometry  G                                `json:"geometry"`
	Cells     []nativeHumanSortCell            `json:"cells"`
	Units     []nativeHumanSortUnit            `json:"units"`
	Armies    []nativeHumanSortArmy            `json:"armies"`
	Cities    []nativeHumanSortCity            `json:"cities"`
	Blockers  []nativeHumanSortBlocker         `json:"blockers"`
	Overlays  []nativeHumanSortOverlay         `json:"overlays"`
	Explored  []nativeHumanSortFog             `json:"explored"`
	Gold      int                              `json:"gold"`
	Advances  []string                         `json:"advances"`
	Incursion *NativeDiplomaticIncursion       `json:"incursion,omitempty"`
}
type nativeHumanSortPoint struct {
	ID string `json:"id"`
	X  int    `json:"x"`
	Y  int    `json:"y"`
}
type nativeHumanSortFog FogObservation
type nativeHumanSortCell Tile

// Only own fields actually read by bid/strength/route math. In particular no
// NativeVision masks or foreign-observer history cross this observation seam.
type nativeHumanSortUnit struct {
	ID              string              `json:"id"`
	TypeID          string              `json:"type_id"`
	OwnerID         string              `json:"owner_id"`
	ArmyID          string              `json:"army_id"`
	TileID          string              `json:"tile_id"`
	Domain          string              `json:"domain"`
	TransportID     string              `json:"transport_id"`
	InSpace         bool                `json:"in_space"`
	CargoCapacity   int                 `json:"cargo_capacity"`
	Movement        int                 `json:"movement"`
	MaxMovement     int                 `json:"max_movement"`
	Fuel            int                 `json:"fuel"`
	MaxFuel         int                 `json:"max_fuel"`
	VisibilityRange int                 `json:"visibility_range"`
	NativeMovement  *NativeUnitMovement `json:"native_movement"`
	NativeHealth    *NativeUnitHealth   `json:"native_health"`
	FirstMove       *bool               `json:"first_move,omitempty"`
	ActionState     *UnitActionState    `json:"action_state,omitempty"`
	Effects         []Effect            `json:"effects,omitempty"`
}

func observeHumanSortUnit(u Unit) nativeHumanSortUnit {
	return nativeHumanSortUnit{ID: u.ID, TypeID: u.TypeID, OwnerID: u.OwnerID, ArmyID: u.ArmyID, TileID: u.TileID, Domain: u.Domain, TransportID: u.TransportID, InSpace: u.InSpace, CargoCapacity: u.CargoCapacity, Movement: u.Movement, MaxMovement: u.MaxMovement, Fuel: u.Fuel, MaxFuel: u.MaxFuel, VisibilityRange: u.VisibilityRange, NativeMovement: u.NativeMovement, NativeHealth: u.NativeHealth, FirstMove: u.FirstMove, ActionState: u.ActionState, Effects: u.Effects}
}
func (u nativeHumanSortUnit) unit() Unit {
	return Unit{ID: u.ID, TypeID: u.TypeID, OwnerID: u.OwnerID, ArmyID: u.ArmyID, TileID: u.TileID, Domain: u.Domain, TransportID: u.TransportID, InSpace: u.InSpace, CargoCapacity: u.CargoCapacity, Movement: u.Movement, MaxMovement: u.MaxMovement, Fuel: u.Fuel, MaxFuel: u.MaxFuel, VisibilityRange: u.VisibilityRange, NativeMovement: u.NativeMovement, NativeHealth: u.NativeHealth, FirstMove: u.FirstMove, ActionState: u.ActionState, Effects: u.Effects}
}

type nativeHumanSortArmy Army
type nativeHumanSortOverlay TileOverlay

// Only public occupancy, not private foreign health/movement/vision/history.
type nativeHumanSortBlocker struct {
	ID          string `json:"id"`
	OwnerID     string `json:"owner_id"`
	TileID      string `json:"tile_id"`
	TransportID string `json:"transport_id"`
	ZOC         bool   `json:"zoc"`
}
type nativeHumanSortCity struct {
	ID      string `json:"id"`
	OwnerID string `json:"owner_id"`
	TileID  string `json:"tile_id"`
}

func (p *NativeSourceHumanSortProvenance) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceHumanSortProvenance
	var next plain
	if len(raw) > 8<<20 {
		return ErrNativeSourceFrameUnavailable
	}
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		// A type mismatch on the original array can be deferred until after a
		// later custom decoder, while an error from UnmarshalJSON is immediate.
		if original := plainGeometryDecodeError(raw); original != nil {
			return original
		}
		return err
	}
	*p = NativeSourceHumanSortProvenance(next)
	return nil
}
func plainGeometryDecodeError(raw []byte) error {
	type plain sortProvenanceFields[[]nativeHumanSortPoint]
	var out plain
	return decodeNativeGenesisObject(raw, &out)
}

func (p *nativeHumanSortFog) UnmarshalJSON(raw []byte) error {
	type plain nativeHumanSortFog
	var n plain
	if err := decodeNativeGenesisObject(raw, &n); err != nil {
		return err
	}
	*p = nativeHumanSortFog(n)
	return nil
}
func (p *nativeHumanSortPoint) UnmarshalJSON(raw []byte) error {
	type plain nativeHumanSortPoint
	var n plain
	if err := decodeNativeGenesisObject(raw, &n); err != nil {
		return err
	}
	*p = nativeHumanSortPoint(n)
	return nil
}
func (p *nativeHumanSortCell) UnmarshalJSON(raw []byte) error {
	type plain nativeHumanSortCell
	var n plain
	if err := decodeNativeGenesisObject(raw, &n); err != nil {
		return err
	}
	*p = nativeHumanSortCell(n)
	return nil
}
func (p *nativeHumanSortUnit) UnmarshalJSON(raw []byte) error {
	type plain nativeHumanSortUnit
	var n plain
	if err := decodeNativeGenesisObject(raw, &n); err != nil {
		return err
	}
	*p = nativeHumanSortUnit(n)
	return nil
}
func (p *nativeHumanSortArmy) UnmarshalJSON(raw []byte) error {
	type plain nativeHumanSortArmy
	var n plain
	if err := decodeNativeGenesisObject(raw, &n); err != nil {
		return err
	}
	*p = nativeHumanSortArmy(n)
	return nil
}
func (p *nativeHumanSortOverlay) UnmarshalJSON(raw []byte) error {
	type plain nativeHumanSortOverlay
	var n plain
	if err := decodeNativeGenesisObject(raw, &n); err != nil {
		return err
	}
	*p = nativeHumanSortOverlay(n)
	return nil
}
func (p *nativeHumanSortBlocker) UnmarshalJSON(raw []byte) error {
	type plain nativeHumanSortBlocker
	var n plain
	if err := decodeNativeGenesisObject(raw, &n); err != nil {
		return err
	}
	*p = nativeHumanSortBlocker(n)
	return nil
}
func (p *nativeHumanSortCity) UnmarshalJSON(raw []byte) error {
	type plain nativeHumanSortCity
	var n plain
	if err := decodeNativeGenesisObject(raw, &n); err != nil {
		return err
	}
	*p = nativeHumanSortCity(n)
	return nil
}
func cloneNativeSourceHumanSortProvenance(p *NativeSourceHumanSortProvenance) *NativeSourceHumanSortProvenance {
	if p == nil {
		return nil
	}
	next := *p
	next.Map = cloneNativeParticipantMap(p.Map)
	next.Strategy.Overlays = slices.Clone(p.Strategy.Overlays)
	next.Goals = cloneNativeSourceSchedulerSlot(NativeSourceSchedulerSlot{Goals: p.Goals}).Goals
	next.CityIDs = slices.Clone(p.CityIDs)
	next.Blockers = slices.Clone(p.Blockers)
	next.Cities = slices.Clone(p.Cities)
	next.Advances = slices.Clone(p.Advances)
	next.Incursion = copyMapValue(p.Incursion)
	observation := State{}
	for _, v := range p.Cells {
		observation.Tiles = append(observation.Tiles, Tile(v))
	}
	for _, v := range p.Units {
		observation.Units = append(observation.Units, v.unit())
	}
	for _, v := range p.Armies {
		observation.Armies = append(observation.Armies, Army(v))
	}
	for _, v := range p.Overlays {
		observation.Overlays = append(observation.Overlays, TileOverlay(v))
	}
	for _, v := range p.Explored {
		observation.Fog = append(observation.Fog, FogObservation(v))
	}
	owned := cloneStateForNormalization(observation)
	next.Cells = make([]nativeHumanSortCell, len(p.Cells))
	for i, v := range owned.Tiles {
		next.Cells[i] = nativeHumanSortCell(v)
	}
	next.Units = make([]nativeHumanSortUnit, len(p.Units))
	for i, v := range owned.Units {
		next.Units[i] = observeHumanSortUnit(v)
	}
	next.Armies = make([]nativeHumanSortArmy, len(p.Armies))
	for i, v := range owned.Armies {
		next.Armies[i] = nativeHumanSortArmy(v)
	}
	next.Overlays = make([]nativeHumanSortOverlay, len(p.Overlays))
	for i, v := range owned.Overlays {
		next.Overlays[i] = nativeHumanSortOverlay(v)
	}
	next.Explored = make([]nativeHumanSortFog, len(p.Explored))
	for i, v := range owned.Fog {
		next.Explored[i] = nativeHumanSortFog(v)
	}
	return &next
}

func (s *nativeSourceResolutionSession) observeNativeSourceHumanSort(ref NativeSourceCallbackReference, slot *NativeSourceSchedulerSlot) (*NativeSourceHumanSortProvenance, error) {
	if !s.processing {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackBeginScheduler, s.actor); err != nil {
		return nil, err
	}
	cursor, err := nativeParticipantCursorFor(*s.state, s.actor, s.runtime)
	if err != nil || cursor == nil || cursor.MapAnalysis == nil || s.state.Topology == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	cities, err := SourceActorCityRoster(*s.state, s.actor)
	if err != nil {
		return nil, err
	}
	nation := nationForID(s.state, nationForPlayer(*s.state, s.actor))
	if nation == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	p := &NativeSourceHumanSortProvenance{Callback: ref, Map: cursor.MapAnalysis, Strategy: cursor.CurrentStrategy, Goals: slot.Goals, CityIDs: cities, Grid: *s.state.Topology, Cells: []nativeHumanSortCell{}, Units: []nativeHumanSortUnit{}, Armies: []nativeHumanSortArmy{}, Cities: []nativeHumanSortCity{}, Blockers: []nativeHumanSortBlocker{}, Overlays: []nativeHumanSortOverlay{}, Explored: []nativeHumanSortFog{}, Gold: nation.Gold, Advances: slices.Clone(nation.Advances)}
	if p.Advances == nil {
		p.Advances = []string{}
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	if s.state.NativeSourceTurn.EmpireBounds == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	p.Bounds = s.state.NativeSourceTurn.EmpireBounds.Slots[*player.NativeIndex]
	visible := MovementSight(*s.state, s.actor, true)
	geometry := make([]nativeHumanSortPoint, len(s.state.Tiles))
	for i, tile := range s.state.Tiles {
		geometry[i] = nativeHumanSortPoint{tile.ID, tile.X, tile.Y}
		if visible[tile.ID] {
			p.Cells = append(p.Cells, nativeHumanSortCell(tile))
		}
	}
	p.Geometry, err = ownSortGeometry(geometry)
	if err != nil {
		return nil, err
	}
	for _, u := range s.state.Units {
		if u.OwnerID == s.actor {
			p.Units = append(p.Units, observeHumanSortUnit(u))
		} else if MovementUnitVisible(*s.state, s.actor, visible, u) {
			p.Blockers = append(p.Blockers, nativeHumanSortBlocker{u.ID, u.OwnerID, u.TileID, u.TransportID, u.ZOC})
		}
	}
	for _, a := range s.state.Armies {
		if a.OwnerID == s.actor {
			p.Armies = append(p.Armies, nativeHumanSortArmy(a))
		}
	}
	for _, c := range s.state.Cities {
		if c.OwnerID == s.actor || visible[c.TileID] {
			p.Cities = append(p.Cities, nativeHumanSortCity{c.ID, c.OwnerID, c.TileID})
		}
	}
	for _, o := range s.state.Overlays {
		if visible[o.TileID] {
			p.Overlays = append(p.Overlays, nativeHumanSortOverlay(o))
		}
	}
	for _, f := range s.state.Fog {
		if f.PlayerID == s.actor {
			p.Explored = append(p.Explored, nativeHumanSortFog(f))
		}
	}
	if row := nativeDiplomaticParticipantFor(s.state, s.actor); row != nil {
		p.Incursion = row.Incursion
	}
	// Wonder-obsolescence/global-radar families require their own retained
	// observation dependencies; do not invent an empty historical wonder list.
	for _, w := range s.state.Wonders {
		if w.OwnerID == s.actor && !w.Destroyed {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return cloneNativeSourceHumanSortProvenance(p), s.pollContext()
}

// Projection only for pure routing/math. It deliberately has NO event queue,
// participant factory, scheduler work, resource roster or command origin.
func (p *NativeSourceHumanSortProvenance) routeObservation(state State, actor string) (State, map[string]bool, error) {
	out := State{Rules: state.Rules, Topology: &p.Grid, Players: state.Players, Phase: PhaseState{Turn: p.Callback.FrameTurn}}
	if err := p.Grid.Validate(); err != nil {
		return out, nil, err
	}
	n := p.Geometry.len()
	// Check exact rectangular coverage without multiplying untrusted dimensions.
	if n/p.Grid.Width != p.Grid.Height || n%p.Grid.Width != 0 {
		return out, nil, ErrNativeSourceFrameUnavailable
	}
	out.Tiles = make([]Tile, 0, n)
	seen := make(map[string]bool, len(p.Cells))
	points := make(map[string]nativeHumanSortPoint, n)
	coords := make(map[[2]int]bool, n)
	for g := range p.Geometry.all {
		if !physicalBodyToken(g.ID) || points[g.ID].ID != "" || coords[[2]int{g.X, g.Y}] || g.X < 0 || g.Y < 0 || g.X >= p.Grid.Width || g.Y >= p.Grid.Height {
			return out, nil, ErrNativeSourceFrameUnavailable
		}
		points[g.ID] = g
		coords[[2]int{g.X, g.Y}] = true
		out.Tiles = append(out.Tiles, Tile{ID: g.ID, X: g.X, Y: g.Y})
	}
	cells := make(map[string]Tile, len(p.Cells))
	for _, v := range p.Cells {
		t := Tile(v)
		g, ok := points[t.ID]
		if !ok || seen[t.ID] || g.X != t.X || g.Y != t.Y || t.Terrain == "" {
			return out, nil, ErrNativeSourceFrameUnavailable
		}
		if err := validateSourceCellEnvironment(out, t); err != nil {
			return out, nil, err
		}
		cells[t.ID] = t
		seen[t.ID] = true
	}
	for i := range out.Tiles {
		if t, ok := cells[out.Tiles[i].ID]; ok {
			out.Tiles[i] = t
		}
	}
	ids := map[string]bool{}
	for _, v := range p.Units {
		u := v.unit()
		if ids[u.ID] || !physicalBodyToken(u.ID) || u.OwnerID != actor || points[u.TileID].ID == "" || !validNativeUnitHealth(u.NativeHealth) || !validNativeUnitMovement(u.NativeMovement) {
			return out, nil, ErrNativeSourceFrameUnavailable
		}
		ids[u.ID] = true
		out.Units = append(out.Units, u)
	}
	for _, b := range p.Blockers {
		if ids[b.ID] || !physicalBodyToken(b.ID) || b.OwnerID == actor || points[b.TileID].ID == "" {
			return out, nil, ErrNativeSourceFrameUnavailable
		}
		ids[b.ID] = true
		out.Units = append(out.Units, Unit{ID: b.ID, OwnerID: b.OwnerID, TileID: b.TileID, TransportID: b.TransportID, ZOC: b.ZOC})
	}
	ids = map[string]bool{}
	for _, v := range p.Armies {
		a := Army(v)
		if ids[a.ID] || !physicalBodyToken(a.ID) || a.OwnerID != actor || len(a.UnitIDs) != 1 || !nativeArmyOrdersKnownEmpty(a) {
			return out, nil, ErrNativeSourceFrameUnavailable
		}
		u, ok := unitByID(out, a.UnitIDs[0])
		if !ok || u.OwnerID != actor || u.ArmyID != a.ID {
			return out, nil, ErrNativeSourceFrameUnavailable
		}
		ids[a.ID] = true
		out.Armies = append(out.Armies, a)
	}
	for _, u := range p.Units {
		if !ids[u.ArmyID] {
			return out, nil, ErrNativeSourceFrameUnavailable
		}
	}
	ids = map[string]bool{}
	var ownCities []string
	for _, c := range p.Cities {
		if ids[c.ID] || !physicalBodyToken(c.ID) || points[c.TileID].ID == "" || c.OwnerID != actor && !seen[c.TileID] {
			return out, nil, ErrNativeSourceFrameUnavailable
		}
		ids[c.ID] = true
		out.Cities = append(out.Cities, City{ID: c.ID, OwnerID: c.OwnerID, TileID: c.TileID})
		if c.OwnerID == actor {
			ownCities = append(ownCities, c.ID)
		}
	}
	if !slices.Equal(ownCities, p.CityIDs) {
		return out, nil, ErrNativeSourceFrameUnavailable
	}
	for _, v := range p.Overlays {
		o := TileOverlay(v)
		if !seen[o.TileID] {
			return out, nil, ErrNativeSourceFrameUnavailable
		}
		out.Overlays = append(out.Overlays, o)
	}
	ids = map[string]bool{}
	for _, value := range p.Explored {
		f := FogObservation(value)
		id := f.TileID
		if f.PlayerID != actor || f.Turn < 1 || f.Turn > p.Callback.FrameTurn || ids[id] || points[id].ID == "" {
			return out, nil, ErrNativeSourceFrameUnavailable
		}
		ids[id] = true
		out.Fog = append(out.Fog, f)
	}
	// Only own economy facts consumed by these kernels, no foreign private state.
	out.Nations = []Nation{{ID: nationForPlayer(state, actor), Gold: p.Gold, Advances: p.Advances}}
	return out, seen, nil
}

func nativeSourceHumanSortWaitingPass(state State, ref NativeSourceCallbackReference) (uint64, error) {
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return 0, ErrNativeSourceFrameUnavailable
	}
	p := state.NativeSourceTurn.Events
	var serial uint64
	events := slices.Clone(p.Queue)
	if p.Current != nil {
		events = append(events, *p.Current)
	}
	for _, e := range events {
		if e.Kind != NativeSourceEventProcessMatches || e.Actor != ref.Actor || e.PlayerRound != ref.PlayerRound || e.Turn != ref.FrameTurn || e.MatchCycle != 0 || e.SubjectID != "" || e.Serial <= ref.EventSerial || e.Serial >= p.NextSerial {
			continue
		}
		if serial != 0 {
			return 0, ErrNativeSourceFrameUnavailable
		}
		serial = e.Serial
	}
	if serial == 0 {
		return 0, ErrNativeSourceFrameUnavailable
	}
	return serial, nil
}

// A background Sort replay has one immutable viewer observation, actor and
// rules. Reuse its spatial facts, not route results: each group still checks
// movement permissions, budgets and paths independently. The cache is private
// to this synchronous call; caller-controlled contexts get fresh facts.
type nativeHumanSortRoutePreparation struct {
	// routeObservation copies all tile IDs and coordinates into a private slice.
	// Even a borrowed Err cannot edit these keys through the provenance graph.
	geometryOnly        bool
	borrowedObservation *historicalBidRead
	visibleCells        []bool
	geometry            *movementRouteGeometry
	index               *movementSpatialIndex
}

func (p *nativeHumanSortRoutePreparation) spatialIndex(observation State, actor string, r *rules.RuntimeRules) *movementSpatialIndex {
	if p == nil {
		return prepareMovementSpatialIndex(observation, actor, r)
	}
	if p.geometryOnly {
		p.geometry = prepareMovementRouteGeometry(observation, p.geometry)
		return prepareMovementSpatialIndexWithGeometry(observation, actor, r, p.geometry)
	}
	if p.index == nil {
		p.index = prepareMovementSpatialIndex(observation, actor, r)
	}
	return p.index
}

func nativeSourceHumanObservedBid(ctx context.Context, observation State, visible map[string]bool, p *NativeSourceHumanSortProvenance, goal NativeSourceGoal, squad retail.AllocationSquad, d goalpolicy.OriginalGoalPolicy, strategy *rules.OriginalAIEffectiveRecord, r *rules.RuntimeRules, routing *nativeHumanSortRoutePreparation) (retail.AllocationBid, retail.AllocationStrength, error) {
	bid := retail.AllocationBid{GoalID: nativeSourceGoalAllocationID(goal), AgentID: squad.ID, Value: retail.BadUtility}
	var fresh retail.AllocationStrength
	if len(squad.Agents) != 1 {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	a := squad.Agents[0]
	if goal.Evaluation.Explore != nil && (a.Dead || !a.Executable || a.Class&d.RequiredClass == 0) {
		return bid, fresh, nil
	}
	if goal.Evaluation.Settlement != nil && !nativeSourceSettlementAgentCanBid(squad, d.RequiredClass) {
		return bid, fresh, nil
	}
	if a.Dead || !a.Executable {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	if goal.Evaluation.City != nil && d.RequiredClass&a.Class != d.RequiredClass {
		return bid, fresh, nil
	}
	army, ok := armyByID(&observation, squad.ID)
	if !ok || len(army.UnitIDs) != 1 || !nativeArmyOrdersKnownEmpty(*army) {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	unit, ok := unitByID(observation, army.UnitIDs[0])
	if !ok || unit.OwnerID != p.Callback.Actor || !validNativeUnitMovement(unit.NativeMovement) {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	if unit.TransportID != "" || unit.InSpace || unit.NativeMovement.Current <= 0 {
		if goal.Evaluation.Settlement != nil {
			return bid, fresh, nil
		}
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	def, ok := r.Unit(unit.TypeID)
	if !ok || def.TacticalClass == nil || def.OriginalClass == nil {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	if def.MaxFuel != 0 || def.TransportCapacity != 0 {
		if goal.Evaluation.Settlement != nil && def.NativeSettlement != nil {
			return bid, fresh, nil
		}
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	priority, ok := nativeSourcePriorityFloor(goal)
	if !ok {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	facts := retail.BidFacts{PretestPassed: true, IncursionAllowed: true, TargetOwner: -1, Special: a.Class&retail.ClassSpecial != 0, MinimumMovement: unit.NativeMovement.Current}
	preparedRoute := func() *preparedMovementRoute {
		order := MovementOrder{PlayerID: p.Callback.Actor, UnitID: unit.ID, ArmyID: army.ID, UnitIDs: slices.Clone(army.UnitIDs), TileID: unit.TileID, TargetX: goal.X, TargetY: goal.Y}
		allowance := def.Movement
		if allowance < 1 {
			allowance = r.Starter.Movement
		}
		group := movementRouteGroup{movers: []*Unit{unit}, domains: movementDomains(observation, *unit), armyMax: max(1, allowance), allAir: unit.Domain == DomainAir, pretty: true}
		return &preparedMovementRoute{state: observation, known: observation, order: order, runtime: r, visible: visible, spatial: routing.spatialIndex(observation, p.Callback.Actor, r), group: group}
	}
	switch {
	case goal.Evaluation.Explore != nil:
		route := preparedRoute()
		_, known, err := explorePreparedWithCellMask(ctx, route, true, routing.exploreCells())
		if err != nil || !known {
			return bid, fresh, err
		}
		from, ok := route.explorationTile(ctx, unit.TileID)
		if !ok {
			return bid, fresh, ErrNativeSourceFrameUnavailable
		}
		dx, dy := observation.TileDelta(from, Tile{X: goal.X, Y: goal.Y})
		facts.SquaredDistance = float64(dx*dx + dy*dy)
	case goal.Evaluation.Settlement != nil:
		if def.NativeSettlement == nil || d.Order.ID != "ORDER_SETTLE" {
			return bid, fresh, ErrNativeSourceFrameUnavailable
		}
		if !nativeSourceSettlementCapability(def.NativeSettlement, d.Targets) || !hasEffect(unit.Effects, EffectSettler) {
			return bid, fresh, nil
		}
		origin, originKnown := tileByID(observation, unit.TileID)
		target, targetKnown := nativeSourceSettlementPosition(observation, goal)
		if !originKnown || !targetKnown || unit.FirstMove == nil {
			return bid, fresh, ErrNativeSourceFrameUnavailable
		}
		if origin.ID != target.ID {
			_, ready, err := nativeSourceSettlementRoute(ctx, preparedRoute(), target)
			if err != nil || !ready {
				return bid, fresh, err
			}
		} else if !visible[target.ID] || target.OwnerID != "" || !nativeObservedFoundingSite(observation, visible, p.Callback.Actor, target) {
			return bid, fresh, nil
		}
		dx, dy := observation.TileDelta(origin, target)
		facts.SquaredDistance = float64(dx)*float64(dx) + float64(dy)*float64(dy)
		if !*unit.FirstMove {
			if err := validateNativeExecutingArmyReadiness(&observation, unit, r); err != nil {
				return bid, fresh, err
			}
		}
	case goal.Evaluation.City != nil:
		city, ok := cityByID(observation, goal.TargetCityID)
		if !ok || city.OwnerID != p.Callback.Actor || unit.TileID != city.TileID || !nativeSourceZeroStepMoveOrder(d.Order) || d.RallyFirst || d.RequiredClass&retail.ClassBombard != 0 || def.NativeMovement == nil || def.OriginalClass.Nuclear || def.OriginalClass.CanBombard || def.Domain != DomainLand || p.Gold < d.Order.Gold || p.Incursion == nil {
			return bid, fresh, ErrNativeSourceFrameUnavailable
		}
		player, _ := playerByIDValue(observation, p.Callback.Actor)
		if player.NativeIndex == nil {
			return bid, fresh, ErrNativeSourceFrameUnavailable
		}
		facts.TargetOwner = *player.NativeIndex
		facts.IncursionAllowed = p.Incursion.Mask&(uint32(1)<<uint(*player.NativeIndex)) != 0
		facts.ZOC = def.ZOC
		facts.Attack = def.Attack
	default:
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	for _, advance := range def.ObsoleteBy {
		facts.Obsolete = facts.Obsolete || slices.Contains(p.Advances, advance)
	}
	raw, ok := strategy.Scalar("DistanceModifierFactor")
	if !ok {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	modifier, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return bid, fresh, err
	}
	bid.Value, err = retail.MatchingValue(retail.Utility(priority), retail.BidWeights{DistanceModifier: retail.Utility(modifier), Obsolete: d.ObsoleteArmyBonus, Trespassing: d.TrespassingArmyBonus}, facts)
	if err != nil {
		return bid, fresh, err
	}
	strength, err := nativeSourceArmyRawStrength(ctx, observation, p.Callback.Actor, army.ID, r)
	if err != nil {
		return bid, fresh, err
	}
	strength.Agents = int64(len(army.UnitIDs))
	return bid, retail.AllocationStrength{AgentID: army.ID, Strength: strength}, nil
}

// Historical replay binds allocation inputs to their original source producers,
// not to numerical hashes or a census/geometry reconstructed at load time.
func validateNativeSourceHumanSortProvenance(ctx context.Context, state State, actor string, p *NativeSourceHumanSortProvenance, ref NativeSourceCallbackReference, input retail.AllocationInput, r *rules.RuntimeRules) error {
	return newNativeSchedulerReferenceValidator(state, actor, r).humanSortProvenance(ctx, p, ref, input)
}

// The archived allocation receipt never supplies these live facts. In particular,
// an old Map, incursion or original goal list can still be rebound at the same revision.
func (refs *nativeSchedulerReferenceValidator) humanSortLiveJoins(ctx context.Context, p *NativeSourceHumanSortProvenance, ref NativeSourceCallbackReference, cityCount int, catalogRead nativeValidationCatalog) (*NativeParticipantCursor, error) {
	state, actor, r := refs.state, refs.actor, refs.runtime
	if p == nil || state.Topology == nil || p.Grid != *state.Topology || p.Geometry.data == nil || p.Cells == nil || p.Units == nil || p.Armies == nil || p.Cities == nil || p.Blockers == nil || p.Overlays == nil || p.Explored == nil || p.Advances == nil || p.Callback != ref || p.Map == nil || p.Map.OwnCityCount == nil || *p.Map.OwnCityCount != int64(len(p.CityIDs)) || cityCount != len(p.CityIDs) || p.Goals == nil || p.CityIDs == nil || p.Gold < 0 {
		return nil, fmt.Errorf("human Sort producer envelope: %w", ErrNativeSourceFrameUnavailable)
	}
	var cursor *NativeParticipantCursor
	var err error
	if ctx == context.Background() {
		// No caller checkpoint can intervene between slot admission and this
		// historical read. Do not use the prepared cursor after a borrowed Err.
		cursor, err = refs.readActorCursor()
	} else {
		cursor, err = nativeParticipantCursorFor(state, actor, r)
	}
	if err != nil {
		return nil, err
	}
	if cursor == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	shadow := *cursor
	shadow.MapAnalysis = p.Map
	if err := validateNativeParticipantMapWithCatalog(state, &shadow, catalogRead); err != nil {
		return nil, err
	}
	m := p.Map.Callback
	if m.FrameTurn != ref.FrameTurn || m.PlayerRound != ref.PlayerRound || m.ParticipantInvocation != ref.ParticipantInvocation || m.EventSerial >= ref.EventSerial || m.FrameGeneration >= ref.FrameGeneration {
		return nil, fmt.Errorf("human Sort Map clock: %w", ErrNativeSourceFrameUnavailable)
	}
	if err := refs.humanSortCursorJoins(p, ref, cursor); err != nil {
		return nil, err
	}
	return cursor, nil
}

// Run on every scheduler read, even for an already proven edge. A historical
// observation never substitutes for the selected cursor, diplomacy row or the
// current goal writer.
func (refs *nativeSchedulerReferenceValidator) humanSortCursorJoins(p *NativeSourceHumanSortProvenance, ref NativeSourceCallbackReference, cursor *NativeParticipantCursor) error {
	state, actor := refs.state, refs.actor
	m := p.Map.Callback
	if cursor.MapAnalysis != nil && cursor.MapAnalysis.Callback == m && !reflect.DeepEqual(cursor.MapAnalysis, p.Map) {
		return fmt.Errorf("human Sort original Map changed: %w", ErrNativeSourceFrameUnavailable)
	}
	if cursor.Invocation == ref.ParticipantInvocation && !equalRetainedSortStrategy(cursor.CurrentStrategy, p.Strategy) {
		return fmt.Errorf("human Sort retained strategy changed: %w", ErrNativeSourceFrameUnavailable)
	}
	if p.Incursion != nil {
		row := nativeDiplomaticParticipantFor(&state, actor)
		if row == nil {
			return ErrNativeSourceFrameUnavailable
		}
		copy := *row
		copy.Incursion = p.Incursion
		// The same actor cursor was validated above. No context poll or
		// state write intervenes before checking the historical incursion.
		if err := validateIncursionWithCursor(state, copy, cursor); err != nil {
			return err
		}
		if p.Incursion.Callback.FrameGeneration >= ref.FrameGeneration || p.Incursion.Callback.PlayerRound > ref.PlayerRound || p.Incursion.Callback.ParticipantInvocation > ref.ParticipantInvocation {
			return ErrNativeSourceFrameUnavailable
		}
	}
	player, _ := playerByIDValue(state, actor)
	slot := state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	if slot.Work != nil && slot.Work.LastGoalChanges != nil && *slot.Work.LastGoalChanges == ref && !equalHistoricalGoals(slot.Goals, p.Goals) {
		return fmt.Errorf("human Sort original goals changed: %w", ErrNativeSourceFrameUnavailable)
	}
	return nil
}

func (refs *nativeSchedulerReferenceValidator) humanSortProvenance(ctx context.Context, p *NativeSourceHumanSortProvenance, ref NativeSourceCallbackReference, input retail.AllocationInput) error {
	state, actor, r := refs.state, refs.actor, refs.runtime
	if err := ctx.Err(); err != nil {
		return err
	}
	catalogRead := refs.humanSortCatalog(ctx)
	cursor, err := refs.humanSortLiveJoins(ctx, p, ref, input.Cities, catalogRead)
	if err != nil {
		return err
	}
	m := p.Map.Callback
	program, err := catalogRead.program()
	if err != nil {
		return err
	}
	var explore *nativeExploreStaticPreparation
	if ctx == context.Background() {
		explore = refs.preparation
		if explore == nil {
			explore = &nativeExploreStaticPreparation{producers: &exploreSweepProducers{}, runtime: r, rulesHash: state.Rules.ContentHash, scanProgram: program}
		}
	}
	strategy, err := explore.strategy(program, p.Strategy)
	if err != nil {
		return err
	}
	budgets, err := explore.strategyGoals(strategy)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(input.Budgets, budgets) {
		return fmt.Errorf("human Sort strategy budgets changed: %w", ErrNativeSourceFrameUnavailable)
	}
	policies, err := explore.policiesForReplay(ctx, state.Rules.ContentHash, r, program)
	if err != nil {
		return err
	}
	bidInputs := humanSortBidInputs{actor: actor, pin: state.Rules, players: state.Players, provenance: p, runtime: r, squads: input.Squads}
	read, err := bidInputs.prepareObservation(ctx)
	if err != nil {
		return fmt.Errorf("human Sort route observation: %w", err)
	}
	var bounds humanSortBoundsRead
	var replayRefs *nativeSchedulerReferenceValidator
	routing := nativeHumanSortRoutePreparation{geometryOnly: ctx != context.Background()}
	if routing.geometryOnly {
		routing.borrowedObservation = &read
	}
	cached := read.cached
	// Background replay has no caller callbacks between goals. A live context
	// can run caller code (even via Err), so retain its fresh per-goal reads.
	if ctx == context.Background() {
		replayRefs = refs
		replayRefs.bindValidatedCursor(cursor)
	}
	var goals []retail.AllocationGoal
	var bids []retail.AllocationBid
	var strengths []retail.AllocationStrength
	sequences := map[uint64]bool{}
	catalog := newSchedulerCatalogScan(program)
	for i := 0; i < len(p.Goals); i++ {
		// On an exact key, every row in this previously processed run has
		// the same callback. Its map bounds, strategy, runtime, historical
		// evidence and topology are unchanged (Grid was checked above).
		// The live actor/clock bounds are not part of that key. Check them
		// at the first row, before any subsequent city/settlement checks.
		if cached != nil && i == cached.exploration.start && len(cached.exploration.goals) != 0 {
			if err := replayRefs.validate(ref); err != nil {
				return err
			}
			goals = append(goals, cached.exploration.goals...)
			i += len(cached.exploration.goals) - 1
			continue
		}
		g := p.Goals[i]
		definition, known := catalog.position(g.TypeID, g.Created.Callback)
		if !known || definition.Ordinal != g.TypeIndex || g.Created.Actor != actor || g.Created.EventActor != actor || g.Created.RulesHash != ref.RulesHash || g.Created.ProgramHash != ref.ProgramHash || g.Created.NativeIdentityHash != ref.NativeIdentityHash || g.Created.Version != ref.Version || g.Created.FrameGeneration >= ref.FrameGeneration || g.Created.EventSerial >= ref.EventSerial {
			return ErrNativeSourceFrameUnavailable
		}
		if sequences[g.Sequence] || g.Sequence == 0 || g.TypeIndex < 0 || g.Evaluation == nil || g.Evaluation.Callback != ref {
			return ErrNativeSourceFrameUnavailable
		}
		sequences[g.Sequence] = true
		e := g.Evaluation
		if nativeSourceUnrankedGoal(g) {
			continue
		}
		refs := replayRefs
		if refs == nil {
			refs = newNativeSchedulerReferenceValidator(state, actor, r)
		}
		var mapRef NativeSourceCallbackReference
		var retained rules.OriginalAIRetainedStrategy
		switch {
		case e.Explore != nil:
			mapRef = e.Explore.MapCallback
			retained = e.Explore.Strategy
			err = validateNativeSourceExploreDecisionWithRefs(g, explore, refs)
		case e.Settlement != nil:
			mapRef = e.Settlement.MapCallback
			retained = e.Settlement.Strategy
			err = validateNativeSourceSettlementEvaluationWithRefs(g, explore, refs)
			if err == nil {
				err = explore.validateSettlementDecision(state.Rules.ContentHash, g, r)
			}
		case e.City != nil:
			mapRef = e.City.MapCallback
			retained = e.City.Strategy
			err = explore.validateCityEvaluation(g, refs)
		default:
			return ErrNativeSourceFrameUnavailable
		}
		if err != nil {
			return err
		}
		if mapRef != m || !equalRetainedSortStrategy(retained, p.Strategy) {
			return ErrNativeSourceFrameUnavailable
		}
		if err := bounds.validateGoalMap(p, g); err != nil {
			return err
		}
		reader, known := explore.goalReader(policies, g.TypeID)
		priority, ok := nativeSourcePriorityFloor(g)
		needed := nativeSourceDecisionNeeded(g)
		if !known || !ok || needed == nil {
			return ErrNativeSourceFrameUnavailable
		}
		d := reader.definition
		goals = append(goals, retail.AllocationGoal{ID: nativeSourceGoalAllocationID(g), TypeID: g.TypeID, Sequence: g.Sequence, TypeOrder: uint32(g.TypeIndex), Priority: retail.Utility(priority), RequiredClass: d.RequiredClass, Needed: *needed, Incremental: d.Incremental})
		if priority == int64(retail.BadUtility) || cached != nil {
			continue
		}
		for _, squad := range input.Squads {
			bid, fresh, err := nativeSourceHumanObservedBid(ctx, read.observation, read.visible, p, g, squad, d, strategy, r, &routing)
			if err != nil {
				return fmt.Errorf("retained human source bid %s/%s: %w", g.TypeID, squad.ID, err)
			}
			bids = append(bids, bid)
			if fresh.AgentID != "" {
				found := false
				for _, old := range strengths {
					if old.AgentID == fresh.AgentID {
						if old != fresh {
							return ErrNativeSourceFrameUnavailable
						}
						found = true
					}
				}
				if !found {
					strengths = append(strengths, fresh)
				}
			}
		}
	}
	if cached != nil {
		bids, strengths = cached.bids, cached.strengths
	}
	goalsEqual, bidsEqual, strengthsEqual := equalFlatSortRows(goals, input.Goals), equalFlatSortRows(bids, input.Bids), equalFlatSortRows(strengths, input.FreshStrengths)
	if !goalsEqual || !bidsEqual || !strengthsEqual {
		return fmt.Errorf("human Sort source input differs goals=%v bids=%v strengths=%v: %w", goalsEqual, bidsEqual, strengthsEqual, ErrNativeSourceFrameUnavailable)
	}
	if ctx == context.Background() && cached == nil && len(bids) > 0 {
		bidInputs.remember(bids, strengths, goals)
	}
	return ctx.Err()
}

func (refs *nativeSchedulerReferenceValidator) humanSortCatalog(ctx context.Context) nativeValidationCatalog {
	c := validationCatalogForRuntime(refs.runtime)
	if ctx == context.Background() {
		c.verified = refs.scanProgram
	}
	return c
}
