// Package engine defines the pure, deterministic gameplay transition boundary.
package engine

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

const (
	StateSchemaV1   = 1
	CommandSchemaV1 = 1
	EventSchemaV1   = 1

	RNGDomainCombat        = "combat"
	RNGDomainSpecialAction = "special-action"
	RNGDomainAI            = "ai"
	RNGDomainRiot          = "riot"

	CommandNoop                  = "noop"
	CommandSetWar                = "set-war"
	CommandEstablishContact      = "establish-contact"
	CommandCancelResearchStop    = "cancel-research-stop"
	CommandProposeAgreement      = "propose-agreement"
	CommandRespondAgreement      = "respond-agreement"
	CommandSetGovernment         = "set-government"
	CommandSetScienceRate        = "set-science-rate"
	CommandSetPublicWorksRate    = "set-public-works-rate"
	CommandSetSocialPolicy       = "set-social-policy"
	CommandSetReadiness          = "set-readiness"
	CommandPass                  = "pass"
	CommandMoveUnit              = "move-unit"
	CommandDisband               = "disband-unit"
	CommandFortify               = "fortify-unit"
	CommandSleep                 = "sleep-unit"
	CommandWake                  = "wake-unit"
	CommandUpgradeUnit           = "upgrade-unit"
	CommandEmbark                = "embark-unit"
	CommandDisembark             = "disembark-unit"
	CommandGiftUnit              = "gift-unit"
	CommandPirateTrade           = "pirate-trade"
	CommandSpaceLaunch           = "space-launch"
	CommandArmyCreate            = "create-army"
	CommandArmyJoin              = "join-army"
	CommandArmyLeave             = "leave-army"
	CommandFoundCity             = "found-city"
	CommandRenameCity            = "rename-city"
	CommandDisbandCity           = "disband-city"
	CommandQueueProduction       = "queue-production"
	CommandCancelProduction      = "cancel-production"
	CommandEditProduction        = "edit-production"
	CommandRushBuy               = "rush-buy"
	CommandSellBuilding          = "sell-building"
	CommandSetSpecialists        = "set-specialists"
	CommandCreateTradeRoute      = "create-trade-route"
	CommandSetResearch           = "set-research"
	CommandSetResearchGoal       = "set-research-goal"
	CommandActivateGaia          = "activate-gaia"
	CommandSetResearchObjectGoal = "set-research-object-goal"
	CommandCombat                = "combat"
	CommandBombard               = "bombard"
	CommandNuclearAttack         = "nuclear-attack"
	CommandEstablishEmbassy      = "establish-embassy"
	CommandSoothsaying           = "soothsaying"
	CommandCauseUnhappiness      = "cause-unhappiness"
	CommandInciteRevolution      = "incite-revolution"
	CommandIndulgenceSales       = "indulgence-sales"
	CommandSlaveUprising         = "slave-uprising"
	CommandStealTechnology       = "steal-technology"
	CommandConvertCity           = "convert-city"
	CommandBioTerror             = "bio-terror"
	CommandNanoTerror            = "nano-terror"
	CommandPlague                = "plague"
	CommandSlaveRaid             = "slave-raid"
	CommandSettlerSlaveRaid      = "settler-slave-raid"
	CommandCreateFranchise       = "create-franchise"
	CommandInvestigateCity       = "investigate-city"
	CommandPlantNuke             = "plant-nuke"
	CommandAdvertise             = "advertise"
	CommandThrowParty            = "throw-party"
	CommandCreatePark            = "create-park"
	CommandAssassinateRuler      = "assassinate-ruler"
	CommandExpel                 = "expel"
	CommandInjoin                = "injoin"
	CommandReform                = "reform"
	CommandUndergroundRailway    = "underground-railway"
	CommandSue                   = "sue"
	CommandPillage               = "pillage"
	CommandTerraform             = "terraform"
	CommandBuildImprovement      = "build-improvement"
	CommandCancelTerraform       = "cancel-terraform"
	CommandRoundComplete         = "round-complete"
	CommandEndGame               = "end-game"
	CommandLeaveGame             = "leave-game"
	CommandTakeoverAI            = "takeover-ai"

	EventWarStateChanged          = "war.state_changed"
	EventContactEstablished       = "diplomacy.contact_established"
	EventAgreementProposed        = "diplomacy.agreement_proposed"
	EventAgreementResponded       = "diplomacy.agreement_responded"
	EventProductionRushed         = "production.rushed"
	EventGovernmentChanged        = "government.changed"
	EventScienceRateChanged       = "government.science_rate_changed"
	EventPublicWorksRateChanged   = "government.public_works_rate_changed"
	EventSocialPolicyChanged      = "government.social_policy_changed"
	EventReadinessChanged         = "government.readiness_changed"
	EventUnitMoved                = "unit.moved"
	EventCombatResolved           = "combat.resolved"
	EventBombarded                = "bombard.resolved"
	EventNuclearAttack            = "nuclear_attack.resolved"
	EventNuclearAttackFailed      = "nuclear_attack.failed"
	EventUnitDisbanded            = "unit.disbanded"
	EventUnitUpgraded             = "unit.upgraded"
	EventUnitLaunched             = "unit.launched"
	EventEmbassyEstablished       = "embassy.established"
	EventSoothsayingApplied       = "soothsaying.applied"
	EventCauseUnhappinessApplied  = "city.unhappiness_applied"
	EventCauseUnhappinessFailed   = "city.unhappiness_failed"
	EventRevolutionIncited        = "city.revolution_incited"
	EventRevolutionFailed         = "city.revolution_failed"
	EventIndulgenceSold           = "city.indulgence_sold"
	EventSlaveUprising            = "city.slave_uprising"
	EventSlaveUprisingFailed      = "city.slave_uprising_failed"
	EventTechnologyStolen         = "technology.stolen"
	EventTechnologyFailed         = "technology.failed"
	EventCityConverted            = "city.converted"
	EventCityConversionFailed     = "city.conversion_failed"
	EventBioTerrorApplied         = "city.bio_terror"
	EventNanoTerrorApplied        = "city.nano_terror"
	EventPlagueApplied            = "city.plague"
	EventTerrorFailed             = "city.terror_failed"
	EventSlaveRaidApplied         = "city.slave_raid"
	EventSlaveRaidFailed          = "city.slave_raid_failed"
	EventFranchiseCreated         = "city.franchise_created"
	EventFranchiseFailed          = "city.franchise_failed"
	EventCityInvestigated         = "city.investigated"
	EventCityInvestigationFailed  = "city.investigation_failed"
	EventNukePlanted              = "city.nuked"
	EventNukeFailed               = "city.nuke_failed"
	EventAdvertised               = "city.advertised"
	EventPartyThrown              = "diplomacy.party_thrown"
	EventUnitGifted               = "unit.gifted"
	EventTradeRoutePirated        = "trade_route.pirated"
	EventParkCreated              = "tile.park_created"
	EventRulerAssassinated        = "nation.ruler_assassinated"
	EventRulerAssassinationFailed = "nation.ruler_assassination_failed"
	EventUnitExpelled             = "unit.expelled"
	EventCityInjoined             = "city.injoined"
	EventCityReformed             = "city.reformed"
	EventUndergroundRailway       = "city.underground_railway"
	EventUndergroundRailwayFailed = "city.underground_railway_failed"
	EventCitySued                 = "city.sued"
	EventUnitsSued                = "unit.sued"
	EventSpecialistsChanged       = "city.specialists_changed"
	EventTradeRouteCreated        = "trade_route.created"
	EventTechnologyCapture        = "technology.capture"
	EventPillaged                 = "pillage.applied"
	EventTerraformQueued          = "terraform.queued"
	EventImprovementQueued        = "improvement.queued"
	EventTerraformCancelled       = "terraform.cancelled"
	EventTerminal                 = "terminal"
	EventPlayerDisconnected       = "player.disconnected"
	EventControllerChanged        = "player.controller_changed"

	DomainLand       = "land"
	DomainSea        = "sea"
	DomainAmphibious = "amphibious"
	DomainAir        = "air"
	DomainSpace      = "space"

	TerrainPlains = "plains"
	TerrainForest = "forest"
	TerrainOcean  = "ocean"

	PlayerActive    = "active"
	PlayerLeft      = "left"
	ControllerHuman = "human"
	ControllerAI    = "ai"
)

var (
	ErrUnknownStateSchema   = errors.New("unknown gameplay state schema")
	ErrUnknownCommandSchema = errors.New("unknown gameplay command schema")
	ErrRulesPinMismatch     = errors.New("rules pin mismatch")
)

// Clock, IDSource, and RNGSource make all nondeterministic inputs explicit.
type Clock interface{ Now() time.Time }
type IDSource interface{ Next() string }
type RNGSource interface {
	Next(domain string, state uint64) (nextState uint64, value uint64)
}

type Sources struct {
	gatewayEvidence    *lockedGatewayEvidence
	actorWriter        *LockedActorWriter
	nativeNuclearQueue *NativeDiplomaticNuclearQueueReference
	Clock              Clock
	IDs                IDSource
	RNG                RNGSource
	// Canonical-side read-only authentication, installed by the locked gateway.
	VerifyAIEvidence func(AIEvidenceRequest) error
	// Installed/overridden by the same locked command gateway, after old-work CAS.
	PrepareNativeParticipantProgress func(State, NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error)
	PrepareNativePolicyResult        func(State, NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error)
	lockedNativeIntent               *lockedNativeIntentRoute
	mapIntent                        lockedMapIntent
	nativeParticipantProgress        *NativeParticipantProgressAdmission
	context                          context.Context
	nativeSourceSession              *nativeSourceResolutionSession
	retainActorEvents                bool
	nativePreflight                  bool
}

// GenerationMetadata pins public map/catalog lineage without seeds or geography.
// Nil legacy metadata stays unknown; loading a save never regenerates its goods.
type GenerationMetadata struct {
	GeneratorVersion string `json:"generator_version"`
	ResourceCatalog  string `json:"resource_catalog,omitempty"`
}

type RulesPin struct {
	Version     string          `json:"version"`
	ContentHash string          `json:"content_hash"`
	Definitions json.RawMessage `json:"definitions"`
}

type TileOverlay struct {
	NativeWork          *NativeTerrainWorkState              `json:"native_work,omitempty"`
	NativeConnectivity  *rules.NativeConnectivityImprovement `json:"native_connectivity,omitempty"`
	ID                  string                               `json:"id"`
	TileID              string                               `json:"tile_id"`
	Kind                string                               `json:"kind"`
	OwnerID             string                               `json:"owner_id,omitempty"`
	Remaining           int                                  `json:"remaining,omitempty"`
	TargetTerrain       string                               `json:"target_terrain,omitempty"`
	ImprovementID       string                               `json:"improvement_id,omitempty"`
	MovementCostDelta   int                                  `json:"movement_cost_delta,omitempty"`
	YieldFood           int                                  `json:"yield_food,omitempty"`
	YieldProduction     int                                  `json:"yield_production,omitempty"`
	YieldGold           int                                  `json:"yield_gold,omitempty"`
	PollutionDelta      int                                  `json:"pollution_delta,omitempty"`
	DefenseBonusPercent int                                  `json:"defense_bonus_percent,omitempty"`
	HealRatePercent     int                                  `json:"heal_rate_percent,omitempty"`
	VisionRange         int                                  `json:"vision_range,omitempty"`
	RadarRange          int                                  `json:"radar_range,omitempty"`
	Airport             bool                                 `json:"airport,omitempty"`
	Radar               bool                                 `json:"radar,omitempty"`
	ListeningPost       bool                                 `json:"listening_post,omitempty"`
	CanUpgrade          bool                                 `json:"can_upgrade,omitempty"`
	Endgame             bool                                 `json:"endgame,omitempty"`
	CanSee              []string                             `json:"can_see,omitempty"`
	Freight             int                                  `json:"freight,omitempty"`
	IntBorderRadius     int                                  `json:"int_border_radius,omitempty"`
	SquaredBorderRadius int                                  `json:"squared_border_radius,omitempty"`
}

// Tile is canonical server terrain/access input for unit transitions. Coordinates
// are used only to validate submitted adjacent path steps.
type Tile struct {
	NativeCellObjects *NativeCellObjects     `json:"native_cell_objects,omitempty"`
	NativeEnvironment *NativeCellEnvironment `json:"native_environment,omitempty"`
	InfluenceCityID   string                 `json:"influence_city_id,omitempty"`
	ID                string                 `json:"id"`
	X                 int                    `json:"x"`
	Y                 int                    `json:"y"`
	Terrain           string                 `json:"terrain"`
	River             bool                   `json:"river,omitempty"`
	GoodID            string                 `json:"good_id,omitempty"`
	OwnerID           string                 `json:"owner_id,omitempty"`
	Open              bool                   `json:"open"`
	Pollution         int                    `json:"pollution,omitempty"`
	Ruin              *Ruin                  `json:"ruin,omitempty"`
}

type Unit struct {
	NativeTraderPosition   *NativeTraderPosition  `json:"native_trader_position,omitempty"`
	NativeMovement         *NativeUnitMovement    `json:"native_movement,omitempty"`
	NativeHealth           *NativeUnitHealth      `json:"native_health,omitempty"`
	NativeVision           *NativeUnitVision      `json:"native_vision,omitempty"`
	ExactHealth            *LegacyExactUnitHealth `json:"exact_health,omitempty"`
	NativeTransit          *NativeUnitTransit     `json:"native_transit,omitempty"`
	ActionState            *UnitActionState       `json:"action_state,omitempty"`
	ID                     string                 `json:"id"`
	TypeID                 string                 `json:"type_id,omitempty"`
	OwnerID                string                 `json:"owner_id"`
	TileID                 string                 `json:"tile_id"`
	ArmyID                 string                 `json:"army_id,omitempty"`
	TransportID            string                 `json:"transport_id,omitempty"`
	Domain                 string                 `json:"domain,omitempty"`
	Movement               int                    `json:"movement,omitempty"`
	MaxMovement            int                    `json:"max_movement,omitempty"`
	FirstMove              *bool                  `json:"first_move,omitempty"`
	Fuel                   int                    `json:"fuel,omitempty"`
	MaxFuel                int                    `json:"max_fuel,omitempty"`
	CargoCapacity          int                    `json:"cargo_capacity,omitempty"`
	CargoDomains           []string               `json:"cargo_domains,omitempty"`
	CargoClasses           []string               `json:"cargo_classes,omitempty"`
	Size                   string                 `json:"size,omitempty"`
	Upkeep                 int                    `json:"upkeep,omitempty"`
	ShieldHunger           int                    `json:"shield_hunger,omitempty"`
	FoodHunger             int                    `json:"food_hunger,omitempty"`
	NeedsNoSupport         bool                   `json:"needs_no_support,omitempty"`
	IsProfessional         bool                   `json:"is_professional,omitempty"`
	IsSpecialForces        bool                   `json:"is_special_forces,omitempty"`
	ZOC                    bool                   `json:"zoc,omitempty"`
	Fortified              bool                   `json:"fortified,omitempty"`
	Asleep                 bool                   `json:"asleep,omitempty"`
	Veteran                bool                   `json:"veteran,omitempty"`
	Effects                []Effect               `json:"effects,omitempty"`
	Attack                 int                    `json:"attack,omitempty"`
	Defense                int                    `json:"defense,omitempty"`
	Ranged                 int                    `json:"ranged,omitempty"`
	BombardRange           int                    `json:"bombard_range,omitempty"`
	BombRounds             int                    `json:"bomb_rounds,omitempty"`
	ActiveDefenseRange     int                    `json:"active_defense_range,omitempty"`
	UsedActiveDefense      bool                   `json:"used_active_defense,omitempty"`
	Strength               int                    `json:"strength,omitempty"`
	Armor                  int                    `json:"armor,omitempty"`
	Firepower              int                    `json:"firepower,omitempty"`
	Health                 int                    `json:"health,omitempty"`
	MaxHealth              int                    `json:"max_health,omitempty"`
	VisibilityRange        int                    `json:"visibility_range,omitempty"`
	CircumnavigatedColumns []int                  `json:"circumnavigated_columns,omitempty"`
	InSpace                bool                   `json:"in_space,omitempty"`
	ReentryTileID          string                 `json:"reentry_tile_id,omitempty"`
	ReentryTurns           int                    `json:"reentry_turns,omitempty"`
	SettleCityTypeID       string                 `json:"settle_city_type_id,omitempty"`
}

type City struct {
	PaidRush            *PaidRushPurchase       `json:"paid_rush,omitempty"`
	ProductionBaseline  *ProductionTurnBaseline `json:"production_baseline,omitempty"`
	NativeEconomy       *NativeCityEconomyState `json:"native_economy,omitempty"`
	ID                  string                  `json:"id"`
	TypeID              string                  `json:"type_id,omitempty"`
	Name                string                  `json:"name,omitempty"`
	OwnerID             string                  `json:"owner_id"`
	FounderID           string                  `json:"founder_id,omitempty"`
	TileID              string                  `json:"tile_id"`
	Population          int                     `json:"population,omitempty"`
	Happiness           int                     `json:"happiness,omitempty"`
	CrimePercent        int                     `json:"crime_percent,omitempty"`
	OvercrowdingLevel   int                     `json:"overcrowding_level,omitempty"`
	ConquestDistress    int                     `json:"conquest_distress,omitempty"`
	ConvertedToPlayerID string                  `json:"converted_to_player_id,omitempty"`
	ConvertedBy         string                  `json:"converted_by,omitempty"`
	Rioting             bool                    `json:"rioting,omitempty"`
	Specialists         map[string]int          `json:"specialists,omitempty"`
	WorkedTileIDs       []string                `json:"worked_tile_ids,omitempty"`
	Goods               []string                `json:"goods,omitempty"`
	StoredFood          int                     `json:"stored_food,omitempty"`
	StarvationTurns     int                     `json:"starvation_turns,omitempty"`
	StoredProduction    int                     `json:"stored_production,omitempty"`
	Queue               []ProductionItem        `json:"queue,omitempty"`
	QueueSequence       uint64                  `json:"queue_sequence,omitempty"`
	Governor            *GovernorState          `json:"governor,omitempty"`
	Buildings           []Building              `json:"buildings,omitempty"`
	Obsolete            []string                `json:"obsolete,omitempty"`
	Yields              Yield                   `json:"yields,omitempty"`
	Effects             []Effect                `json:"effects,omitempty"`
}

type Army struct {
	NativeOrders       *NativeArmyOrders            `json:"native_orders,omitempty"`
	NativeBegin        *NativeArmyBeginFlags        `json:"native_begin,omitempty"`
	MemberOrderVersion rules.ArmyMemberOrderProfile `json:"member_order_version,omitempty"`
	ID                 string                       `json:"id"`
	OwnerID            string                       `json:"owner_id"`
	UnitIDs            []string                     `json:"unit_ids"`
}

type PeaceMovementState struct {
	RawOverseasDefeat int `json:"raw_overseas_defeat,omitempty"`
	RawHomeDefeat     int `json:"raw_home_defeat,omitempty"`
	UnitsLostOverseas int `json:"units_lost_overseas,omitempty"`
	UnitsLostHome     int `json:"units_lost_home,omitempty"`
}

type Nation struct {
	NativeScoreHistory   *NativeScoreHistory       `json:"native_score_history,omitempty"`
	NativeParticipant    *NativeParticipantCursor  `json:"native_participant,omitempty"`
	NativeIdentity       *NativePlayerIdentity     `json:"native_identity,omitempty"`
	NativeEconomy        *NativeNationEconomyState `json:"native_economy,omitempty"`
	ResearchOffers       *NativeResearchOfferCache `json:"research_offers,omitempty"`
	DifficultyStrengths  *DifficultyStrengths      `json:"difficulty_strengths,omitempty"`
	GoldIncomeStrength   *int                      `json:"gold_income_strength,omitempty"`
	LeaderName           string                    `json:"leader_name,omitempty"`
	CivilizationID       string                    `json:"civilization_id,omitempty"`
	ID                   string                    `json:"id"`
	Effects              []Effect                  `json:"effects,omitempty"`
	Advances             []string                  `json:"advances,omitempty"`
	Embassies            []string                  `json:"embassies,omitempty"`
	CityReports          []CityReport              `json:"city_reports,omitempty"`
	Statistics           []StatisticsSample        `json:"statistics,omitempty"`
	PublicWorks          int                       `json:"public_works,omitempty"`
	Gold                 int                       `json:"gold,omitempty"`
	FranchiseProduction  int                       `json:"franchise_production,omitempty"`
	TradeTransportPoints int                       `json:"trade_transport_points,omitempty"`
	SciencePercent       *int                      `json:"science_percent,omitempty"`
	PublicWorksPercent   *int                      `json:"public_works_percent,omitempty"`
	Workday              *int                      `json:"workday,omitempty"`
	Wages                *int                      `json:"wages,omitempty"`
	Rations              *int                      `json:"rations,omitempty"`
	Readiness            string                    `json:"readiness,omitempty"`
	GovernmentID         string                    `json:"government_id,omitempty"`
	ResearchTargetID     string                    `json:"research_target_id,omitempty"`
	ResearchGoalID       string                    `json:"research_goal_id,omitempty"`
	ResearchProgress     int                       `json:"research_progress,omitempty"`
	CurrentAgeID         string                    `json:"current_age_id,omitempty"`
	GaiaCompletionTurn   int                       `json:"gaia_completion_turn,omitempty"`
	MaxCityCount         int                       `json:"max_city_count,omitempty"`
	LastPartyTurn        int                       `json:"last_party_turn,omitempty"`
	PeaceMovement        *PeaceMovementState       `json:"peace_movement,omitempty"`
}

type CityReport struct {
	CityID     string   `json:"city_id"`
	OwnerID    string   `json:"owner_id"`
	TileID     string   `json:"tile_id"`
	Turn       int      `json:"turn"`
	Population int      `json:"population,omitempty"`
	Buildings  []string `json:"buildings,omitempty"`
	Effects    []Effect `json:"effects,omitempty"`
}

type Effect struct {
	NativeTimer *NativeHappinessTimer `json:"native_timer,omitempty"`
	ID          string                `json:"id"`
	Kind        string                `json:"kind"`
	Value       int                   `json:"value,omitempty"`
	Turns       int                   `json:"turns,omitempty"`
}

type DiplomaticRelation struct {
	ResearchStops   []ResearchStopAgreement `json:"research_stops,omitempty"`
	WarHistory      *DiplomaticWarHistory   `json:"war_history,omitempty"`
	ID              string                  `json:"id"`
	PlayerAID       string                  `json:"player_a_id"`
	PlayerBID       string                  `json:"player_b_id"`
	Contact         bool                    `json:"contact"`
	Treaty          string                  `json:"treaty,omitempty"`
	Trade           bool                    `json:"trade,omitempty"`
	EstablishedAt   int                     `json:"established_at,omitempty"`
	RegardBonusAToB int                     `json:"regard_bonus_a_to_b,omitempty"`
	RegardTurnsAToB int                     `json:"regard_turns_a_to_b,omitempty"`
	RegardBonusBToA int                     `json:"regard_bonus_b_to_a,omitempty"`
	RegardTurnsBToA int                     `json:"regard_turns_b_to_a,omitempty"`
}

type DiplomaticProposal struct {
	InitialSecond      *DiplomaticTerm         `json:"initial_second,omitempty"`
	Argument           *DiplomaticTermArgument `json:"argument,omitempty"`
	Threat             *DiplomaticThreatDetail `json:"threat,omitempty"`
	ProtocolGeneration uint64                  `json:"protocol_generation,omitempty"`
	Counter            *DiplomaticCounter      `json:"counter,omitempty"`
	AdvanceID          string                  `json:"advance_id,omitempty"`
	ID                 string                  `json:"id"`
	FromPlayerID       string                  `json:"from_player_id"`
	ToPlayerID         string                  `json:"to_player_id"`
	Kind               string                  `json:"kind"`
	CreatedTurn        int                     `json:"created_turn"`
}

type TradeRoute struct {
	Native            *NativeResourceRoute `json:"native,omitempty"`
	ID                string               `json:"id"`
	SourceCityID      string               `json:"source_city_id"`
	DestinationCityID string               `json:"destination_city_id"`
	GoodID            string               `json:"good_id,omitempty"`
	Gold              int                  `json:"gold,omitempty"`
	CrossesWater      bool                 `json:"crosses_water,omitempty"`
	PiratingArmyID    string               `json:"pirating_army_id,omitempty"`
	TransportCost     int                  `json:"transport_cost,omitempty"`
}

type Player struct {
	NativeIndex     *int   `json:"native_index,omitempty"`
	ColorIndex      *int   `json:"color_index,omitempty"`
	ID              string `json:"id"`
	NationID        string `json:"nation_id"`
	Lifecycle       string `json:"lifecycle"`
	Controller      string `json:"controller"`
	TakeoverPending bool   `json:"takeover_pending,omitempty"`
}

type PhaseState struct {
	Mode              string   `json:"mode"`
	ModeVersion       string   `json:"mode_version"`
	Turn              int      `json:"turn"`
	ActivePlayerIndex int      `json:"active_player_index"`
	ActivePlayerOrder []string `json:"active_player_order"`
	BaseRevision      int64    `json:"base_revision"`
	DeadlineID        string   `json:"deadline_id,omitempty"`
	ResolutionLocked  bool     `json:"resolution_locked"`
}

type TurnPolicyCommand struct {
	NativePhysicalBinding *NativeQueuedPhysicalBinding `json:"native_physical_binding,omitempty"`
	Kind                  string                       `json:"kind"`
	ActorID               string                       `json:"actor_id"`
	ActionClass           string                       `json:"action_class,omitempty"`
	UnitOrArmyID          string                       `json:"unit_or_army_id,omitempty"`
	ReceiptSequence       int64                        `json:"receipt_sequence,omitempty"`
	Hostile               bool                         `json:"hostile,omitempty"`
	TargetPlayerID        string                       `json:"target_player_id,omitempty"`
	CommandID             string                       `json:"command_id,omitempty"`
	IdempotencyKey        string                       `json:"idempotency_key,omitempty"`
	Payload               json.RawMessage              `json:"payload,omitempty"`
}

type TurnPolicyWar struct {
	A string `json:"a"`
	B string `json:"b"`
}

type TurnPolicyDeadline struct {
	PlanningTurn int    `json:"planning_turn,omitempty"`
	PlayerID     string `json:"player_id"`
	AtUnix       int64  `json:"at_unix"`
}

type TurnPolicyState struct {
	Stage          string              `json:"stage,omitempty"`
	Queue          []TurnPolicyCommand `json:"queue,omitempty"`
	EarlyEnds      []string            `json:"early_ends,omitempty"`
	Deadline       *TurnPolicyDeadline `json:"deadline,omitempty"`
	Components     [][]string          `json:"components,omitempty"`
	Wars           []TurnPolicyWar     `json:"wars,omitempty"`
	ComponentIndex int                 `json:"component_index,omitempty"`
	Recalculations int                 `json:"recalculations,omitempty"`
}

// FogObservation contains only facts observed by this player. Nil metadata means
// unknown (including legacy saves), never a request to backfill hidden authority.
type FogObservation struct {
	MapOverlays     *NativeMapOverlaySnapshot `json:"map_overlays,omitempty"`
	InfluenceCityID *string                   `json:"influence_city_id,omitempty"`
	PlayerID        string                    `json:"player_id"`
	TileID          string                    `json:"tile_id"`
	Turn            int                       `json:"turn"`
	Terrain         string                    `json:"terrain"`
	River           *bool                     `json:"river,omitempty"`
	GoodID          *string                   `json:"good_id,omitempty"`
	Ruin            *bool                     `json:"ruin,omitempty"`
	OwnerID         *string                   `json:"owner_id,omitempty"`
	Inspection      *TileInspection           `json:"inspection,omitempty"`
	CityID          string                    `json:"city_id,omitempty"`
	CityOwnerID     string                    `json:"city_owner_id,omitempty"`
	CityName        string                    `json:"city_name,omitempty"`
	CityTypeID      string                    `json:"city_type_id,omitempty"`
	CityPopulation  *int                      `json:"city_population,omitempty"`
	CityArt         *CityArt                  `json:"city_art,omitempty"`
	CityEffects     []Effect                  `json:"city_effects,omitempty"`
}

type RNGDomainState struct {
	Domain string `json:"domain"`
	State  uint64 `json:"state"`
}

type Deadline struct {
	ID       string `json:"id"`
	Phase    string `json:"phase"`
	PlayerID string `json:"player_id,omitempty"`
	AtUnix   int64  `json:"at_unix"`
}

type PollutionState struct {
	Native             *NativeWorldEcologyCache `json:"native,omitempty"`
	Phase              int                      `json:"phase,omitempty"`
	GWPhase            int                      `json:"gw_phase,omitempty"`
	History            []int64                  `json:"history,omitempty"`
	Trend              string                   `json:"trend,omitempty"`
	LastDisaster       string                   `json:"last_disaster,omitempty"`
	LastTriggerLevel   int64                    `json:"last_trigger_level,omitempty"`
	LastPollutionLevel int64                    `json:"last_pollution_level,omitempty"`
}

type VictoryState struct {
	WinnerNationID string `json:"winner_nation_id,omitempty"`
	Reason         string `json:"reason,omitempty"`
}

type TerminalState struct {
	Ended           bool   `json:"ended"`
	Reason          string `json:"reason,omitempty"`
	WinningPlayerID string `json:"winning_player_id,omitempty"`
}

type Audit struct {
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

// State is the complete versioned dynamic authority. Storage bytes retain audit timestamps; gameplay hashes exclude them.
type State struct {
	NativeDiplomacy       *NativeDiplomacyState       `json:"native_diplomacy,omitempty"`
	NativeGoodValues      *NativeWorldGoodValues      `json:"native_good_values,omitempty"`
	NativeMapIntelligence *NativeMapIntelligenceState `json:"native_map_intelligence,omitempty"`
	// Execution-only DENY guard: isolated mechanical probes are not source events.
	NativeSourcePreflight    bool                          `json:"-"`
	NativeTradeRoutes        *NativeTradeRouteState        `json:"native_trade_routes,omitempty"`
	NativeSourceTurn         *NativeSourceTurnState        `json:"native_source_turn,omitempty"`
	NativeArmyRoster         *NativeArmyRosterState        `json:"native_army_roster,omitempty"`
	NativeLifecycleJournal   *NativeLifecycleJournalState  `json:"native_lifecycle_journal,omitempty"`
	NativeObserverLifecycle  *NativeObserverLifecycleState `json:"native_observer_lifecycle,omitempty"`
	NativePhysicalOrder      *NativePhysicalOrderState     `json:"native_physical_order,omitempty"`
	NativePhysicalOrderError error                         `json:"-"`
	NativeDiplomaticGenesis  *NativeDiplomaticGenesisState `json:"native_diplomatic_genesis,omitempty"`
	ResearchStopsVersion     string                        `json:"research_stops_version,omitempty"`
	DiplomaticProtocol       *DiplomaticProtocolState      `json:"diplomatic_protocol,omitempty"`
	// Execution-only private observation trace; never canonical/client state.
	AIObservationTrace *aiObservationTrace `json:"-"`
	AIControl          *AIControlState     `json:"ai_control,omitempty"`
	RetailRNG          *ctp2rng.State      `json:"retail_rng,omitempty"`
	Barbarians         *BarbarianState     `json:"barbarians,omitempty"`
	// Nil topology preserves bounded legacy saves. New games pin explicit geometry.
	Topology                    *topology.Grid       `json:"topology,omitempty"`
	SchemaVersion               int                  `json:"schema_version"`
	Rules                       RulesPin             `json:"rules"`
	Generation                  *GenerationMetadata  `json:"generation,omitempty"`
	StartingAdvancesInitialized bool                 `json:"starting_advances_initialized,omitempty"`
	Revision                    int64                `json:"revision"`
	EventSequence               int64                `json:"event_sequence"`
	RecalculatedTurn            int                  `json:"recalculated_turn,omitempty"`
	Overlays                    []TileOverlay        `json:"overlays"`
	Tiles                       []Tile               `json:"tiles"`
	Units                       []Unit               `json:"units"`
	Cities                      []City               `json:"cities"`
	Armies                      []Army               `json:"armies"`
	MovementOrders              []MovementOrder      `json:"movement_orders,omitempty"`
	Nations                     []Nation             `json:"nations"`
	AchievedFeatIDs             []string             `json:"achieved_feat_ids,omitempty"`
	Wonders                     []Wonder             `json:"wonders,omitempty"`
	Pollution                   *PollutionState      `json:"pollution,omitempty"`
	Diplomacy                   []DiplomaticRelation `json:"diplomacy,omitempty"`
	TradeRoutes                 []TradeRoute         `json:"trade_routes,omitempty"`
	Proposals                   []DiplomaticProposal `json:"diplomatic_proposals,omitempty"`
	Players                     []Player             `json:"players"`
	Phase                       PhaseState           `json:"phase"`
	Policy                      TurnPolicyState      `json:"policy"`
	Fog                         []FogObservation     `json:"fog"`
	Notifications               []Notification       `json:"notifications,omitempty"`
	RNG                         []RNGDomainState     `json:"rng"`
	Deadlines                   []Deadline           `json:"deadlines"`
	Victory                     VictoryState         `json:"victory"`
	Terminal                    TerminalState        `json:"terminal"`
	Audit                       Audit                `json:"audit,omitempty"`
}

type Command struct {
	NativeDiplomaticIntent *NativeDiplomaticNuclearQueueReference `json:"native_diplomatic_intent,omitempty"`
	AI                     *AIWorkTransition                      `json:"ai,omitempty"`
	SchemaVersion          int                                    `json:"schema_version"`
	ID                     string                                 `json:"id"`
	ActorPlayerID          string                                 `json:"actor_player_id"`
	IdempotencyKey         string                                 `json:"idempotency_key,omitempty"`
	Type                   string                                 `json:"type"`
	Payload                json.RawMessage                        `json:"payload,omitempty"`
}

type Event struct {
	// Successfully replayed queued battles, in actual resolver order. They are
	// separate from the closeout command's unchanged ordinary payload.
	BattlePresentations []*BattlePresentation `json:"battle_presentations,omitempty"`
	AIObservations      *AIObservationBatch   `json:"ai_observations,omitempty"`
	SchemaVersion       int                   `json:"schema_version"`
	ID                  string                `json:"id"`
	Sequence            int64                 `json:"sequence"`
	Ordinal             int                   `json:"ordinal"`
	Type                string                `json:"type"`
	ActorPlayerID       string                `json:"actor_player_id"`
	CommandID           string                `json:"command_id"`
	Payload             json.RawMessage       `json:"payload,omitempty"`
	AuditAt             time.Time             `json:"audit_at,omitempty"`
}

type Result struct {
	Revision      int64         `json:"revision"`
	EventSequence int64         `json:"event_sequence"`
	CommandID     string        `json:"command_id"`
	Combat        *CombatResult `json:"combat,omitempty"`
}

func (s State) RNGState(domain string) (RNGDomainState, bool) {
	for _, entry := range s.RNG {
		if entry.Domain == domain {
			return entry, true
		}
	}
	return RNGDomainState{}, false
}

// Apply has no ambient authority. Strict AI work authenticates history through
// its explicit read-only verifier before any mechanics/ID/RNG source use.
func Apply(state State, command Command, pin RulesPin, sources Sources) (State, []Event, Result, error) {
	return ApplyContext(context.Background(), state, command, pin, sources)
}

func ApplyContext(ctx context.Context, state State, command Command, pin RulesPin, sources Sources) (State, []Event, Result, error) {
	return applyContextWithPrefix(ctx, state, command, pin, sources, nil, borrowedCommandRoot, nil)
}

// ProjectedNativePolicy is the gateway's modeled-value chooser. It may read
// gameplay fields but must not inspect backing storage (capacity, addresses,
// aliases or elements outside slice length). Ordinary Sources factories have
// no such restriction and always start at the original dispatcher entry.
// The chooser still runs on the actual execution request after work CAS.
type ProjectedNativePolicy func(State, NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error)

// ApplyProjectedNativeCommand installs the specific value-only chooser, never
// inferring this contract from the identity of a function in Sources. A nil
// chooser preserves the unrestricted callbacks and declines prefix reuse.
func ApplyProjectedNativeCommand(ctx context.Context, state State, command Command, pin RulesPin, sources Sources, prefix *NativeCommandPrefix, chooser ProjectedNativePolicy) (State, []Event, Result, error) {
	if chooser == nil {
		return ApplyContext(ctx, state, command, pin, sources)
	}
	return applyContextWithPrefix(ctx, state, command, pin, chooser.Sources(sources), prefix, borrowedCommandRoot, nil)
}

// Sources installs the same chooser for both policy factory protocols. The
// returned Sources alone does not permit a dispatcher shortcut.
func (chooser ProjectedNativePolicy) Sources(sources Sources) Sources {
	sources.PrepareNativePolicyResult = chooser
	sources.PrepareNativeParticipantProgress = func(s State, req NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
		result, err := chooser(s, req)
		if err != nil {
			return nil, err
		}
		return result.Admission()
	}
	return sources
}

func applyContextWithPrefix(ctx context.Context, state State, command Command, pin RulesPin, sources Sources, prefix *NativeCommandPrefix, root commandRootAdmission, observation *finalizedCommandObservation) (State, []Event, Result, error) {
	var before ctp2rng.State
	hasRetailStream := state.RetailRNG != nil
	if hasRetailStream {
		before = *state.RetailRNG
	}
	next, events, result, err := applyCommandContext(ctx, &state, command, pin, sources, prefix, root, observation)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	// All command exits, including a policy replay, a locked AI callback, or
	// terminal settlement, publish only descendants of the same source RNG.
	// A legacy command cannot introduce a retail stream; startup owns creation.
	if hasRetailStream != (next.RetailRNG != nil) {
		return State{}, nil, Result{}, errors.New("command changed original CTP2 RNG availability")
	}
	if hasRetailStream {
		if !sameLegacyRandomDomains(state.RNG, next.RNG) {
			return State{}, nil, Result{}, errors.New("retail command changed a legacy RNG domain")
		}
		if err := ctp2rng.VerifyContinuation(ctx, before, *next.RetailRNG); err != nil {
			return State{}, nil, Result{}, fmt.Errorf("publishing gameplay RNG: %w", err)
		}
	}
	return next, events, result, nil
}

func applyCommandContext(ctx context.Context, original *State, command Command, pin RulesPin, sources Sources, prefix *NativeCommandPrefix, root commandRootAdmission, observation *finalizedCommandObservation) (State, []Event, Result, error) {
	state := *original
	if ctx == nil {
		return State{}, nil, Result{}, errors.New("engine apply requires context")
	}
	if err := ctx.Err(); err != nil {
		return State{}, nil, Result{}, err
	}
	if command.NativeDiplomaticIntent != nil {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	if state.NativeSourcePreflight {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	sources.context = ctx
	sources.nativePreflight = false
	sources.nativeSourceSession = nil
	runtime, err := root.prepareApply(state, command, pin, sources)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if command.Type == CommandResolveWorldUnion && command.AI == nil {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	sources.retainActorEvents = runtime != nil && runtime.NativeActorEventsVersion == rules.NativeActorEventsVersion
	if sources.retainActorEvents {
		if err := validateNativeActorEventProducers(state); err != nil {
			return State{}, nil, Result{}, err
		}
	}
	if nativeSourceTurnSelected(runtime) && state.NativeSourceTurn == nil {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return State{}, nil, Result{}, err
	}
	var next State
	entry := prefix.directExecution(ctx, root, command, runtime)
	if prefix != nil && prefix.gatewayFallback != nil {
		base := prefix.gatewayFallback
		prefix.gatewayFallback = nil
		if entry == nil {
			// The compiled command did not take the detached writer. Ordinary
			// execution (including legacy progress) requires two independent worlds.
			detached, e := base.ReadOwned()
			if e != nil {
				return State{}, nil, Result{}, e
			}
			detached.Fog = state.Fog
			state = detached
			*original = detached
		}
	}
	if entry != nil {
		next = *entry
	} else {
		next, err = root.executionClone(state)
		if err != nil {
			return State{}, nil, Result{}, err
		}
	}
	if AllowsNativeSourceProposalResponse(next, command.ActorPlayerID, command.Type, command.Payload) {
		return applyNativeSourceProposalResponse(ctx, next, command, runtime, sources)
	}
	mixedReplay := next.Policy.Stage == turns.StageSourceReplay
	deferSource := false
	if mixedReplay {
		if NativePlanningConflictActor(next, command.ActorPlayerID) && command.AI == nil {
			return applyNativePlanningConflictHuman(next, command, runtime, sources)
		}
		actor, _ := NativePlanningAIWorkerActor(next)
		if actor == "" || actor != command.ActorPlayerID || command.AI == nil || command.Type == CommandNoop || command.Type == CommandRoundComplete {
			return State{}, nil, Result{}, ErrNativeSourceTurnCallbacksUnavailable
		}
	} else if nativeSourceTurnSelected(runtime) && nativePlanningStage(next) && nativeMixedPlanning(next) {
		refreshNativePlanningDeadline(&next, sources.Clock.Now())
		deferSource, err = nativeMixedPlanningHumanInput(next, command, runtime)
		if err != nil {
			return State{}, nil, Result{}, err
		}
		if command.Type == CommandNoop {
			return finalizeApplyObserving(observation, next, command, "command.accepted", canonicalPayload(command.Payload), nil, sources)
		}
	}
	neutral := nativePlanningNeutralActiveActor(next)
	if neutral != "" && !nativePlanningNeutralCommandAllowed(next, neutral, command) {
		return State{}, nil, Result{}, ErrNativeSourceTurnCallbacksUnavailable
	}

	var admitted *NativeParticipantProgressAdmission
	if runtime != nil && runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && command.Type != CommandNoop {
		if !deferSource && !nativeUnselectedEarlyEnd(next, command) {
			sources.nativeSourceSession = &nativeSourceResolutionSession{ctx: ctx, state: &next, runtime: runtime, sources: sources, purpose: nativeParticipantExecute, actor: command.ActorPlayerID, command: &command}
			admitted, err = runNativeParticipantSourceAt(ctx, &next, command.ActorPlayerID, &command, runtime, sources, nativeParticipantExecute, prefix, entry != nil)
		}
	} else {
		admitted, err = prepareNativeParticipantProgress(state, command, runtime, sources)
	}
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if next.Terminal.Ended && next.Terminal.Reason == nativeWorldUnionVictory {
		// The dispatcher resolved BeginTurn before the submitted body. Its
		// original actor/key/CAS owns the sole receipt; do not apply another action.
		return finalizeApplyObserving(observation, next, command, EventTerminal, terminalPayload(&next), nil, sources)
	}
	if command.Type == CommandResolveWorldUnion {
		return State{}, nil, Result{}, ErrNativeSourceFrameUnavailable
	}
	sources.nativeParticipantProgress = admitted
	if err := applyNativeParticipantPureProgress(&next, admitted); err != nil {
		return State{}, nil, Result{}, err
	}
	next, err = WithQueueIdentities(next)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if mixedReplay {
		return applyNativeMixedPlanningAI(next, command, runtime, sources)
	}
	if neutral != "" {
		return applyNativeSourcePlanningNeutral(next, command, runtime, sources)
	}
	if immediateManagement(runtime, command) {
		return applyManagementCommand(next, command, runtime, sources, observation)
	}
	if command.Type != CommandSetWar && command.Type != CommandTakeoverAI && (command.Type == CommandPass || next.Phase.Mode == turns.ModeLongTurn || next.Phase.Mode == turns.ModeSimultaneous || next.Phase.Mode == turns.ModeHybrid) {
		return applyPolicyCommand(next, command, runtime, sources)
	}
	eventType, eventPayload, combatResult, err := applyValidatedMutation(&next, command, runtime, sources)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if err := scheduleNativeDiplomaticNuclearIntents(&next, command.ActorPlayerID, runtime, sources); err != nil {
		return State{}, nil, Result{}, err
	}
	return finalizeApplyObserving(observation, next, command, eventType, eventPayload, combatResult, sources)
}

type preparedRuntime struct{ rules *rules.RuntimeRules }

// This read belongs only to the outer Apply call; never install it in Sources
// where a nested preflight or replay could inherit the original root's proof.
type commandRootAdmission uint8

const (
	borrowedCommandRoot commandRootAdmission = iota
	unchangedLockedRoot
	changedLockedRoot
)

func (root commandRootAdmission) executionClone(state State) (State, error) {
	if root == unchangedLockedRoot || root == changedLockedRoot {
		return copyAndNormalizeState(state)
	}
	return canonicalClone(state)
}

// prepareApply centralizes the shared validation phase for normal commands and
// persisted policy replays. It never mutates the caller's state.
func prepareApply(state State, command Command, pin RulesPin, sources Sources) (*rules.RuntimeRules, error) {
	return borrowedCommandRoot.prepareApply(state, command, pin, sources)
}
func (root commandRootAdmission) prepareApply(state State, command Command, pin RulesPin, sources Sources) (*rules.RuntimeRules, error) {
	if root != unchangedLockedRoot {
		if err := ValidateState(state); err != nil {
			return nil, err
		}
	}
	if err := validateCommandRulesPin(state.Rules, pin); err != nil {
		return nil, err
	}
	if err := validateCommand(command); err != nil {
		return nil, err
	}
	if err := validateAIWorkTransition(state, command); err != nil {
		return nil, err
	}
	if err := verifyAIEvidence(state, command, sources); err != nil {
		return nil, err
	}
	if err := validateSources(sources); err != nil {
		return nil, err
	}
	if state.Terminal.Ended {
		return nil, errors.New("game is already terminal")
	}
	if hasRuntimeDefinitions(pin.Definitions) {
		compiled, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
		if err != nil {
			return nil, err
		}
		if ownerProductionCadence(&compiled) && state.Phase.ModeVersion != turns.ContractVersion {
			return nil, errors.New("owner production cadence requires the versioned turn clock")
		}
		if nativeDiplomaticParticipantSelected(&compiled) && state.NativeDiplomacy == nil {
			return nil, ErrNativeDiplomaticParticipantUnavailable
		}
		if compiled.NativeArmyRosterVersion != "" && state.NativeArmyRoster == nil {
			return nil, ErrNativeArmyRosterUnknown
		}
		if compiled.NativePhysicalOrderVersion != "" && state.NativePhysicalOrder == nil {
			return nil, ErrNativePhysicalOrderUnknown
		}
		return &compiled, nil
	}
	return nil, nil
}

// applyValidatedMutation is the sole mechanics dispatch phase. Callers must use
// prepareApply first; policy replay uses this phase rather than mutating state directly.
func applyValidatedMutation(state *State, command Command, runtime *rules.RuntimeRules, sources Sources) (string, json.RawMessage, *CombatResult, error) {
	influenceWork, _ := CommandCityInfluenceWork(command.Type)
	// Legacy pins only perform a cheap dangling-claim sweep. Keep that path
	// rather than allocating full map dependency snapshots without a flood-fill.
	if runtime == nil || runtime.CityTerritory == nil {
		influenceWork = CityInfluenceConservativeWorld
	}
	var influenceBefore cityInfluenceDependencies
	if influenceWork == CityInfluenceDependencyChecked && command.Type != CommandNoop {
		influenceBefore = captureCityInfluenceDependencies(*state, runtime)
	}
	// Every entry reinstalls denial AFTER a trial clone may have omitted the
	// transient field, before any source frame/history/outcome callback runs.
	state.NativeSourcePreflight = state.NativeSourcePreflight || nativeSourceTurnSelected(runtime) && sources.nativePreflight
	if sources.nativeSourceSession != nil && !sources.nativePreflight && !state.NativeSourcePreflight {
		bound := *sources.nativeSourceSession
		bound.state = state
		sources.nativeSourceSession = &bound
		if err := bound.check(); err != nil {
			return "", nil, nil, err
		}
	}
	if isBarbarianPlayer(*state, command.ActorPlayerID) && !BarbarianCommandAllowed(command.Type) && !nativeBarbarianCountryBodyAllowed(*state, command, sources) {
		return "", nil, nil, errors.New("command is unavailable to neutral barbarians")
	}
	if sources.context != nil {
		if err := sources.context.Err(); err != nil {
			return "", nil, nil, err
		}
	}
	if nativeSourceTurnSelected(runtime) && command.Type != CommandNoop && !sources.nativePreflight && !(sources.nativeParticipantProgress != nil && sources.nativeParticipantProgress.callbackBody) {
		stage := NativeSourceStagePhysicalResolution
		if sources.nativeParticipantProgress != nil {
			stage = NativeSourceStagePlayerBegin
		}
		ctx := sources.context
		if ctx == nil {
			ctx = context.Background()
		}
		if err := enterNativeSourceFrameContext(ctx, state, stage, command.ActorPlayerID, runtime); err != nil {
			return "", nil, nil, err
		}
	}
	if isStrategicOpportunitySubmission(&command) || sources.nativeParticipantProgress != nil && sources.nativeParticipantProgress.matchedSupport {
		if err := validateStrategicOpportunity(*state, command, runtime, sources); err != nil {
			return "", nil, nil, err
		}
	}
	if err := beginNativeArmyBody(state, command, runtime, sources); err != nil {
		return "", nil, nil, err
	}
	if err := preflightNativeTransitBody(state, command, runtime); err != nil {
		return "", nil, nil, err
	}
	if a := sources.nativeParticipantProgress; a != nil && a.batchTask != nil {
		blocked, err := nativeSourceBatchStepBlocked(*state, command, a)
		if err != nil {
			return "", nil, nil, err
		}
		if blocked {
			return eventNativeBatchMoveFailed, canonicalPayload(command.Payload), nil, nil
		}
	}
	physicalRecorder := beginAIPhysicalBody(state, command, runtime)
	eventType := "command.accepted"
	eventPayload := canonicalPayload(command.Payload)
	var combatResult *CombatResult
	if command.Type == CommandNoop {
		return eventType, eventPayload, combatResult, nil
	}
	previousLocations := make(map[string]string)
	if command.Type == CommandCombat || command.Type == CommandDisembark {
		for _, unit := range state.Units {
			previousLocations[unit.ID] = unit.TileID
		}
	}
	cancelManualMovementOrders(state, command)
	var err error
	switch command.Type {
	case CommandMoveUnit:
		if sources.nativeParticipantProgress != nil && sources.nativeParticipantProgress.callbackBody {
			if sources.nativeParticipantProgress.batchTask != nil || sources.nativeParticipantProgress.strategicOpportunity != nil {
				eventType, err = applyUnitCommandContext(sources.context, state, command, runtime)
			} else if sources.nativeParticipantProgress.refuelOffer != nil {
				err = applyNativeSourceRefuelMove(state, command, runtime, sources)
			} else {
				err = applyNativeSourceMatchedMove(state, command, runtime, sources)
			}
			eventType = EventUnitMoved
		} else if sources.context != nil {
			eventType, err = applyUnitCommandContext(sources.context, state, command, runtime)
		} else {
			eventType, err = applyUnitCommand(state, command, runtime)
		}
	case CommandEmbark, CommandDisembark:
		if a := sources.nativeParticipantProgress; a != nil && a.strategicOpportunity != nil {
			eventType, err = applyStrategicCargoOpportunity(state, command, runtime, sources)
		} else if sources.context != nil {
			eventType, err = applyUnitCommandContext(sources.context, state, command, runtime)
		} else {
			eventType, err = applyUnitCommand(state, command, runtime)
		}
	case CommandSetMovementOrder, CommandCancelMovementOrder:
		eventType, err = applyMovementOrder(state, command, runtime)
	case CommandSetGovernor:
		eventType, err = setGovernor(state, command, runtime)
	case CommandDiplomaticFollowThrough:
		eventType, eventPayload, err = applyDiplomaticFollowThroughCommandContext(sources.context, state, command)
	case CommandNuclearAttack:
		if command.NativeDiplomaticIntent != nil {
			eventType, err = executeQueuedNativeDiplomaticNuclear(sources.context, state, command, sources)
		} else if runtime != nil && runtime.NativeNuclearAttack != nil {
			var request NativeNuclearAttackRequest
			if err = decodePayload(command.Payload, &request); err == nil {
				eventType, err = executeNativeNuclearAttackContext(sources.context, state, command.ActorPlayerID, request, runtime)
			}
		} else {
			eventType, err = applyUnitCommand(state, command, runtime)
		}
	case CommandSetWar, CommandEstablishContact, CommandProposeAgreement, CommandRespondAgreement, CommandCounterAgreement, CommandThreatenAgreement, CommandRespondThreat, CommandSetEmbargo, CommandCancelResearchStop:
		eventType, eventPayload, err = applyDiplomacyCommand(state, command)
	case CommandSetGovernment, CommandSetScienceRate, CommandSetPublicWorksRate, CommandSetSocialPolicy, CommandSetReadiness:
		eventType, eventPayload, err = applyGovernmentCommand(sources.context, state, command, runtime)
	case CommandSetResearch, CommandSetResearchGoal, CommandSetResearchObjectGoal, CommandRoundComplete, CommandEndGame, CommandLeaveGame, CommandTakeoverAI:
		eventType, eventPayload, err = applyLifecycleCommand(state, command, runtime)
	case CommandActivateGaia:
		eventType, eventPayload, err = applyNativeGaiaActivation(state, command, runtime)
	case CommandCombat:
		combatResult, eventPayload, err = applyCombat(state, command, sources, runtime)
		eventType = EventCombatResolved
	case CommandBombard:
		eventType, eventPayload, err = applyBombard(state, command, sources, runtime)
	case CommandFoundCity, CommandRenameCity, CommandDisbandCity, CommandQueueProduction, CommandCancelProduction, CommandEditProduction, CommandRushBuy, CommandSellBuilding, CommandSetSpecialists, CommandCreateTradeRoute:
		if sources.context != nil {
			eventType, err = applyCityCommandContext(sources.context, state, command, runtime, sources)
		} else {
			eventType, err = applyCityCommand(state, command, runtime)
		}
	default:
		if isSpecialCommand(command.Type) {
			eventType, eventPayload, err = applySpecialCommand(state, command, sources, runtime)
		} else {
			if sources.context != nil {
				eventType, err = applyUnitCommandContext(sources.context, state, command, runtime)
			} else {
				eventType, err = applyUnitCommand(state, command, runtime)
			}
		}
	}
	if err == nil {
		for _, id := range sortedKeys(previousLocations) {
			previous := previousLocations[id]
			if unit, ok := unitByID(*state, id); ok && unit.TileID != "" && unit.TileID != previous {
				if err := exploreRuin(state, unit.OwnerID, unit.TileID, runtime); err != nil {
					return "", nil, nil, err
				}
			}
		}
		if influenceWork == CityInfluenceConservativeWorld || !influenceBefore.unchanged(*state, runtime) {
			refreshCityInfluence(state, runtime)
		}
		pruneMovementOrders(state)
		recordAIOrdinaryBody(state, command, eventType, eventPayload)

	}
	if captureErr := finishAIPhysicalBody(state, physicalRecorder, eventType, err); captureErr != nil && err == nil {
		return "", nil, nil, captureErr
	}
	if err == nil && sources.context != nil {
		err = sources.context.Err()
	}
	return eventType, eventPayload, combatResult, err
}

func finalizeApply(next State, command Command, eventType string, eventPayload json.RawMessage, combatResult *CombatResult, sources Sources) (State, []Event, Result, error) {
	return finalizeApplyObserving(nil, next, command, eventType, eventPayload, combatResult, sources)
}

func finalizeApplyObserving(observation *finalizedCommandObservation, next State, command Command, eventType string, eventPayload json.RawMessage, combatResult *CombatResult, sources Sources) (State, []Event, Result, error) {
	if sources.context != nil {
		if err := sources.context.Err(); err != nil {
			return State{}, nil, Result{}, err
		}
	}
	if err := finishNativeParticipantBody(&next, sources.nativeParticipantProgress, eventType, sources); err != nil {
		return State{}, nil, Result{}, err
	}
	if err := finishNativeSourceFoundingContinuation(&next, command, sources); err != nil {
		return State{}, nil, Result{}, err
	}
	if err := finishNativeSourceCountryContinuation(&next, sources); err != nil {
		return State{}, nil, Result{}, err
	}
	if next.Terminal.Ended && next.Terminal.Reason == nativeWorldUnionVictory {
		eventType, eventPayload = EventTerminal, terminalPayload(&next)
	}
	if err := finishNativeSourceSlidersContinuation(&next, sources); err != nil {
		return State{}, nil, Result{}, err
	}

	var pairedFounding Command
	if eventType == EventUnitMoved {
		var err error
		pairedFounding, err = nativeSourcePairedFoundingOutcome(next, sources.nativeParticipantProgress)
		if err != nil {
			return State{}, nil, Result{}, err
		}
	}
	attachAIWork(&next, command)
	next.Revision++
	next.EventSequence++
	next.Audit.UpdatedAt = sources.Clock.Now().UTC()
	if sources.context != nil {
		if err := sources.context.Err(); err != nil {
			return State{}, nil, Result{}, err
		}
	}

	events := make([]Event, 0, 1)
	if pairedFounding.ID != "" {
		events = append(events, Event{SchemaVersion: EventSchemaV1, ID: sources.IDs.Next(), Sequence: next.EventSequence, Ordinal: 0, Type: "city.founded", ActorPlayerID: pairedFounding.ActorPlayerID, CommandID: pairedFounding.ID, Payload: pairedFounding.Payload, AuditAt: next.Audit.UpdatedAt})
		next.EventSequence++
	}
	batch := takeAIObservationBatch(&next)
	if sources.retainActorEvents {
		if err := publishNativeActorEvents(sources.context, &next, batch); err != nil {
			return State{}, nil, Result{}, err
		}
	}
	event := Event{AIObservations: batch, SchemaVersion: EventSchemaV1, ID: sources.IDs.Next(), Sequence: next.EventSequence, Ordinal: len(events), Type: eventType, ActorPlayerID: command.ActorPlayerID, CommandID: command.ID, Payload: eventPayload, AuditAt: next.Audit.UpdatedAt}
	if err := CheckInvariants(next); err != nil {
		return State{}, nil, Result{}, err
	}
	if combatResult != nil && combatResult.Presentation != nil {
		if err := admitBattlePresentationEvent(event); err != nil {
			return State{}, nil, Result{}, err
		}
	}
	if observation != nil {
		// Capture the graph being returned, not a command ID, generation or a
		// success flag that could be paired with a different command exit.
		accepted := next
		observation.world = &accepted
	}
	return next, append(events, event), Result{Revision: next.Revision, EventSequence: next.EventSequence, CommandID: command.ID, Combat: combatResult}, nil
}

func applyPolicyCommand(next State, command Command, runtime *rules.RuntimeRules, sources Sources) (State, []Event, Result, error) {
	policy, err := turns.New(next.Phase.Mode, time.Second)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	resolverState := nativePlanningPolicyState(next, runtime)
	// Policy may sort or clear its copy in place. Retain the accepted intents
	// from the owned old snapshot, not the resolver's working slice.
	retainedEarlyEnds := next.Policy.EarlyEnds
	now := sources.Clock.Now().UTC()
	if resolverState.Deadline == nil {
		resolverState, _, err = policy.Start(resolverState, now)
		if err != nil {
			return State{}, nil, Result{}, err
		}
	}
	resolverCommand, err := ordinaryPolicyEnvelope(next, command, runtime, sources)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if next.Phase.Mode == turns.ModeLongTurn && command.Type == CommandRoundComplete {
		resolverCommand.Kind = turns.CommandPass
	}
	resolvedPolicy, resolved, err := policy.Apply(resolverState, resolverCommand, now)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if (next.Phase.Mode == turns.ModeSimultaneous || next.Phase.Mode == turns.ModeHybrid) && resolverState.Stage == turns.StagePlanning && command.Type == CommandLeaveGame && !resolved.Immediate {
		resolvedPolicy, resolved, err = policy.Apply(resolvedPolicy, turns.Command{Kind: turns.CommandEarlyEnd, ActorID: command.ActorPlayerID}, now)
		if err != nil {
			return State{}, nil, Result{}, err
		}
	}
	if !resolved.Immediate && resolverCommand.Kind == turns.CommandAction {
		if err := preflightPlanningCommand(next, command, runtime, sources); err != nil {
			return State{}, nil, Result{}, err
		}
		binding, err := mintNativeQueuedPhysicalBinding(next, command, runtime)
		if err != nil {
			return State{}, nil, Result{}, err
		}
		if binding != nil {
			resolvedPolicy.Queue[len(resolvedPolicy.Queue)-1].NativePhysicalBinding = marshalNativePhysicalBinding(binding)
		}
	}
	if runtime != nil && runtime.NativeUnitHealthVersion == NativeUnitHealthVersion && !nativeSourceTurnSelected(runtime) && (resolved.Resolved || resolvedPolicy.ActiveIndex != resolverState.ActiveIndex) {
		return State{}, nil, Result{}, ErrNativeSourceTurnCallbacksUnavailable
	}
	if nativeSourceTurnSelected(runtime) {
		next, err = withNativeSourceResolvedPolicy(next, resolvedPolicy, resolved.Resolved, runtime)
		if err != nil {
			return State{}, nil, Result{}, err
		}
	} else {
		next = next.WithTurnPolicyState(resolvedPolicy)
	}
	if resolverState.SourceOrderedPlanning && nativePlanningStage(next) {
		refreshNativePlanningDeadline(&next, now)
	}
	if resolvedPolicy.Stage == turns.StageSourceReplay {
		if err := validateNativeMixedPlanningReplay(next, runtime); err != nil {
			return State{}, nil, Result{}, err
		}
		battles, err := advanceNativePlanningHumans(&next, runtime, sources)
		if err != nil {
			return State{}, nil, Result{}, err
		}
		return finalizeNativePlanningReplay(next, command, "turn.resolved", battles, sources)
	}
	if nativeSourceTurnSelected(runtime) {
		advancesActor := !resolved.Immediate && !resolved.Resolved && resolvedPolicy.ActiveIndex != resolverState.ActiveIndex
		wrapsActor := nativeSourceClosedActorWrap(resolverState, resolvedPolicy, command, resolved, runtime.PollutionDisabled || nativeWorldEcologyEnabled(runtime))
		if advancesActor || wrapsActor {
			if err := endNativeSourceActor(sources.context, &next, resolverState, resolvedPolicy, command, runtime, sources); err != nil {
				return State{}, nil, Result{}, err
			}
			return finalizeNativeSourceActorEnd(next, command, sources)
		}
	}
	if resolved.Resolved {
		next.Phase.ResolutionLocked = true
	}
	if resolved.Immediate {
		eventType, eventPayload, combatResult, err := applyValidatedMutation(&next, command, runtime, sources)
		if err != nil {
			return State{}, nil, Result{}, err
		}
		if err := scheduleNativeDiplomaticNuclearIntents(&next, command.ActorPlayerID, runtime, sources); err != nil {
			return State{}, nil, Result{}, err
		}
		return finalizeApply(next, command, eventType, eventPayload, combatResult, sources)
	}
	var replayBaseline State
	if resolved.Resolved {
		replayBaseline, err = planningResolutionBaseline(next, len(resolved.ResolvedCommands))
		if err != nil {
			return State{}, nil, Result{}, err
		}
	}
	if resolved.Resolved {
		if err := StartNativePhysicalQueueBatch(&next, resolved.ResolvedCommands); err != nil {
			return State{}, nil, Result{}, err
		}
	}
	var resolvedDisconnectPayload json.RawMessage
	var resolvedBattlePresentations []*BattlePresentation
	for _, queued := range resolved.ResolvedCommands {
		replayed, err := decodeQueuedCommand(queued)
		if err != nil {
			return State{}, nil, Result{}, err
		}
		invalidated, err := RetireNativePhysicalQueueEntry(&next, queued)
		if err != nil {
			return State{}, nil, Result{}, err
		}
		if invalidated {
			if err := recordRejectedOrderNotification(&next, replayed); err != nil {
				return State{}, nil, Result{}, err
			}
			continue
		}
		replaySources := sources
		if replayed.NativeDiplomaticIntent != nil {
			replaySources.nativeNuclearQueue = replayed.NativeDiplomaticIntent
		}
		trial, replayedEventType, replayedEventPayload, err := planningCommandTrial(next, replayed, runtime, replaySources)
		if err != nil {
			if replayed.NativeDiplomaticIntent != nil {
				if sources.context != nil && sources.context.Err() != nil {
					return State{}, nil, Result{}, sources.context.Err()
				}
				if err := rejectNativeQueuedNuclear(&next, replayed); err != nil {
					return State{}, nil, Result{}, err
				}
				continue
			}
			suppressed, suppressErr := planningOrderValidAtBaseline(replayBaseline, replayed, runtime, sources)
			if suppressErr != nil {
				return State{}, nil, Result{}, suppressErr
			}
			if suppressed {
				if err := recordRejectedOrderNotification(&next, replayed); err != nil {
					return State{}, nil, Result{}, err
				}
				continue
			}
			return State{}, nil, Result{}, err
		}
		next = trial
		if replayedEventType == EventCombatResolved {
			var body struct {
				Presentation *BattlePresentation `json:"presentation"`
			}
			if err := json.Unmarshal(replayedEventPayload, &body); err != nil {
				return State{}, nil, Result{}, err
			}
			if body.Presentation != nil {
				resolvedBattlePresentations = append(resolvedBattlePresentations, body.Presentation)
			}
		}
		if replayedEventType == EventPlayerDisconnected {
			resolvedDisconnectPayload = append(json.RawMessage(nil), replayedEventPayload...)
		}
	}
	if resolved.Resolved && nativeSourceTurnSelected(runtime) {
		if err := continueNativeSourcePlanningReplay(&next, resolverState, resolvedPolicy, retainedEarlyEnds, command, runtime, sources); err != nil {
			return State{}, nil, Result{}, err
		}
		if !next.Terminal.Ended {
			next.Phase.ResolutionLocked = false
		}
	} else {
		if err := applyOwnerProductionEnds(&next, resolverState, resolvedPolicy, runtime); err != nil {
			return State{}, nil, Result{}, err
		}
		if resolved.Resolved && !next.Terminal.Ended {
			next.Phase.ResolutionLocked = false
			if next.Policy.Stage == turns.StagePlanning {
				if err := completePolicyRound(&next, runtime); err != nil {
					return State{}, nil, Result{}, err
				}
			}
		}
		if err := applyOwnerProductionBegins(&next, resolverState, resolvedPolicy, runtime); err != nil {
			return State{}, nil, Result{}, err
		}
	}
	eventType := "command.queued"
	eventPayload := canonicalPayload(command.Payload)
	if resolved.Resolved {
		eventType = "turn.resolved"
		if next.Terminal.Ended && nativeSourceTurnSelected(runtime) {
			eventType = EventTerminal
			eventPayload = terminalPayload(&next)
		} else if len(resolvedDisconnectPayload) > 0 {
			eventType = EventPlayerDisconnected
			eventPayload = resolvedDisconnectPayload
		}
	}
	applied, emitted, result, err := finalizeApply(next, command, eventType, eventPayload, nil, sources)
	if err != nil {
		return State{}, nil, Result{}, err
	}
	if len(resolvedBattlePresentations) > 0 {
		if len(emitted) != 1 {
			return State{}, nil, Result{}, errors.New("resolved battle event envelope unavailable")
		}
		emitted[0].BattlePresentations = resolvedBattlePresentations
		if err := admitBattlePresentationEvent(emitted[0]); err != nil {
			return State{}, nil, Result{}, err
		}
	}
	return applied, emitted, result, nil
}

func ordinaryPolicyEnvelope(next State, command Command, runtime *rules.RuntimeRules, sources Sources) (turns.Command, error) {
	resolverCommand := policyEnvelope(command, next.EventSequence+1)
	if command.Type == CommandCombat {
		target, err := prepareArmyCombatTarget(&next, command, runtime)
		if err != nil {
			return turns.Command{}, err
		}
		resolverCommand.TargetPlayerID = target.defenderOwner
	}
	if command.Type == CommandBombard && next.Phase.Mode == turns.ModeHybrid && nativeMixedPlanning(next) {
		var p bombardPayload
		if err := decodePayload(command.Payload, &p); err != nil {
			return turns.Command{}, err
		}
		unit, err := ownedUnit(&next, command.ActorPlayerID, p.UnitID)
		if err != nil {
			return turns.Command{}, err
		}
		targets := bombardEligibleTargets(*unit, bombardTargets(next, command.ActorPlayerID, p.TargetTileID))
		owner := ""
		if len(targets) > 0 {
			owner = targets[0].OwnerID
			for _, target := range targets[1:] {
				if target.OwnerID != owner {
					return turns.Command{}, ErrPhaseRestricted
				}
			}
		} else if city, known := cityByTile(next, p.TargetTileID); known {
			owner = city.OwnerID
		}
		resolverCommand.TargetPlayerID = owner
		resolverCommand.ActionClass = "hostile"
		resolverCommand.Hostile = true
	}
	if command.Type == CommandNuclearAttack && runtime != nil && runtime.NativeNuclearAttack != nil {
		var request NativeNuclearAttackRequest
		if err := decodePayload(command.Payload, &request); err != nil {
			return turns.Command{}, err
		}
		if err := PreflightNativeNuclearAttack(sources.context, next, command.ActorPlayerID, request); err != nil {
			return turns.Command{}, err
		}
		city, known := cityByID(next, request.TargetCityID)
		if !known {
			return turns.Command{}, ErrNativeNuclearAttackUnavailable
		}
		resolverCommand.Hostile = true
		resolverCommand.ActionClass = "hostile"
		resolverCommand.TargetPlayerID = city.OwnerID
	}
	return resolverCommand, nil
}

func policyEnvelope(command Command, receiptSequence int64) turns.Command {
	if command.Type == CommandPass {
		return turns.Command{Kind: turns.CommandPass, ActorID: command.ActorPlayerID}
	}
	if command.Type == CommandRoundComplete {
		return turns.Command{Kind: turns.CommandEarlyEnd, ActorID: command.ActorPlayerID}
	}
	persisted := command
	// Work advances with planning acceptance, not again when the queued ordinary
	// order is resolved. It must not enter the policy's queued-command payload.
	persisted.AI = nil
	persisted.Payload = canonicalPayload(command.Payload)
	if persisted.IdempotencyKey == "" {
		persisted.IdempotencyKey = persisted.ID
	}
	payload, _ := json.Marshal(persisted)
	class, unitOrArmyID, target := planningOrderMetadata(command)
	return turns.Command{Kind: turns.CommandAction, ActorID: command.ActorPlayerID, ActionClass: class, UnitOrArmyID: unitOrArmyID, ReceiptSequence: receiptSequence, Hostile: class == "hostile", TargetPlayerID: target, CommandID: persisted.ID, IdempotencyKey: persisted.IdempotencyKey, Payload: payload}
}

func planningOrderMetadata(command Command) (class, unitOrArmyID, target string) {
	var metadata struct {
		UnitID         string `json:"unit_id"`
		ArmyID         string `json:"army_id"`
		TargetPlayerID string `json:"target_player_id"`
	}
	_ = json.Unmarshal(command.Payload, &metadata)
	unitOrArmyID = metadata.UnitID
	if unitOrArmyID == "" {
		unitOrArmyID = metadata.ArmyID
	}
	class = "non_hostile"
	if command.Type == CommandCombat {
		class = "hostile"
	} else if command.Type == CommandFoundCity || command.Type == CommandRenameCity || command.Type == CommandDisbandCity || command.Type == CommandQueueProduction || command.Type == CommandCancelProduction || command.Type == CommandEditProduction || command.Type == CommandRushBuy || command.Type == CommandSellBuilding || command.Type == CommandSetGovernor {
		class = "economic"
	}
	return class, unitOrArmyID, metadata.TargetPlayerID
}

func decodeQueuedCommand(queued turns.Command) (Command, error) {
	var command Command
	if err := json.Unmarshal(queued.Payload, &command); err != nil {
		return Command{}, fmt.Errorf("decode queued command %q: %w", queued.CommandID, err)
	}
	if err := validateCommand(command); err != nil {
		return Command{}, fmt.Errorf("validate queued command %q: %w", queued.CommandID, err)
	}
	if command.ID != queued.CommandID || command.ActorPlayerID != queued.ActorID {
		return Command{}, errors.New("queued command envelope does not match stored ordering metadata")
	}
	return command, nil
}

// preflightPlanningCommand validates mechanics before storing an intent. Every
// eligible planner can act in this isolated trial, not just ActivePlayerIndex.
func preflightPlanningCommand(state State, command Command, runtime *rules.RuntimeRules, sources Sources) error {
	// The isolated mechanics trial has no live planning timer.
	if state.Policy.Deadline != nil && state.Policy.Deadline.PlanningTurn != 0 {
		state.Policy.Deadline = nil
	}
	if command.Type == CommandNuclearAttack && runtime != nil && runtime.NativeNuclearAttack != nil {
		var request NativeNuclearAttackRequest
		if err := decodePayload(command.Payload, &request); err != nil {
			return err
		}
		state.Phase.ResolutionLocked = true
		return PreflightNativeNuclearAttack(sources.context, state, command.ActorPlayerID, request)
	}
	state.Phase.ResolutionLocked = true
	// Ordinary mechanical preflight is not an actual physical execution frame
	// and cannot authorize a cached diplomatic intent's launch/consumption.
	sources.nativePreflight = true
	_, _, _, err := planningCommandTrial(state, command, runtime, sources)
	return err
}

// planningCommandTrial never leaks partial mutations from a failed order into
// resolution. Noop is explicitly non-mutating and needs no deep-copy allocation.
func planningCommandTrial(state State, command Command, runtime *rules.RuntimeRules, sources Sources) (State, string, json.RawMessage, error) {
	if state.Terminal.Ended {
		return State{}, "", nil, errors.New("game is already terminal")
	}
	trial := state
	if command.Type != CommandNoop {
		var err error
		trial, err = canonicalClone(state)
		if err != nil {
			return State{}, "", nil, err
		}
		copyAIObservationTrace(&trial, state)
	}
	eventType, payload, _, err := applyValidatedMutation(&trial, command, runtime, sources)
	return trial, eventType, payload, err
}

// The caller already owns a canonical execution clone. Preserve invariant
// admission before batch/year work, but do not copy an UNUSED replay baseline
// when no orders can fail. Nonempty resolutions keep the exact isolated clone;
// their baseline distinguishes prior-valid invalidation from corrupt orders.
func planningResolutionBaseline(state State, orders int) (State, error) {
	if orders == 0 {
		return State{}, ValidateState(state)
	}
	return canonicalClone(state)
}

// A previously valid order may be invalidated by earlier ordered actions. Reject
// it privately and continue; invalid/corrupt legacy stored orders still fail
// closed. Checking the untouched round baseline distinguishes these cases.
func planningOrderValidAtBaseline(replayBaseline State, command Command, runtime *rules.RuntimeRules, sources Sources) (bool, error) {
	baseline, err := canonicalClone(replayBaseline)
	if err != nil {
		return false, err
	}
	sources.nativePreflight = true
	_, _, _, err = applyValidatedMutation(&baseline, command, runtime, sources)
	return err == nil, nil
}

func completePolicyRound(state *State, runtime *rules.RuntimeRules) error {
	if nativeSourceTurnSelected(runtime) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// The policy scheduler has already advanced its clock before execution.
	next, err := recalculateRoundForCompletedTurn(*state, state.Phase.Turn-1)
	if err != nil {
		return err
	}
	*state = next
	updateGaiaCountdown(state, runtime, state.Phase.Turn-1)
	if err := advanceYearEffects(state, runtime); err != nil {
		return err
	}
	if winner, reason := evaluateVictory(*state, runtime); winner != "" {
		endGame(state, winner, reason)
	}
	if !ownerProductionCadence(runtime) {
		advanceMovementOrders(state, runtime)
	}
	return nil
}

func refreshStarterMovement(state *State, runtime *rules.RuntimeRules) error {
	resetUnitActionStates(state, runtime)
	if runtime == nil || runtime.Starter.Movement < 1 {
		return nil
	}
	for index := range state.Units {
		if state.Units[index].TransportID == "" {
			if err := healUnitFromTerrainImprovements(state, &state.Units[index]); err != nil {
				return err
			}
		}
		if state.Units[index].TransportID == "" || runtime.Movement.RetailMovementVersion == 1 {
			state.Units[index].Movement = refreshedUnitMovement(*state, state.Units[index], runtime.Starter.Movement)
			state.Units[index].FirstMove = NewFirstMove(runtime)
		}
	}
	return nil
}

func ValidateState(state State) error {
	// One shared verified graph for this pure validation call. Child
	// validators retain every guard; none may mutate or export this runtime.
	runtime, compileErr := readOnlyRuntimeForState(state)
	if compileErr != nil {
		return compileErr
	}
	return validateStateWithRuntime(state, runtime)
}

// runtime belongs to this synchronous read and was compiled from state.Rules.
// Any new invariant that reads live Fog must also run in ViewerAfterFog.
func validateStateWithRuntime(state State, runtime *rules.RuntimeRules) error {
	return validateStateAfterSourceTurn(state, runtime, false)
}

func validateStateAfterSourceTurn(state State, runtime *rules.RuntimeRules, turnAdmitted bool) error {
	if err := validatePaidRushPurchases(state, runtime); err != nil {
		return err
	}
	prepared := stateValidationRules{pin: state.Rules}
	if runtime != nil {
		prepared.runtime, prepared.loaded = *runtime, true
		runtime = &prepared.runtime
	}
	if err := validateProductionBaselines(state, &prepared); err != nil {
		return err
	}
	// Historical receipts share one synchronous read; each still checks its own binding.
	participants := participantValidationRead{state: &state, runtime: runtime}
	if err := participants.validateDiplomaticParticipants(); err != nil {
		return err
	}
	if err := validateNativeMapIntelligencePrepared(state, &prepared); err != nil {
		return err
	}
	for _, unit := range state.Units {
		if unit.NativeVision != nil && (runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || unit.NativeVision.Version != nativeUnitVisionVersion) {
			return ErrNativeSourceFrameUnavailable
		}
	}
	if err := validateNativeWorldGoodValuesPrepared(state, &prepared); err != nil {
		return err
	}
	allEnvironmentsChecked, err := validateNativeCellObjectsPrepared(state, &prepared)
	if err != nil {
		return err
	}
	if err := participants.loadRuntime(); err != nil {
		return err
	}
	if err := participants.validateNativeTradePoolState(); err != nil {
		return err
	}
	if err := validateNativeUnitMovementState(state, runtime); err != nil {
		return err
	}
	if err := validateNativeUnitHealthState(state, runtime); err != nil {
		return err
	}
	if !turnAdmitted {
		if err := participants.validateNativeSourceTurn(); err != nil {
			return err
		}
	}
	if d := state.Policy.Deadline; d != nil && d.PlanningTurn != 0 && (d.PlanningTurn != state.Phase.Turn || !nativePlanningStage(state) || !nativeMixedPlanning(state) || nextNativePlanningHuman(state) != d.PlayerID || state.Phase.ResolutionLocked) {
		return errors.New("invalid native planning deadline")
	}
	if err := validateNativeMixedPlanningReplay(state, runtime); err != nil {
		return err
	}
	if !allEnvironmentsChecked {
		if err := validateSourceCellEnvironmentsPrepared(state, &prepared); err != nil {
			return err
		}
	}
	if err := validateNativeTransitState(state, runtime); err != nil {
		return err
	}
	if err := validateNativeArmyRoster(state, runtime); err != nil {
		return err
	}
	for _, army := range state.Armies {
		if err := participants.validateNativeSourceEntrench(army); err != nil {
			return err
		}
	}
	if err := validateNativePhysicalQueue(state, runtime); err != nil {
		return err
	}
	if err := validateNativeLifecycleJournalPrepared(state, &prepared); err != nil {
		return err
	}
	if err := validateNativeObserverLifecyclePrepared(state, &prepared); err != nil {
		return err
	}
	if err := validateNativePhysicalOrder(state, runtime); err != nil {
		return err
	}
	if state.Topology != nil {
		if err := state.Topology.Validate(); err != nil {
			return err
		}
		if err := validateTileCoordinates(*state.Topology, state.Tiles); err != nil {
			return err
		}
	}
	if state.SchemaVersion != StateSchemaV1 {
		return fmt.Errorf("%w: %d", ErrUnknownStateSchema, state.SchemaVersion)
	}
	if err := validateRulesPinRead(state.Rules, runtime != nil); err != nil {
		return err
	}
	if err := validateAIControl(state); err != nil {
		return err
	}
	if err := validateNativeDiplomaticGenesis(state, runtime); err != nil {
		return err
	}
	if err := participants.validateParticipantCursors(); err != nil {
		return err
	}
	if err := validateNativeIdentities(state, runtime); err != nil {
		return err
	}
	if state.Revision < 0 || state.EventSequence < 0 || state.Phase.Turn < 0 {
		return errors.New("revision, event sequence, and turn must be nonnegative")
	}
	if !turns.SupportedMode(state.Phase.Mode) {
		return fmt.Errorf("unsupported turn mode %q", state.Phase.Mode)
	}
	if state.Phase.ModeVersion != turns.ContractVersion {
		return fmt.Errorf("unsupported turn mode contract version %q", state.Phase.ModeVersion)
	}
	if state.Phase.BaseRevision < 0 || state.Phase.BaseRevision > state.Revision {
		return errors.New("phase base revision is invalid")
	}
	if state.Phase.DeadlineID != "" {
		found := false
		for _, deadline := range state.Deadlines {
			if deadline.ID == state.Phase.DeadlineID {
				found = true
				break
			}
		}
		if !found {
			return errors.New("phase deadline does not exist")
		}
	}
	if len(state.Phase.ActivePlayerOrder) == 0 {
		return errors.New("active player order is required")
	}
	if state.Phase.ActivePlayerIndex < 0 || state.Phase.ActivePlayerIndex >= len(state.Phase.ActivePlayerOrder) {
		return errors.New("active player index is out of range")
	}
	if err := uniqueIDs("overlay", overlayIDs(state.Overlays)); err != nil {
		return err
	}
	if err := uniqueIDs("unit", unitIDs(state.Units)); err != nil {
		return err
	}
	for _, unit := range state.Units {
		if err := validateUnitActionState(unit.ActionState); err != nil {
			return err
		}
	}
	if err := uniqueIDs("city", cityIDs(state.Cities)); err != nil {
		return err
	}
	if err := uniqueIDs("army", armyIDs(state.Armies)); err != nil {
		return err
	}
	if err := uniqueIDs("nation", nationIDs(state.Nations)); err != nil {
		return err
	}
	if err := uniqueIDs("player", playerIDs(state.Players)); err != nil {
		return err
	}
	if err := uniqueIDs("diplomatic relation", relationIDs(state.Diplomacy)); err != nil {
		return err
	}
	if err := uniqueIDs("trade route", tradeRouteIDs(state.TradeRoutes)); err != nil {
		return err
	}
	if err := uniqueIDs("diplomatic proposal", proposalIDs(state.Proposals)); err != nil {
		return err
	}
	if err := validateDiplomaticProtocolPrepared(state, &prepared); err != nil {
		return err
	}
	if err := validateDiplomacyState(state); err != nil {
		return err
	}
	if err := validateTradeRoutes(state); err != nil {
		return err
	}
	if err := uniqueIDs("deadline", deadlineIDs(state.Deadlines)); err != nil {
		return err
	}
	if err := uniqueIDs("active player", state.Phase.ActivePlayerOrder); err != nil {
		return err
	}
	for _, tile := range state.Tiles {
		if tile.Pollution < 0 {
			return errors.New("tile pollution must be nonnegative")
		}
	}
	if err := participants.validateNativeWorldEcologyCache(); err != nil {
		return err
	}
	if state.Pollution != nil {
		for _, value := range state.Pollution.History {
			if value < 0 {
				return errors.New("pollution history must be nonnegative")
			}
		}
	}
	players := makeIDSet(playerIDs(state.Players))
	for _, id := range state.Phase.ActivePlayerOrder {
		if !players[id] {
			return fmt.Errorf("active player %q does not exist", id)
		}
	}
	if err := validateTurnPolicyState(state.Policy, players); err != nil {
		return err
	}
	for _, player := range state.Players {
		if player.Lifecycle != PlayerActive && player.Lifecycle != PlayerLeft {
			return fmt.Errorf("unknown player lifecycle %q", player.Lifecycle)
		}
		if player.Controller != ControllerHuman && player.Controller != ControllerAI {
			return fmt.Errorf("unknown player controller %q", player.Controller)
		}
	}
	for _, nation := range state.Nations {
		if err := participants.validateNativeNationEconomyPrepared(nation, &prepared); err != nil {
			return err
		}
		if name, err := rules.NormalizeLeaderName(nation.LeaderName); err != nil || name != nation.LeaderName {
			return errors.New("nation leader name is invalid")
		}
		if nation.DifficultyStrengths != nil && (nation.DifficultyStrengths.Knowledge < 0 || nation.DifficultyStrengths.Production < 0) {
			return errors.New("difficulty strength snapshot must be nonnegative")
		}
		if nation.GoldIncomeStrength != nil && *nation.GoldIncomeStrength < 0 {
			return errors.New("gold income strength must be nonnegative")
		}
		if nation.GaiaCompletionTurn < 0 || nation.ResearchProgress < 0 || nation.MaxCityCount < 0 || nation.LastPartyTurn < 0 || nation.TradeTransportPoints < 0 {
			return errors.New("nation counters must be nonnegative")
		}
		if nation.PublicWorksPercent != nil && (*nation.PublicWorksPercent < 0 || *nation.PublicWorksPercent > 100) {
			return errors.New("nation public works percent is out of range")
		}
		if nation.PeaceMovement != nil && (nation.PeaceMovement.RawOverseasDefeat < 0 || nation.PeaceMovement.RawHomeDefeat < 0 || nation.PeaceMovement.UnitsLostOverseas < 0 || nation.PeaceMovement.UnitsLostHome < 0) {
			return errors.New("nation counters must be nonnegative")
		}
		if nation.Readiness != "" && !supportedReadiness(nation.Readiness) {
			return errors.New("nation readiness is unsupported")
		}
	}
	if state.Barbarians != nil {
		if state.Barbarians.PlayerID == "" {
			return errors.New("barbarian controller identity is missing")
		}
		if player, exists := playerByIDValue(state, state.Barbarians.PlayerID); exists && (!isBarbarianPlayer(state, player.ID) || player.Controller != ControllerAI) {
			return errors.New("barbarian controller must be a neutral AI")
		}
	}
	if err := validateRuins(state); err != nil {
		return err
	}
	if err := validateMovementOrders(state); err != nil {
		return err
	}
	if err := validateUnitState(state); err != nil {
		return err
	}
	if err := participants.validateCityStatePrepared(&prepared); err != nil {
		return err
	}
	if err := validateCityTerritory(state); err != nil {
		return err
	}
	if err := validateNativeHappinessTimerScopes(state, runtime); err != nil {
		return err
	}
	if err := validateSpecialState(state); err != nil {
		return err
	}
	if err := validateRNG(state.RNG); err != nil {
		return err
	}
	if err := validateNativePlayerIndices(state, runtime); err != nil {
		return err
	}
	if err := validateResearchStopsPrepared(state, &prepared); err != nil {
		return err
	}
	if err := validateNativeResearchOffersPrepared(state, &prepared); err != nil {
		return err
	}
	if err := validateRetailRandomStatePrepared(state, &prepared); err != nil {
		return err
	}
	if state.Terminal.Ended != (state.Terminal.Reason != "" && state.Terminal.WinningPlayerID != "") {
		return errors.New("terminal state must have complete metadata exactly when ended")
	}
	if err := participants.validateNativeSourceScoreState(); err != nil {
		return err
	}
	if err := validateNativeWorldUnionTerminal(state, runtime); err != nil {
		return err
	}
	if err := validateNativeSourceGaiaTerminal(state, runtime); err != nil {
		return err
	}
	return nil
}

func validateTradeRoutes(state State) error {
	cities := makeIDSet(cityIDs(state.Cities))
	armies := makeIDSet(armyIDs(state.Armies))
	for _, route := range state.TradeRoutes {
		if route.ID == "" || route.SourceCityID == "" || route.DestinationCityID == "" || route.SourceCityID == route.DestinationCityID || route.TransportCost < 0 {
			return errors.New("trade route is invalid")
		}
		if len(state.Cities) > 0 && (!cities[route.SourceCityID] || !cities[route.DestinationCityID]) {
			return errors.New("trade route city does not exist")
		}
		if route.PiratingArmyID != "" && len(state.Armies) > 0 && !armies[route.PiratingArmyID] {
			return errors.New("trade route pirating army does not exist")
		}
	}
	return nil
}

func validateTurnPolicyState(policy TurnPolicyState, players map[string]bool) error {
	if policy.Stage != "" && policy.Stage != turns.StagePlanning && policy.Stage != turns.StageConflict && policy.Stage != turns.StageSourceReplay {
		return fmt.Errorf("unsupported turn policy stage %q", policy.Stage)
	}
	if policy.ComponentIndex < 0 || policy.Recalculations < 0 {
		return errors.New("turn policy counters must be nonnegative")
	}
	if len(policy.Components) == 0 && policy.ComponentIndex != 0 {
		return errors.New("turn policy component index requires components")
	}
	if len(policy.Components) > 0 && policy.ComponentIndex >= len(policy.Components) {
		return errors.New("turn policy component index is out of range")
	}
	if err := uniqueIDs("turn policy early end", policy.EarlyEnds); err != nil {
		return err
	}
	for _, playerID := range policy.EarlyEnds {
		if !players[playerID] {
			return fmt.Errorf("turn policy early end player %q does not exist", playerID)
		}
	}
	for _, command := range policy.Queue {
		if command.Kind == "" || command.CommandID == "" || command.IdempotencyKey == "" || !json.Valid(command.Payload) || !players[command.ActorID] || command.ReceiptSequence < 0 {
			return errors.New("turn policy queue command is invalid")
		}
		if command.TargetPlayerID != "" && !players[command.TargetPlayerID] {
			return fmt.Errorf("turn policy target player %q does not exist", command.TargetPlayerID)
		}
	}
	if policy.Deadline != nil {
		if policy.Deadline.PlayerID == "" || !players[policy.Deadline.PlayerID] || policy.Deadline.AtUnix < 1 {
			return errors.New("turn policy deadline is invalid")
		}
	}
	for _, war := range policy.Wars {
		if war.A == "" || war.B == "" || war.A == war.B || !players[war.A] || !players[war.B] {
			return errors.New("turn policy war is invalid")
		}
	}
	for _, component := range policy.Components {
		if len(component) == 0 || uniqueIDs("turn policy component", component) != nil {
			return errors.New("turn policy conflict component is invalid")
		}
		for _, playerID := range component {
			if !players[playerID] {
				return fmt.Errorf("turn policy component player %q does not exist", playerID)
			}
		}
	}
	return nil
}

func CheckInvariants(state State) error { return ValidateState(state) }

func CanonicalStateJSON(state State) ([]byte, error) {
	normalized, err := prepareCanonicalState(state)
	if err != nil {
		return nil, err
	}
	return marshalCanonicalState(normalized, NativeDiplomaticReplyActor(normalized))
}

func prepareCanonicalState(state State) (State, error) {
	if err := validateCanonicalInput(state); err != nil {
		return State{}, err
	}
	return normalizedStorageCopy(state)
}
func validateCanonicalInput(state State) error {
	if state.NativeSourcePreflight {
		return ErrNativeSourceFrameUnavailable
	}
	return ValidateState(state)
}
func normalizedStorageCopy(state State) (State, error) {
	state = cloneStateForNormalization(state)
	if err := normalizeState(&state); err != nil {
		return State{}, err
	}
	return state, nil
}

func marshalCanonicalState(state State, actor string) ([]byte, error) {
	// Scheduling metadata is storage-only: State has no corresponding field,
	// so restore and gameplay hashing cannot grant it authority.
	if actor != "" {
		return marshalMatchingArchiveEnvelope(struct {
			State
			ReplyActor string `json:"diplomatic_reply_actor"`
		}{state, actor})
	}
	return marshalMatchingArchiveEnvelope(state)
}

// CanonicalStateHash hashes gameplay authority only; storage audit timestamps are excluded.
func CanonicalStateHash(state State) (string, error) {
	canonical, err := GameplayStateJSON(state)
	if err != nil {
		return "", err
	}
	return hashBytes(canonical), nil
}

// GameplayStateJSON is the stable hash projection of State. It retains every
// authoritative field while explicitly excluding audit-only timestamps.
func GameplayStateJSON(state State) ([]byte, error) {
	if state.NativeSourcePreflight {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if err := ValidateState(state); err != nil {
		return nil, err
	}
	state = cloneStateForNormalization(state)
	if err := normalizeState(&state); err != nil {
		return nil, err
	}
	state.Audit = Audit{}
	return marshalMatchingArchiveEnvelope(state)
}

// GameplayEventsJSON is the stable hash projection of ordered internal events.
func GameplayEventsJSON(events []Event) ([]byte, error) {
	canonical, err := CanonicalEventsJSON(events)
	if err != nil {
		return nil, err
	}
	var projected []Event
	if err := json.Unmarshal(canonical, &projected); err != nil {
		return nil, fmt.Errorf("decode canonical events: %w", err)
	}
	for index := range projected {
		projected[index].AuditAt = time.Time{}
	}
	return json.Marshal(projected)
}

// CanonicalEventsHash hashes event authority only; audit timestamps are excluded.
func CanonicalEventsHash(events []Event) (string, error) {
	canonical, err := GameplayEventsJSON(events)
	if err != nil {
		return "", err
	}
	return hashBytes(canonical), nil
}

// GameplayArtifactHash hashes the complete authoritative state and ordered events.
func GameplayArtifactHash(state State, events []Event) (string, error) {
	stateJSON, err := GameplayStateJSON(state)
	if err != nil {
		return "", err
	}
	eventJSON, err := GameplayEventsJSON(events)
	if err != nil {
		return "", err
	}
	return hashBytes(append(append(stateJSON, '\n'), eventJSON...)), nil
}

func hashBytes(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

// DecodeCanonicalStateJSON rejects malformed, unknown, and invariant-violating state bytes.
func DecodeCanonicalStateJSON(data []byte) (State, error) {
	return decodedStates.decode(data)
}

func decodeCanonicalStateJSON(data []byte) (State, error) {
	state, err := parseCanonicalStateJSON(data)
	if err != nil {
		return State{}, err
	}
	return canonicalClone(state)
}

// parseCanonicalStateJSON supplies a private typed representation, NOT an
// admitted state. Complete cloneOwnedState validation/ownership/normalization
// must succeed before returning a world or retaining this graph in a cache.
func parseCanonicalStateJSON(data []byte) (State, error) {
	if err := validateCityProductionMetadataJSON(data); err != nil {
		return State{}, err
	}
	if canonicalSourceKeysAbsent(data) {
		var state State
		if err := json.Unmarshal(data, &state); err == nil {
			return state, nil
		}
		// Successful typed decoding is part of the proof. Malformed shapes must
		// still follow the original raw-first error path, never a new error.
	}
	if err := validateCanonicalSourceJSONForDecode(data); err != nil {
		return State{}, err
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, fmt.Errorf("decode canonical state: %w", err)
	}
	return state, nil
}

func CanonicalEventsJSON(events []Event) ([]byte, error) {
	copied := append([]Event(nil), events...)
	for index := range copied {
		if copied[index].SchemaVersion != EventSchemaV1 || copied[index].ID == "" || copied[index].Sequence <= 0 || copied[index].Ordinal < 0 {
			return nil, errors.New("invalid event")
		}
		copied[index].Payload = canonicalPayload(copied[index].Payload)
		if index > 0 && (copied[index-1].Sequence > copied[index].Sequence || (copied[index-1].Sequence == copied[index].Sequence && copied[index-1].Ordinal >= copied[index].Ordinal)) {
			return nil, errors.New("events must be in stable sequence order")
		}
	}
	return json.Marshal(copied)
}

func canonicalClone(state State) (State, error) {
	return cloneOwnedState(state)
}

func cloneIntMap(input map[string]int) map[string]int {
	if input == nil {
		return nil
	}
	output := make(map[string]int, len(input))
	for key, value := range input {
		output[key] = value
	}
	return output
}

func cloneStateForNormalization(state State) State {
	state.NativeDiplomacy = cloneNativeDiplomacyState(state.NativeDiplomacy)
	state.NativeGoodValues = cloneNativeWorldGoodValues(state.NativeGoodValues)
	state.NativeTradeRoutes = cloneNativeTradeState(state.NativeTradeRoutes)
	state.NativeMapIntelligence = cloneNativeMapIntelligence(state.NativeMapIntelligence)
	state.NativeSourceTurn = cloneNativeSourceTurn(state.NativeSourceTurn)
	state.NativeArmyRoster = cloneNativeArmyRoster(state.NativeArmyRoster)
	state.NativeLifecycleJournal = cloneNativeLifecycleJournal(state.NativeLifecycleJournal)
	state.NativeObserverLifecycle = cloneNativeObserverLifecycle(state.NativeObserverLifecycle)
	state.NativePhysicalOrder = cloneNativePhysicalOrder(state.NativePhysicalOrder)
	state.NativeDiplomaticGenesis = cloneNativeDiplomaticGenesis(state.NativeDiplomaticGenesis)
	state.Pollution = cloneNativeWorldPollution(state.Pollution)
	state.AIControl = cloneAIControl(state.AIControl)
	state.DiplomaticProtocol = cloneDiplomaticProtocol(state.DiplomaticProtocol)
	state.Overlays = append([]TileOverlay(nil), state.Overlays...)
	for index := range state.Overlays {
		state.Overlays[index].NativeWork = copyMapValue(state.Overlays[index].NativeWork)
		if state.Overlays[index].NativeConnectivity != nil {
			value := *state.Overlays[index].NativeConnectivity
			state.Overlays[index].NativeConnectivity = &value
		}
	}
	if len(state.Tiles) == 0 {
		state.Tiles = nil
	} else {
		state.Tiles = cloneTileBatch(state.Tiles)
	}
	state.Units = append([]Unit(nil), state.Units...)
	for index := range state.Units {
		state.Units[index].NativeMovement = cloneNativeUnitMovement(state.Units[index].NativeMovement)
		state.Units[index].NativeHealth = cloneNativeUnitHealth(state.Units[index].NativeHealth)
		state.Units[index].NativeVision = cloneNativeUnitVision(state.Units[index].NativeVision)
		state.Units[index].ExactHealth = cloneLegacyExactHealth(state.Units[index].ExactHealth)
		state.Units[index].NativeTransit = CloneNativeUnitTransit(state.Units[index].NativeTransit)
		state.Units[index].ActionState = cloneUnitActionState(state.Units[index].ActionState)
		if state.Units[index].FirstMove != nil {
			value := *state.Units[index].FirstMove
			state.Units[index].FirstMove = &value
		}
	}
	for index := range state.Units {
		state.Units[index].NativeTraderPosition = cloneNativeTraderPosition(state.Units[index].NativeTraderPosition)
		state.Units[index].CargoDomains = append([]string(nil), state.Units[index].CargoDomains...)
		state.Units[index].CargoClasses = append([]string(nil), state.Units[index].CargoClasses...)
		state.Units[index].Effects = cloneEffects(state.Units[index].Effects)
	}
	state.Cities = append([]City(nil), state.Cities...)
	for index := range state.Cities {
		if baseline := state.Cities[index].ProductionBaseline; baseline != nil {
			copy := *baseline
			state.Cities[index].ProductionBaseline = &copy
		}
		if purchase := state.Cities[index].PaidRush; purchase != nil {
			copy := *purchase
			state.Cities[index].PaidRush = &copy
		}
		state.Cities[index].NativeEconomy = cloneNativeCityEconomy(state.Cities[index].NativeEconomy)
		if state.Cities[index].Governor != nil {
			governor := *state.Cities[index].Governor
			state.Cities[index].Governor = &governor
		}
		if state.Cities[index].Specialists != nil {
			state.Cities[index].Specialists = cloneIntMap(state.Cities[index].Specialists)
		}
		state.Cities[index].WorkedTileIDs = append([]string(nil), state.Cities[index].WorkedTileIDs...)
		state.Cities[index].Queue = append([]ProductionItem(nil), state.Cities[index].Queue...)
		state.Cities[index].Buildings = append([]Building(nil), state.Cities[index].Buildings...)
		state.Cities[index].Obsolete = append([]string(nil), state.Cities[index].Obsolete...)
		state.Cities[index].Effects = cloneEffects(state.Cities[index].Effects)
		for item := range state.Cities[index].Queue {
			state.Cities[index].Queue[item].Effects = cloneEffects(state.Cities[index].Queue[item].Effects)
		}
		for building := range state.Cities[index].Buildings {
			state.Cities[index].Buildings[building].Effects = cloneEffects(state.Cities[index].Buildings[building].Effects)
		}
	}
	state.MovementOrders = append([]MovementOrder(nil), state.MovementOrders...)
	for index := range state.MovementOrders {
		state.MovementOrders[index].UnitIDs = append([]string(nil), state.MovementOrders[index].UnitIDs...)
	}
	state.Armies = append([]Army(nil), state.Armies...)
	for index := range state.Armies {
		state.Armies[index].NativeBegin = copyMapValue(state.Armies[index].NativeBegin)
		if state.Armies[index].NativeBegin != nil {
			state.Armies[index].NativeBegin.Entrench = cloneNativeSourceEntrench(state.Armies[index].NativeBegin.Entrench)
		}
		state.Armies[index].NativeOrders = copyMapValue(state.Armies[index].NativeOrders)
		state.Armies[index].UnitIDs = append([]string(nil), state.Armies[index].UnitIDs...)
	}
	state.Nations = append([]Nation(nil), state.Nations...)
	for index := range state.Nations {
		state.Nations[index].NativeScoreHistory = copyMapValue(state.Nations[index].NativeScoreHistory)
		state.Nations[index].NativeParticipant = cloneNativeParticipantCursor(state.Nations[index].NativeParticipant)
		state.Nations[index].NativeEconomy = cloneNativeNationEconomy(state.Nations[index].NativeEconomy)
		state.Nations[index].Effects = cloneEffects(state.Nations[index].Effects)
		state.Nations[index].Advances = append([]string(nil), state.Nations[index].Advances...)
		state.Nations[index].ResearchOffers = cloneNativeResearchOffers(state.Nations[index].ResearchOffers)
		state.Nations[index].NativeIdentity = cloneNativePlayerIdentity(state.Nations[index].NativeIdentity)
		state.Nations[index].Embassies = append([]string(nil), state.Nations[index].Embassies...)
		if state.Nations[index].PeaceMovement != nil {
			peaceMovement := *state.Nations[index].PeaceMovement
			state.Nations[index].PeaceMovement = &peaceMovement
		}
		state.Nations[index].CityReports = append([]CityReport(nil), state.Nations[index].CityReports...)
		for report := range state.Nations[index].CityReports {
			state.Nations[index].CityReports[report].Buildings = append([]string(nil), state.Nations[index].CityReports[report].Buildings...)
			state.Nations[index].CityReports[report].Effects = cloneEffects(state.Nations[index].CityReports[report].Effects)
		}
	}
	state.Wonders = append([]Wonder(nil), state.Wonders...)
	for index := range state.Wonders {
		state.Wonders[index].Effects = cloneEffects(state.Wonders[index].Effects)
	}
	state.Diplomacy = append([]DiplomaticRelation(nil), state.Diplomacy...)
	for i := range state.Diplomacy {
		state.Diplomacy[i].WarHistory = cloneDiplomaticWarHistory(state.Diplomacy[i].WarHistory)
		state.Diplomacy[i].ResearchStops = cloneResearchStops(state.Diplomacy[i].ResearchStops)
	}
	state.TradeRoutes = append([]TradeRoute(nil), state.TradeRoutes...)
	for n := range state.TradeRoutes {
		state.TradeRoutes[n].Native = cloneNativeResourceRoute(state.TradeRoutes[n].Native)
	}
	state.Proposals = append([]DiplomaticProposal(nil), state.Proposals...)
	for n := range state.Proposals {
		state.Proposals[n] = cloneDiplomaticProposal(state.Proposals[n])
	}
	state.Players = append([]Player(nil), state.Players...)
	for i := range state.Players {
		if state.Players[i].NativeIndex != nil {
			index := *state.Players[i].NativeIndex
			state.Players[i].NativeIndex = &index
		}
	}
	state.Phase.ActivePlayerOrder = append([]string(nil), state.Phase.ActivePlayerOrder...)
	state.Policy.Queue = append([]TurnPolicyCommand(nil), state.Policy.Queue...)
	for index := range state.Policy.Queue {
		state.Policy.Queue[index].Payload = append(json.RawMessage(nil), state.Policy.Queue[index].Payload...)
		state.Policy.Queue[index].NativePhysicalBinding = cloneNativeQueuedPhysicalBinding(state.Policy.Queue[index].NativePhysicalBinding)
	}
	state.Policy.Wars = append([]TurnPolicyWar(nil), state.Policy.Wars...)
	state.Policy.EarlyEnds = append([]string(nil), state.Policy.EarlyEnds...)
	state.Policy.Components = append([][]string(nil), state.Policy.Components...)
	for index := range state.Policy.Components {
		state.Policy.Components[index] = append([]string(nil), state.Policy.Components[index]...)
	}
	if state.Policy.Deadline != nil {
		deadline := *state.Policy.Deadline
		state.Policy.Deadline = &deadline
	}
	state.Fog = append([]FogObservation(nil), state.Fog...)
	for index := range state.Fog {
		state.Fog[index].CityEffects = cloneEffects(state.Fog[index].CityEffects)
	}
	state.Notifications = append([]Notification(nil), state.Notifications...)
	state.RNG = append([]RNGDomainState(nil), state.RNG...)
	state.Deadlines = append([]Deadline(nil), state.Deadlines...)
	return state
}

func normalizeState(state *State) error {
	return normalizeStateWithTileSort(state, true)
}

// A retained physical root may omit sorting only after its owner proved strict
// ID order. Every codec/normalization step for the remaining graph still runs.
func normalizeStateWithTileSort(state *State, sortTiles bool) error {
	if err := normalizeNativeLifecycleRules(state); err != nil {
		return err
	}
	if state.AIControl != nil {
		sortNontrivialStateSlice(state.AIControl.Players, func(i, j int) bool { return state.AIControl.Players[i].PlayerID < state.AIControl.Players[j].PlayerID })
	}
	sortNontrivialStateSlice(state.Overlays, func(i, j int) bool { return state.Overlays[i].ID < state.Overlays[j].ID })
	if sortTiles {
		sortNontrivialStateSlice(state.Tiles, func(i, j int) bool { return state.Tiles[i].ID < state.Tiles[j].ID })
	}
	sortNontrivialStateSlice(state.Units, func(i, j int) bool { return state.Units[i].ID < state.Units[j].ID })
	sortNontrivialStateSlice(state.Cities, func(i, j int) bool { return state.Cities[i].ID < state.Cities[j].ID })
	sortNontrivialStateSlice(state.Armies, func(i, j int) bool { return state.Armies[i].ID < state.Armies[j].ID })
	sortNontrivialStateSlice(state.MovementOrders, func(i, j int) bool { return state.MovementOrders[i].UnitID < state.MovementOrders[j].UnitID })
	for index := range state.MovementOrders {
		sort.Strings(state.MovementOrders[index].UnitIDs)
	}
	sortNontrivialStateSlice(state.Nations, func(i, j int) bool { return state.Nations[i].ID < state.Nations[j].ID })
	sortNontrivialStateSlice(state.Wonders, func(i, j int) bool { return state.Wonders[i].ID < state.Wonders[j].ID })
	sortNontrivialStateSlice(state.Diplomacy, func(i, j int) bool { return state.Diplomacy[i].ID < state.Diplomacy[j].ID })
	sortNontrivialStateSlice(state.TradeRoutes, func(i, j int) bool { return state.TradeRoutes[i].ID < state.TradeRoutes[j].ID })
	sortNontrivialStateSlice(state.Proposals, func(i, j int) bool { return state.Proposals[i].ID < state.Proposals[j].ID })
	sortNontrivialStateSlice(state.Players, func(i, j int) bool { return state.Players[i].ID < state.Players[j].ID })
	sortNontrivialStateSlice(state.Fog, func(i, j int) bool {
		if state.Fog[i].PlayerID == state.Fog[j].PlayerID {
			return state.Fog[i].TileID < state.Fog[j].TileID
		}
		return state.Fog[i].PlayerID < state.Fog[j].PlayerID
	})
	sortNontrivialStateSlice(state.RNG, func(i, j int) bool { return state.RNG[i].Domain < state.RNG[j].Domain })
	sortNontrivialStateSlice(state.Deadlines, func(i, j int) bool { return state.Deadlines[i].ID < state.Deadlines[j].ID })
	sort.Strings(state.Policy.EarlyEnds)
	sortNontrivialStateSlice(state.Policy.Queue, func(i, j int) bool {
		left, right := state.Policy.Queue[i], state.Policy.Queue[j]
		if left.ReceiptSequence != right.ReceiptSequence {
			return left.ReceiptSequence < right.ReceiptSequence
		}
		if left.ActorID != right.ActorID {
			return left.ActorID < right.ActorID
		}
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		return left.UnitOrArmyID < right.UnitOrArmyID
	})
	for index := range state.Policy.Components {
		sort.Strings(state.Policy.Components[index])
	}
	for index := range state.Policy.Wars {
		if state.Policy.Wars[index].B < state.Policy.Wars[index].A {
			state.Policy.Wars[index].A, state.Policy.Wars[index].B = state.Policy.Wars[index].B, state.Policy.Wars[index].A
		}
	}
	sortNontrivialStateSlice(state.Policy.Wars, func(i, j int) bool {
		if state.Policy.Wars[i].A != state.Policy.Wars[j].A {
			return state.Policy.Wars[i].A < state.Policy.Wars[j].A
		}
		return state.Policy.Wars[i].B < state.Policy.Wars[j].B
	})
	for i := range state.Units {
		normalizeEffects(state.Units[i].Effects)
		sort.Strings(state.Units[i].CargoDomains)
		sort.Strings(state.Units[i].CargoClasses)
	}
	for i := range state.Cities {
		normalizeEffects(state.Cities[i].Effects)
		sort.Strings(state.Cities[i].WorkedTileIDs)
		sort.Strings(state.Cities[i].Obsolete)
		for item := range state.Cities[i].Queue {
			normalizeEffects(state.Cities[i].Queue[item].Effects)
		}
		for building := range state.Cities[i].Buildings {
			normalizeEffects(state.Cities[i].Buildings[building].Effects)
		}
	}
	for i := range state.Wonders {
		normalizeEffects(state.Wonders[i].Effects)
	}
	for i := range state.Fog {
		normalizeEffects(state.Fog[i].CityEffects)
	}
	for i := range state.Nations {
		normalizeEffects(state.Nations[i].Effects)
		sort.Strings(state.Nations[i].Advances)
		sort.Strings(state.Nations[i].Embassies)
		for report := range state.Nations[i].CityReports {
			normalizeEffects(state.Nations[i].CityReports[report].Effects)
			sort.Strings(state.Nations[i].CityReports[report].Buildings)
		}
		sortNontrivialStateSlice(state.Nations[i].CityReports, func(left, right int) bool {
			return state.Nations[i].CityReports[left].CityID < state.Nations[i].CityReports[right].CityID
		})
	}
	for i := range state.Armies {
		if state.Armies[i].MemberOrderVersion == "" {
			sort.Strings(state.Armies[i].UnitIDs)
		}
	}
	return nil
}

func normalizeEffects(effects []Effect) {
	slices.SortFunc(effects, func(a, b Effect) int { return cmp.Compare(a.ID, b.ID) })
}

// ValidateState admitted world immediately before this call. Nothing borrowed
// has run since. Only byte-identical definitions AND matching metadata inherit
// that result. Equivalent but differently encoded inputs take the cold path.
func validateCommandRulesPin(world, pin RulesPin) error {
	if world.Version == pin.Version && world.ContentHash == pin.ContentHash && bytes.Equal(world.Definitions, pin.Definitions) {
		return nil
	}
	if err := validateRulesPin(pin); err != nil {
		return err
	}
	if !sameRulesPin(world, pin) {
		return ErrRulesPinMismatch
	}
	return nil
}

// runtimeBound is local to validateStateWithRuntime: readOnlyRuntimeForState
// compiled these exact definition bytes under this exact hash during this read.
// Compilation does not validate the outer pin version, and legacy/no-program
// inputs retain the ordinary pin checks.
func validateRulesPinRead(pin RulesPin, runtimeBound bool) error {
	if runtimeBound && strings.TrimSpace(pin.Version) != "" {
		return nil
	}
	return validateRulesPin(pin)
}

func validateRulesPin(pin RulesPin) error {
	if strings.TrimSpace(pin.Version) == "" || len(pin.ContentHash) != sha256.Size*2 {
		return errors.New("rules pin requires version and SHA-256 content hash")
	}
	if _, err := hex.DecodeString(pin.ContentHash); err != nil {
		return errors.New("rules pin content hash must be hexadecimal")
	}
	if len(pin.Definitions) > 0 && string(pin.Definitions) != "null" {
		canonical, err := rules.CanonicalDefinitions(pin.Definitions)
		if err != nil {
			return errors.New("rules pin definitions must be canonical JSON")
		}
		digest := sha256.Sum256(canonical)
		if hex.EncodeToString(digest[:]) != pin.ContentHash {
			return errors.New("rules pin definitions do not match content hash")
		}
	}
	return nil
}

func sameRulesPin(left, right RulesPin) bool {
	if left.Version != right.Version || left.ContentHash != right.ContentHash {
		return false
	}
	if normalizedDefinitions(left.Definitions) == "" && normalizedDefinitions(right.Definitions) == "" {
		return true
	}
	leftDefinitions, leftErr := rules.CanonicalDefinitions([]byte(normalizedDefinitions(left.Definitions)))
	rightDefinitions, rightErr := rules.CanonicalDefinitions([]byte(normalizedDefinitions(right.Definitions)))
	return leftErr == nil && rightErr == nil && string(leftDefinitions) == string(rightDefinitions)
}

func hasRuntimeDefinitions(definitions json.RawMessage) bool {
	if len(definitions) == 0 || string(definitions) == "null" {
		return false
	}
	version, err := rules.DefinitionsVersion(definitions)
	return err == nil && version != ""
}

func normalizedDefinitions(definitions json.RawMessage) string {
	if len(definitions) == 0 || string(definitions) == "null" {
		return ""
	}
	return string(definitions)
}
func validateCommand(command Command) error {
	if command.SchemaVersion != CommandSchemaV1 {
		return fmt.Errorf("%w: %d", ErrUnknownCommandSchema, command.SchemaVersion)
	}
	if command.ID == "" || command.ActorPlayerID == "" || command.Type == "" {
		return errors.New("command id, actor player id, and type are required")
	}
	if len(command.Payload) > 0 && !json.Valid(command.Payload) {
		return errors.New("command payload must be valid JSON")
	}
	return nil
}
func validateSources(sources Sources) error {
	if sources.Clock == nil || sources.IDs == nil || sources.RNG == nil {
		return errors.New("clock, ID, and RNG sources are required")
	}
	return nil
}
func validateRNG(entries []RNGDomainState) error {
	if len(entries) < 3 || len(entries) > 4 {
		return errors.New("all named RNG domains are required")
	}
	seen := makeIDSet(nil)
	for _, entry := range entries {
		if entry.Domain != RNGDomainCombat && entry.Domain != RNGDomainSpecialAction && entry.Domain != RNGDomainAI && entry.Domain != RNGDomainRiot {
			return fmt.Errorf("unknown RNG domain %q", entry.Domain)
		}
		if seen[entry.Domain] {
			return fmt.Errorf("duplicate RNG domain %q", entry.Domain)
		}
		seen[entry.Domain] = true
	}
	for _, domain := range []string{RNGDomainCombat, RNGDomainSpecialAction, RNGDomainAI} {
		if !seen[domain] {
			return fmt.Errorf("missing RNG domain %q", domain)
		}
	}
	return nil
}
func canonicalPayload(payload json.RawMessage) json.RawMessage {
	if len(payload) == 0 {
		return nil
	}
	var value any
	if json.Unmarshal(payload, &value) != nil {
		return append(json.RawMessage(nil), payload...)
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return append(json.RawMessage(nil), payload...)
	}
	return canonical
}
func uniqueIDs(kind string, ids []string) error {
	seen := makeIDSet(nil)
	for _, id := range ids {
		if id == "" {
			return fmt.Errorf("%s id is required", kind)
		}
		if seen[id] {
			return fmt.Errorf("duplicate %s id %q", kind, id)
		}
		seen[id] = true
	}
	return nil
}
func makeIDSet(ids []string) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}
func overlayIDs(items []TileOverlay) []string {
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	return ids
}
func unitIDs(items []Unit) []string {
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	return ids
}
func cityIDs(items []City) []string {
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	return ids
}
func armyIDs(items []Army) []string {
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	return ids
}
func nationIDs(items []Nation) []string {
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	return ids
}
func playerIDs(items []Player) []string {
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	return ids
}
func relationIDs(items []DiplomaticRelation) []string {
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	return ids
}

func tradeRouteIDs(items []TradeRoute) []string {
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	return ids
}

func proposalIDs(items []DiplomaticProposal) []string {
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	return ids
}

func deadlineIDs(items []Deadline) []string {
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	return ids
}
