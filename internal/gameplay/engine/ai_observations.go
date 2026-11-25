package engine

import "maps"

// Private observation facts are durably coupled to accepted ordinary command
// events, never to an independent mutable AI store. Legacy games emit none.
const AIObservationVersion = "ctp2-2003-ai-own-city-events-v1"
const (
	AICityCreated           = "city-created"
	AICityCaptured          = "city-captured"
	AICityLost              = "city-lost"
	AICityPopulationChanged = "city-population-changed"
)

type AICityObservation struct {
	Founding           *AIFoundingEvidence `json:"founding,omitempty"`
	Ordinal            int                 `json:"ordinal"`
	Turn               int                 `json:"turn"`
	Kind               string              `json:"kind"`
	PlayerID           string              `json:"player_id"`
	CityID             string              `json:"city_id"`
	TypeID             string              `json:"type_id,omitempty"`
	TileID             string              `json:"tile_id"`
	PositionKnown      bool                `json:"position_known"`
	X                  int                 `json:"x"`
	Y                  int                 `json:"y"`
	Population         int                 `json:"population"`
	PreviousPopulation int                 `json:"previous_population,omitempty"`
}
type AIObservationBatch struct {
	LifecycleSchema    string                       `json:"lifecycle_schema,omitempty"`
	Lifecycle          []NativeLifecycleObservation `json:"lifecycle,omitempty"`
	PhysicalBodySchema string                       `json:"physical_body_schema,omitempty"`
	PhysicalBodies     []AIPhysicalBodyObservation  `json:"physical_bodies,omitempty"`
	OrdinaryBodySchema string                       `json:"ordinary_body_schema,omitempty"`
	OrdinaryBodies     []AIOrdinaryBodyObservation  `json:"ordinary_bodies,omitempty"`
	DiplomacySchema    string                       `json:"diplomacy_schema,omitempty"`
	Diplomacy          []AIDiplomaticObservation    `json:"diplomacy,omitempty"`
	Schema             string                       `json:"schema"`
	GameID             int64                        `json:"game_id"`
	RulesHash          string                       `json:"rules_hash"`
	CatalogHash        string                       `json:"catalog_hash"`
	Cities             []AICityObservation          `json:"cities"`
	ProductionSchema   string                       `json:"production_schema,omitempty"`
	Production         []AIProductionObservation    `json:"production,omitempty"`
	RejectionSchema    string                       `json:"rejection_schema,omitempty"`
	Rejections         []AIRejectionObservation     `json:"rejections,omitempty"`
}

// This transient, non-serialized trace is created only inside accepted-mechanics
// execution. Initial Apply cloning discards any caller-supplied trace. Internal
// trial/round clones explicitly copy entries, sharing only immutable geometry.
type aiObservationTrace struct {
	nativeReplyDate     *NativeSourceWarDate // immutable only during ordinary reply execution; never persisted
	nuclearExecution    *nativeNuclearExecution
	nativeArmyCommandID string
	nativeArmyMints     map[nativeArmyMintKey]uint64
	physicalQueue       map[nativePhysicalQueueKey]*NativeQueuedPhysicalBinding
	lifecycle           []NativeLifecycleObservation
	physicalBodies      []AIPhysicalBodyObservation
	physicalRecorder    *aiPhysicalBodyRecorder
	ordinaryBodies      []AIOrdinaryBodyObservation
	diplomacy           []AIDiplomaticObservation
	coordinates         map[string][2]int
	cities              []AICityObservation
	production          []AIProductionObservation
	rejections          []AIRejectionObservation

	annualBarbarianBirths map[uint64]nativeAnnualBarbarianArmyBirth
	matchedRuinArmy       *nativeMatchedRuinArmyBirth
}

func copyAIObservationTrace(next *State, previous State) {
	if previous.AIObservationTrace == nil {
		return
	}
	trace := *previous.AIObservationTrace
	trace.nuclearExecution = nil
	trace.diplomacy = cloneDiplomaticObservations(trace.diplomacy)
	trace.nativeArmyMints = copyNativeArmyMints(trace.nativeArmyMints)
	trace.annualBarbarianBirths = maps.Clone(trace.annualBarbarianBirths)
	trace.matchedRuinArmy = copyMapValue(trace.matchedRuinArmy)
	trace.physicalQueue = cloneNativePhysicalQueueBatch(trace.physicalQueue)
	trace.lifecycle = cloneNativeLifecycleObservations(trace.lifecycle)
	trace.cities = cloneAICityObservations(trace.cities)
	trace.production = append([]AIProductionObservation(nil), trace.production...)
	trace.rejections = cloneAIEvidenceRejections(trace.rejections)
	trace.ordinaryBodies = cloneAIOrdinaryBodies(trace.ordinaryBodies)
	trace.physicalBodies = cloneAIPhysicalBodies(trace.physicalBodies)
	trace.physicalRecorder = cloneAIPhysicalRecorder(trace.physicalRecorder)
	next.AIObservationTrace = &trace
}
func observesAIOwner(state *State, owner string) bool {
	if state == nil || state.AIControl == nil || state.AIControl.Version != AIControllerVersion {
		return false
	}
	for _, player := range state.Players {
		if player.ID == owner {
			return player.Controller == ControllerAI
		}
	}
	return false
}
func recordAICityObservation(state *State, kind string, city City, previousPopulation int) {
	recordNativeSourceCityBounds(state, kind, city)
	recordAICityObserverData(state, kind, city, previousPopulation)
}

// Observer history is distinct from the queued source CityInfluenceChanged
// callback. A source population handler must not advance MapAnalysis bounds
// early (or at all when no influence event was actually enqueued).
func recordAICityObserverData(state *State, kind string, city City, previousPopulation int) {
	// Lost is the shared actual death/ownership callback, including humans.
	// Lifetime invalidation must precede observer filtering and same-ID reuse.
	if kind == AICityLost {
		invalidateNativeNuclearCity(state, city.ID)
	}
	if !observesAIOwner(state, city.OwnerID) {
		return
	}
	if state.AIObservationTrace == nil {
		state.AIObservationTrace = &aiObservationTrace{}
	}
	if state.AIObservationTrace.coordinates == nil {
		coordinates := make(map[string][2]int, len(state.Tiles))
		for _, tile := range state.Tiles {
			coordinates[tile.ID] = [2]int{tile.X, tile.Y}
		}
		state.AIObservationTrace.coordinates = coordinates
	}
	trace := state.AIObservationTrace
	// Do not drop a real ownership/population event for malformed legacy map
	// references or invent known (0,0); consumers must retain missing geometry.
	position, known := trace.coordinates[city.TileID]
	trace.cities = append(trace.cities, AICityObservation{PositionKnown: known, Ordinal: len(trace.cities), Turn: state.Phase.Turn, Kind: kind, PlayerID: city.OwnerID, CityID: city.ID, TypeID: city.TypeID, TileID: city.TileID, X: position[0], Y: position[1], Population: city.Population, PreviousPopulation: previousPopulation})
	if kind == AICityLost {
		recordDiplomaticOwnCityLossUnsupported(state, city.OwnerID)
	}
}
func recordAICityPopulation(state *State, city City, previousPopulation int) {
	if city.Population != previousPopulation {
		recordAICityObservation(state, AICityPopulationChanged, city, previousPopulation)
	}
}
func takeAIObservationBatch(state *State) *AIObservationBatch {
	trace := state.AIObservationTrace
	state.AIObservationTrace = nil
	if trace == nil || len(trace.cities) == 0 && len(trace.production) == 0 && len(trace.rejections) == 0 && len(trace.ordinaryBodies) == 0 && len(trace.diplomacy) == 0 && len(trace.physicalBodies) == 0 && len(trace.lifecycle) == 0 || state.AIControl == nil {
		return nil
	}
	control := state.AIControl
	batch := &AIObservationBatch{Schema: AIObservationVersion, GameID: control.GameID, RulesHash: control.RulesHash, CatalogHash: control.CatalogHash, Cities: cloneAICityObservations(trace.cities)}
	if batch.Cities == nil {
		batch.Cities = []AICityObservation{}
	}
	if len(trace.production) > 0 {
		batch.ProductionSchema = AIProductionObservationVersion
		batch.Production = append([]AIProductionObservation(nil), trace.production...)
	}
	if len(trace.rejections) > 0 {
		batch.RejectionSchema = AIRejectionObservationVersion
		batch.Rejections = cloneAIEvidenceRejections(trace.rejections)
	}
	if len(trace.ordinaryBodies) > 0 {
		batch.OrdinaryBodySchema = AIOrdinaryBodyObservationVersion
		batch.OrdinaryBodies = cloneAIOrdinaryBodies(trace.ordinaryBodies)
	}
	if len(trace.diplomacy) > 0 {
		batch.DiplomacySchema = state.AIControl.DiplomaticHistoryVersion
		batch.Diplomacy = cloneDiplomaticObservations(trace.diplomacy)
	}
	if len(trace.physicalBodies) > 0 {
		batch.PhysicalBodySchema = AIPhysicalBodyObservationVersion
		batch.PhysicalBodies = cloneAIPhysicalBodies(trace.physicalBodies)
	}
	if len(trace.lifecycle) > 0 {
		batch.LifecycleSchema = NativeLifecycleJournalVersion
		batch.Lifecycle = cloneNativeLifecycleObservations(trace.lifecycle)
	}
	return batch
}
