package engine

import (
	"fmt"
	"hash/maphash"
	"math"
	"sync/atomic"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const MaxNativeSourceEvents = 1 << 16

type NativeSourceEventKind string

const (
	NativeSourceEventNextDiplomaticState NativeSourceEventKind = "next-diplomatic-state"
	NativeSourceEventNextStrategicState  NativeSourceEventKind = "next-strategic-state"
	NativeSourceEventBeginTurn           NativeSourceEventKind = "begin-turn"
	NativeSourceEventEndTurn             NativeSourceEventKind = "end-turn"
	NativeSourceEventComputeMotivations  NativeSourceEventKind = "compute-motivations"
	NativeSourceEventBeginScheduler      NativeSourceEventKind = "begin-scheduler"
	NativeSourceEventProcessMatches      NativeSourceEventKind = "process-matches"
)

const (
	NativeSourceEventWormholeTurn             NativeSourceEventKind    = "wormhole-turn"
	NativeSourceEventPlayerPatience           NativeSourceEventKind    = "player-patience"
	NativeSourceEventPeaceMovement            NativeSourceEventKind    = "peace-movement"
	NativeSourceEventPollutionTurn            NativeSourceEventKind    = "pollution-turn"
	NativeSourceEventBeginAllCities           NativeSourceEventKind    = "begin-all-cities"
	NativeSourceEventCityPreProduction        NativeSourceEventKind    = "city-pre-production"
	NativeSourceEventBeginProduction          NativeSourceEventKind    = "begin-production"
	NativeSourceEventCityBegin                NativeSourceEventKind    = "city-begin"
	NativeSourceEventBuildFront               NativeSourceEventKind    = "build-front"
	NativeSourceEventSettle                   NativeSourceEventKind    = "settle"
	NativeSourceEventCreateCity               NativeSourceEventKind    = "create-city"
	NativeSourceEventKillFounder              NativeSourceEventKind    = "kill-founding-unit"
	NativeSourceEventCreateBuilding           NativeSourceEventKind    = "create-building"
	NativeSourceEventCreateUnit               NativeSourceEventKind    = "create-unit"
	NativeSourceEventCreatedArmy              NativeSourceEventKind    = "created-army"
	NativeSourceEventZeroProduction           NativeSourceEventKind    = "zero-production"
	NativeSourceEventClearOrders              NativeSourceEventKind    = "clear-orders"
	NativeSourceEventSettleOrder              NativeSourceEventKind    = "settle-order"
	NativeSourceEventEntrenchOrder            NativeSourceEventKind    = "entrench-order"
	NativeSourceEventEntrenchUnit             NativeSourceEventKind    = "entrench-unit"
	NativeSourceEventBeginSupport             NativeSourceEventKind    = "begin-support"
	NativeSourceEventBeginImprovements        NativeSourceEventKind    = "begin-improvements"
	NativeSourceEventCreateImprovement        NativeSourceEventKind    = "create-improvement"
	NativeSourceEventImprovementAddTurn       NativeSourceEventKind    = "improvement-add-turn"
	NativeSourceEventImprovementComplete      NativeSourceEventKind    = "improvement-complete"
	NativeSourceEventUnitVision               NativeSourceEventKind    = "unit-vision"
	NativeSourceEventCityVision               NativeSourceEventKind    = "city-vision"
	NativeSourceEventBeginAgreements          NativeSourceEventKind    = "begin-agreements"
	NativeSourceEventResetMovement            NativeSourceEventKind    = "reset-all-movement"
	NativeSourceEventAttemptRevolt            NativeSourceEventKind    = "attempt-revolt"
	NativeSourceEventBeginEndGame             NativeSourceEventKind    = "begin-endgame"
	NativeSourceEventBeginUnit                NativeSourceEventKind    = "begin-unit"
	NativeSourceEventBeginTurnExecute         NativeSourceEventKind    = "begin-turn-execute"
	NativeSourceEventBeginArmy                NativeSourceEventKind    = "begin-army"
	NativeSourceEventBeginGovernment          NativeSourceEventKind    = "begin-government"
	NativeSourceEventAIFinishBegin            NativeSourceEventKind    = "ai-finish-begin-turn"
	NativeSourceEventStartMovePhase           NativeSourceEventKind    = "start-move-phase"
	NativeSourceEventStartNegotiations        NativeSourceEventKind    = "start-negotiations"
	NativeSourceEventFinishBuildPhase         NativeSourceEventKind    = "finish-build-phase"
	NativeSourceEventFinishBegin              NativeSourceEventKind    = "finish-begin"
	NativeSourceEventKillTile                 NativeSourceEventKind    = "kill-tile"
	NativeSourceEventNukeCity                 NativeSourceEventKind    = "nuke-city"
	NativeSourceEventKillTradeRoute           NativeSourceEventKind    = "kill-trade-route"
	NativeSourceEventKillPop                  NativeSourceEventKind    = "kill-pop"
	NativeSourceEventGrantAdvance             NativeSourceEventKind    = "grant-advance"
	NativeSourceCallbackKillPop               NativeSourceCallbackKind = "kill-pop"
	NativeSourceCallbackGrantAdvance          NativeSourceCallbackKind = "grant-advance"
	NativeSourceEventSendGood                 NativeSourceEventKind    = "send-good"
	NativeSourceEventBuyFront                 NativeSourceEventKind    = "buy-front"
	NativeSourceEventSellBuilding             NativeSourceEventKind    = "sell-building"
	NativeSourceEventMakePop                  NativeSourceEventKind    = "make-pop"
	NativeSourceEventOpenInitialCityInterface NativeSourceEventKind    = "open-initial-city-interface"
	NativeSourceEventCityInfluenceChanged     NativeSourceEventKind    = "city-influence-changed"
)

type NativeSourceCallbackKind string

const (
	NativeSourceCallbackWormholeTurn              NativeSourceCallbackKind = "wormhole-turn"
	NativeSourceCallbackPlayerPatience            NativeSourceCallbackKind = "player-patience"
	NativeSourceCallbackPeaceMovement             NativeSourceCallbackKind = "peace-movement"
	NativeSourceCallbackPollutionTurn             NativeSourceCallbackKind = "pollution-turn"
	NativeSourceCallbackSelectDiplomaticState     NativeSourceCallbackKind = "select-diplomatic-state"
	NativeSourceCallbackStrategicDefense          NativeSourceCallbackKind = "strategic-defense-level"
	NativeSourceCallbackStrategicExploration      NativeSourceCallbackKind = "strategic-exploration"
	NativeSourceCallbackStrategicExpansion        NativeSourceCallbackKind = "strategic-expansion"
	NativeSourceCallbackStrategicIsland           NativeSourceCallbackKind = "strategic-island"
	NativeSourceCallbackStrategicOpening          NativeSourceCallbackKind = "strategic-opening"
	NativeSourceCallbackStrategicNuclearStrike    NativeSourceCallbackKind = "strategic-nuclear-strike"
	NativeSourceCallbackStrategicNuclearReadiness NativeSourceCallbackKind = "strategic-nuclear-readiness"
	NativeSourceCallbackStrategicSiege            NativeSourceCallbackKind = "strategic-siege"
	NativeSourceCallbackStrategicBuildup          NativeSourceCallbackKind = "strategic-buildup"
	NativeSourceCallbackStrategicAttack           NativeSourceCallbackKind = "strategic-attack"
	NativeSourceCallbackStrategicInit             NativeSourceCallbackKind = "strategic-init"
	NativeSourceCallbackSelectStrategicState      NativeSourceCallbackKind = "select-strategic-state"
	NativeSourceCallbackDiplomatPreparePolicies   NativeSourceCallbackKind = "diplomat-prepare-policies"
	NativeSourceCallbackNukeCity                  NativeSourceCallbackKind = "nuke-city"
	NativeSourceCallbackKillTradeRoute            NativeSourceCallbackKind = "kill-trade-route"
	NativeSourceCallbackSendGood                  NativeSourceCallbackKind = "send-good"
	NativeSourceCallbackBuyFront                  NativeSourceCallbackKind = "buy-front"
	NativeSourceCallbackSellBuilding              NativeSourceCallbackKind = "sell-building"
	NativeSourceCallbackMakePop                   NativeSourceCallbackKind = "make-pop"
	NativeSourceCallbackOpenInitialCityInterface  NativeSourceCallbackKind = "open-initial-city-interface"
	NativeSourceCallbackCityInfluenceChanged      NativeSourceCallbackKind = "city-influence-changed"
	NativeSourceCallbackKillTile                  NativeSourceCallbackKind = "kill-tile"
	NativeSourceCallbackResetMovement             NativeSourceCallbackKind = "reset-all-movement"
	NativeSourceCallbackPlayerStrengths           NativeSourceCallbackKind = "player-strengths"
	NativeSourceCallbackPlayerBegin               NativeSourceCallbackKind = "player-begin"
	NativeSourceCallbackBeginAllCities            NativeSourceCallbackKind = "begin-all-cities"
	NativeSourceCallbackProcessSquadChanges       NativeSourceCallbackKind = "process-squad-changes"
	NativeSourceCallbackConsiderNuclearWar        NativeSourceCallbackKind = "consider-nuclear-war"
	NativeSourceCallbackBeginScheduler            NativeSourceCallbackKind = "begin-scheduler"
	NativeSourceCallbackDirectorReleaseScheduler  NativeSourceCallbackKind = "director-release-scheduler"
	NativeSourceCallbackAIFinishBegin             NativeSourceCallbackKind = "ai-finish-begin-turn"
	NativeSourceCallbackStartMovePhase            NativeSourceCallbackKind = "start-move-phase"
	NativeSourceCallbackStartNegotiations         NativeSourceCallbackKind = "start-negotiations"
	NativeSourceCallbackFinishBuildPhase          NativeSourceCallbackKind = "finish-build-phase"
	NativeSourceCallbackFinishBegin               NativeSourceCallbackKind = "finish-begin"
	NativeSourceCallbackBeginGovernment           NativeSourceCallbackKind = "begin-government"
	NativeSourceCallbackAttemptRevolt             NativeSourceCallbackKind = "attempt-revolt"
	NativeSourceCallbackDiplomaticMakeFriend      NativeSourceCallbackKind = "diplomatic-make-friend"
	NativeSourceCallbackDiplomaticProvokeWar      NativeSourceCallbackKind = "diplomatic-provoke-war"
	NativeSourceCallbackDiplomaticDefault         NativeSourceCallbackKind = "diplomatic-default"
	NativeSourceCallbackDiplomaticSelect          NativeSourceCallbackKind = NativeSourceCallbackSelectDiplomaticState
	NativeSourceCallbackBeginTurnExecute          NativeSourceCallbackKind = "begin-turn-execute"
	NativeSourceCallbackBeginArmy                 NativeSourceCallbackKind = "begin-army"
	NativeSourceCallbackCityBegin                 NativeSourceCallbackKind = "city-begin"
	NativeSourceCallbackBuildFront                NativeSourceCallbackKind = "build-front"
	NativeSourceCallbackSettle                    NativeSourceCallbackKind = "settle-primary"
	NativeSourceCallbackCreateCity                NativeSourceCallbackKind = "create-city-primary"
	NativeSourceCallbackCreateCityGoals           NativeSourceCallbackKind = "create-city-goals-post"
	NativeSourceCallbackKillFounder               NativeSourceCallbackKind = "kill-founding-unit-primary"
	NativeSourceCallbackCreateBuilding            NativeSourceCallbackKind = "create-building-primary"
	NativeSourceCallbackCreateBuildingGaia        NativeSourceCallbackKind = "create-building-gaia-post"
	NativeSourceCallbackCreateBuildingFeat        NativeSourceCallbackKind = "create-building-feat-post"
	NativeSourceCallbackCreateUnit                NativeSourceCallbackKind = "create-unit-primary"
	NativeSourceCallbackCityCreateUnit            NativeSourceCallbackKind = "city-create-unit-post"
	NativeSourceCallbackCreatedArmy               NativeSourceCallbackKind = "created-army-primary"
	NativeSourceCallbackCreatedArmyAI             NativeSourceCallbackKind = "created-army-ai-post"
	NativeSourceCallbackEntrenchOrder             NativeSourceCallbackKind = "entrench-order-primary"
	NativeSourceCallbackEntrenchUnit              NativeSourceCallbackKind = "entrench-unit-primary"
	NativeSourceCallbackZeroProduction            NativeSourceCallbackKind = "zero-production-primary"
	NativeSourceCallbackZeroProductionInterface   NativeSourceCallbackKind = "zero-production-interface-post"
	NativeSourceCallbackBeginUnit                 NativeSourceCallbackKind = "begin-unit"
	NativeSourceCallbackUnitVision                NativeSourceCallbackKind = "unit-begin-turn-vision"
	NativeSourceCallbackBeginEndGame              NativeSourceCallbackKind = "begin-endgame"
	NativeSourceCallbackBeginAgreements           NativeSourceCallbackKind = "begin-agreements"
	NativeSourceCallbackBeginImprovements         NativeSourceCallbackKind = "begin-improvements"
	NativeSourceCallbackCreateImprovement         NativeSourceCallbackKind = "create-improvement-primary"
	NativeSourceCallbackImprovementAddTurn        NativeSourceCallbackKind = "improvement-add-turn"
	NativeSourceCallbackImprovementComplete       NativeSourceCallbackKind = "improvement-complete"
	NativeSourceCallbackBeginSupport              NativeSourceCallbackKind = "begin-support"
	NativeSourceCallbackBeginProduction           NativeSourceCallbackKind = "begin-production"
	NativeSourceCallbackCityPreProduction         NativeSourceCallbackKind = "city-pre-production"
	NativeSourceCallbackGovernment                NativeSourceCallbackKind = "country-government"
	NativeSourceCallbackPublicWorks               NativeSourceCallbackKind = "country-public-works"
	NativeSourceCallbackScience                   NativeSourceCallbackKind = "country-science"
	NativeSourceCallbackResearch                  NativeSourceCallbackKind = "country-research"
	NativeSourceCallbackMapAnalysis               NativeSourceCallbackKind = "map-analysis"
	NativeSourceCallbackDiplomatAttributes        NativeSourceCallbackKind = "diplomat-update-attributes"
	NativeSourceCallbackDiplomatPiracy            NativeSourceCallbackKind = "diplomat-piracy"
	NativeSourceCallbackDiplomatRegard            NativeSourceCallbackKind = "diplomat-recompute-regard"
	NativeSourceCallbackNextStrategic             NativeSourceCallbackKind = "next-strategic-state"
	NativeSourceCallbackNextDiplomatic            NativeSourceCallbackKind = "next-diplomatic-state"
	NativeSourceCallbackDiplomatIncursion         NativeSourceCallbackKind = "diplomat-incursion"
	NativeSourceCallbackDiplomatAgreements        NativeSourceCallbackKind = "diplomat-persistent-agreements"
	NativeSourceCallbackDiplomatWorldUnion        NativeSourceCallbackKind = "diplomat-world-union"
	NativeSourceCallbackBeginRoads                NativeSourceCallbackKind = "begin-roads"
	NativeSourceCallbackBeginGaia                 NativeSourceCallbackKind = "begin-gaia"
	NativeSourceCallbackBeginReadiness            NativeSourceCallbackKind = "begin-readiness"
	NativeSourceCallbackBeginSliders              NativeSourceCallbackKind = "begin-sliders"
	NativeSourceCallbackSliderSearch              NativeSourceCallbackKind = "slider-search"
	NativeSourceCallbackBeginTrade                NativeSourceCallbackKind = "begin-trade"
	NativeSourceCallbackSettleTargets             NativeSourceCallbackKind = "settle-targets"
	NativeSourceCallbackExploreTargets            NativeSourceCallbackKind = "explore-targets"
	NativeSourceCallbackMiscTargets               NativeSourceCallbackKind = "misc-targets"
	NativeSourceCallbackBeginSales                NativeSourceCallbackKind = "source0-building-sales"
	NativeSourceCallbackMotivationFearPollution   NativeSourceCallbackKind = "motivation-fear-pollution"
	NativeSourceCallbackMotivationFearRank        NativeSourceCallbackKind = "motivation-fear-rank"
	NativeSourceCallbackMotivationPressAdvantage  NativeSourceCallbackKind = "motivation-press-advantage"
	NativeSourceCallbackMotivationEnlistFriends   NativeSourceCallbackKind = "motivation-enlist-friends"
	NativeSourceCallbackMotivationStopPiracy      NativeSourceCallbackKind = "motivation-stop-piracy"
	NativeSourceCallbackMotivationMakeFriend      NativeSourceCallbackKind = "motivation-make-friend"
	NativeSourceCallbackMotivationDesireGold      NativeSourceCallbackKind = "motivation-desire-gold"
	NativeSourceCallbackMotivationThreatenedCity  NativeSourceCallbackKind = "motivation-threatened-city"
	NativeSourceCallbackDiplomatMotivations       NativeSourceCallbackKind = "diplomat-compute-motivations"
	NativeSourceCallbackClearOrders               NativeSourceCallbackKind = "clear-orders-primary"
	NativeSourceCallbackSettleOrder               NativeSourceCallbackKind = "settle-order-primary"
	NativeSourceCallbackMatchResources            NativeSourceCallbackKind = "match-resources"
	NativeSourceCallbackPlayerEnd                 NativeSourceCallbackKind = "player-end"
	NativeSourceCallbackRemoveDeadPlayers         NativeSourceCallbackKind = "remove-dead-players"
	NativeSourceCallbackChooseNextPlayer          NativeSourceCallbackKind = "choose-next-player"
	NativeSourceCallbackStartNewYear              NativeSourceCallbackKind = "start-new-year"
	NativeSourceCallbackEnqueueBegin              NativeSourceCallbackKind = "enqueue-begin-turn"
	NativeSourceCallbackWorldBegin                NativeSourceCallbackKind = "world-pollution-begin"
)

type NativeSourcePause string

const (
	NativeSourcePauseAwaitCommand NativeSourcePause = "await-command"
	NativeSourcePauseAwaitOutcome NativeSourcePause = "await-outcome"
)

// Queue contains ONLY actual source events/arguments, not ordinary command
// payloads or a resolved-body archive. Current remains until its real handlers
// finish. Consumed counts completed events, NOT a maximum serial: AfterCurrent
// can execute a newer serial before an older queued event.
type NativeSourceEventFrontier struct {
	Combat   *NativeSourceCellCombat `json:"combat,omitempty"`
	Founding *NativeSourceFounding   `json:"founding,omitempty"`
	// Fresh disabled SLIC1 linking is distinct from SLIC2 event handlers. Empty
	// is unknown old history, never inferred or initialized by a reader.
	LegacyTriggerLinkVersion string              `json:"legacy_trigger_link_version,omitempty"`
	Version                  string              `json:"version"`
	NextSerial               uint64              `json:"next_serial"`
	TerminalCancelled        uint64              `json:"terminal_cancelled,omitempty"`
	Consumed                 uint64              `json:"consumed"`
	SelectedActor            string              `json:"selected_actor"`
	Current                  *NativeSourceEvent  `json:"current,omitempty"`
	Queue                    []NativeSourceEvent `json:"queue"`
	Pause                    NativeSourcePause   `json:"pause"`
}
type NativeSourceEvent struct {
	NegotiationIndex *uint32 `json:"negotiation_index,omitempty"`
	UnitSourceIndex  int     `json:"unit_source_index,omitempty"`
	// MakePop's optional original player: 0 means source -1 (free population),
	// 1..32 encode source slots 0..31. Never an account ID or a new combat slot.
	PopulationOriginRef int `json:"population_origin_ref,omitempty"`
	// Source CityInfluenceChanged carries old-size minus new-size. The AI
	// handler resolves the current city and does not use this integer argument.
	CitySizeDelta int `json:"city_size_delta,omitempty"`
	// Positive one-based source DB reference; zero/absent is UNKNOWN, never row0.
	BuildingSourceIndex int `json:"building_source_index,omitempty"`
	// CreateImprovement carries the tile in SubjectID, a source DB ordinal
	// (one-based on the wire), and the fixed source extraData=0.
	ImprovementSourceIndex  int                      `json:"improvement_source_index,omitempty"`
	TradeRemovalCause       NativeRouteRemovalCause  `json:"trade_removal_cause,omitempty"`
	TradeRouteID            string                   `json:"trade_route_id,omitempty"`
	TradeSourceCityID       string                   `json:"trade_source_city_id,omitempty"`
	TradeDestinationCityID  string                   `json:"trade_destination_city_id,omitempty"`
	TradeGoodID             string                   `json:"trade_good_id,omitempty"`
	InstigatorID            string                   `json:"instigator_id,omitempty"`
	SubjectID               string                   `json:"subject_id,omitempty"`
	TargetTileID            string                   `json:"target_tile_id,omitempty"`
	Kind                    NativeSourceEventKind    `json:"kind"`
	Serial                  uint64                   `json:"serial"`
	Actor                   string                   `json:"actor"`
	Turn                    int                      `json:"turn"`
	PlayerRound             int32                    `json:"player_round"`
	MatchCycle              int32                    `json:"match_cycle"`
	Callback                NativeSourceCallbackKind `json:"callback"`
	CallbackOrdinal         int                      `json:"callback_ordinal"`
	CallbackFrameGeneration uint64                   `json:"callback_frame_generation"`
}

// This is an owned reference, NEVER a constructor/permission seal. The getter
// derives it from a genuine active typed callback, not a three-stage frame.
type NativeSourceCallbackReference struct {
	SubjectID             string                   `json:"subject_id,omitempty"`
	Version               string                   `json:"version"`
	RulesHash             string                   `json:"rules_hash"`
	ProgramHash           string                   `json:"program_hash"`
	NativeIdentityHash    string                   `json:"native_identity_hash"`
	Actor                 string                   `json:"actor"`
	EventActor            string                   `json:"event_actor"`
	FrameTurn             int                      `json:"frame_turn"`
	PlayerRound           int32                    `json:"player_round"`
	FrameGeneration       uint64                   `json:"frame_generation"`
	FrameStage            NativeSourceStage        `json:"frame_stage"`
	EventSerial           uint64                   `json:"event_serial"`
	EventKind             NativeSourceEventKind    `json:"event_kind"`
	Callback              NativeSourceCallbackKind `json:"callback"`
	CallbackOrdinal       int                      `json:"callback_ordinal"`
	MatchCycle            int32                    `json:"match_cycle"`
	ParticipantInvocation uint64                   `json:"participant_invocation"`
}

func (p *NativeSourceEventFrontier) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceEventFrontier
	var next plain
	if len(raw) > 32<<20 {
		return fmt.Errorf("native source events exceed bound")
	}
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.LegacyTriggerLinkVersion != "" && next.LegacyTriggerLinkVersion != NativeLegacySlicLinkVersion {
		return fmt.Errorf("unknown native legacy SLIC link")
	}
	*p = NativeSourceEventFrontier(next)
	return nil
}
func (p *NativeSourceEvent) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceEvent
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceEvent(next)
	return nil
}

// Retained scheduler goals repeat their producer's scalar callback. Intern
// the decoded value, not its authority: live cursor checks still run. Limit
// both slot count and input size; hash collisions merely evict another row.
var callbackWireSeed = maphash.MakeSeed()
var callbackWireSlots [1024]atomic.Pointer[callbackWireEntry]

type callbackWireEntry struct {
	wire string
	ref  NativeSourceCallbackReference
}

func (p *NativeSourceCallbackReference) UnmarshalJSON(raw []byte) error {
	var slot *atomic.Pointer[callbackWireEntry]
	if len(raw) <= 1024 {
		slot = &callbackWireSlots[maphash.Bytes(callbackWireSeed, raw)%uint64(len(callbackWireSlots))]
		if entry := slot.Load(); entry != nil && entry.wire == string(raw) {
			*p = entry.ref
			return nil
		}
	}
	type plain NativeSourceCallbackReference
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceCallbackReference(next)
	if slot != nil {
		slot.Store(&callbackWireEntry{string(raw), *p})
	}
	return nil
}
func cloneNativeSourceEvents(p *NativeSourceEventFrontier) *NativeSourceEventFrontier {
	if p == nil {
		return nil
	}
	next := *p
	next.Founding = cloneNativeSourceFounding(p.Founding)
	next.Combat = cloneNativeSourceCellCombat(p.Combat)
	next.Queue = append([]NativeSourceEvent{}, p.Queue...)
	for i := range next.Queue {
		next.Queue[i].NegotiationIndex = copyMapValue(p.Queue[i].NegotiationIndex)
	}
	if p.Current != nil {
		current := *p.Current
		current.NegotiationIndex = copyMapValue(p.Current.NegotiationIndex)
		next.Current = &current
	}
	return &next
}
func nativeSourceCallbackOrdinal(event NativeSourceEventKind, callback NativeSourceCallbackKind, admitted ...*rules.RuntimeRules) (int, bool) {
	var kinds []NativeSourceCallbackKind
	switch event {
	case NativeSourceEventFearMotivation, NativeSourceEventDesireMotivation, NativeSourceEventReactionMotivation:
		kinds = nativeNegotiationCallbacks(event, admitted...)
	case NativeSourceEventBattle:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBattle}
	case NativeSourceEventStartCombat:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackStartCombat}
	case NativeSourceEventRunCombat:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackRunCombat}
	case NativeSourceEventCombatKill:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackCombatKill}
	case NativeSourceEventBattleAftermath:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBattleAftermathRegard, NativeSourceCallbackBattleAftermath}
	case NativeSourceEventVictoryMove:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackVictoryMove}
	case NativeSourceEventMoveOrder:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackMoveOrder}
	case NativeSourceEventMoveArmy:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackMoveArmy}
	case NativeSourceEventFinishMove:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackFinishMove}
	case NativeSourceEventMoveUnits:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackMoveUnits, NativeSourceCallbackCheckMoveOrders}
	case NativeSourceEventCombatMoveArmy:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackCombatMoveArmy}
	case NativeSourceEventCombatMoveUnits:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackCombatMoveUnits, NativeSourceCallbackCombatCheckOrders}
	case NativeSourceEventNextDiplomaticState:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackDiplomaticMakeFriend, NativeSourceCallbackDiplomaticProvokeWar, NativeSourceCallbackDiplomaticDefault, NativeSourceCallbackDiplomaticSelect}
	case NativeSourceEventNextStrategicState:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackStrategicDefense, NativeSourceCallbackStrategicExploration, NativeSourceCallbackStrategicExpansion, NativeSourceCallbackStrategicIsland, NativeSourceCallbackStrategicOpening, NativeSourceCallbackStrategicNuclearStrike, NativeSourceCallbackStrategicNuclearReadiness, NativeSourceCallbackStrategicSiege, NativeSourceCallbackStrategicBuildup, NativeSourceCallbackStrategicAttack, NativeSourceCallbackStrategicInit, NativeSourceCallbackSelectStrategicState}
	case NativeSourceEventKillTradeRoute:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackKillTradeRoute}
	case NativeSourceEventKillPop:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackKillPop}
	case NativeSourceEventGrantAdvance:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackGrantAdvance}
	case NativeSourceEventSendGood:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackSendGood}
	case NativeSourceEventBuyFront:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBuyFront}
	case NativeSourceEventSellBuilding:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackSellBuilding}
	case NativeSourceEventOpenInitialCityInterface:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackOpenInitialCityInterface}
	case NativeSourceEventMakePop:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackMakePop}
	case NativeSourceEventCityInfluenceChanged:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackCityInfluenceChanged}
	case NativeSourceEventWormholeTurn:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackWormholeTurn}
	case NativeSourceEventPlayerPatience:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackPlayerPatience}
	case NativeSourceEventPeaceMovement:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackPeaceMovement}
	case NativeSourceEventPollutionTurn:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackPollutionTurn}
	case NativeSourceEventNukeCity:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackNukeCity}
	case NativeSourceEventKillTile:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackKillTile}
	case NativeSourceEventResetMovement:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackResetMovement}
	case NativeSourceEventBeginAllCities:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBeginAllCities}
	case NativeSourceEventCityPreProduction:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackCityPreProduction}
	case NativeSourceEventAIFinishBegin:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackAIFinishBegin}
	case NativeSourceEventStartMovePhase:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackStartMovePhase}
	case NativeSourceEventStartNegotiations:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackStartNegotiations}
	case NativeSourceEventFinishBuildPhase:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackFinishBuildPhase}
	case NativeSourceEventFinishBegin:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackFinishBegin}
	case NativeSourceEventBeginGovernment:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBeginGovernment}
	case NativeSourceEventAttemptRevolt:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackAttemptRevolt}
	case NativeSourceEventBeginTurnExecute:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBeginTurnExecute}
	case NativeSourceEventBeginArmy:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBeginArmy}
	case NativeSourceEventCityBegin:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackCityBegin}
	case NativeSourceEventSettle:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackSettle}
	case NativeSourceEventCreateCity:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackCreateCity, NativeSourceCallbackCreateCityGoals}
	case NativeSourceEventKillFounder:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackKillFounder}
	case NativeSourceEventCreateBuilding:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackCreateBuilding, NativeSourceCallbackCreateBuildingGaia, NativeSourceCallbackCreateBuildingFeat}
	case NativeSourceEventCreateUnit:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackCreateUnit, NativeSourceCallbackCityCreateUnit}
	case NativeSourceEventCreatedArmy:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackCreatedArmy, NativeSourceCallbackCreatedArmyAI}
	case NativeSourceEventClearOrders:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackClearOrders}
	case NativeSourceEventSettleOrder:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackSettleOrder}
	case NativeSourceEventBombardOrder:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBombardOrder}
	case NativeSourceEventEntrenchOrder:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackEntrenchOrder}
	case NativeSourceEventEntrenchUnit:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackEntrenchUnit}
	case NativeSourceEventZeroProduction:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackZeroProduction, NativeSourceCallbackZeroProductionInterface}
	case NativeSourceEventBuildFront:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBuildFront}
	case NativeSourceEventBeginUnit:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBeginUnit}
	case NativeSourceEventUnitVision, NativeSourceEventCityVision:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackUnitVision}
	case NativeSourceEventBeginEndGame:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBeginEndGame}
	case NativeSourceEventBeginAgreements:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBeginAgreements}
	case NativeSourceEventBeginImprovements:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBeginImprovements}
	case NativeSourceEventCreateImprovement:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackCreateImprovement}
	case NativeSourceEventImprovementAddTurn:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackImprovementAddTurn}
	case NativeSourceEventImprovementComplete:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackImprovementComplete}
	case NativeSourceEventBeginSupport:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBeginSupport}
	case NativeSourceEventBeginProduction:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackBeginProduction}
	case NativeSourceEventBeginTurn:
		// Persisted identities are append-only, not execution-order authority.
		// The owned dispatcher supplies Strengths' actual inline position.
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackPlayerBegin, NativeSourceCallbackGovernment, NativeSourceCallbackPublicWorks, NativeSourceCallbackScience, NativeSourceCallbackResearch, NativeSourceCallbackMapAnalysis, NativeSourceCallbackDiplomatAttributes, NativeSourceCallbackDiplomatPiracy, NativeSourceCallbackDiplomatRegard, NativeSourceCallbackNextStrategic, NativeSourceCallbackNextDiplomatic, NativeSourceCallbackDiplomatIncursion, NativeSourceCallbackDiplomatAgreements, NativeSourceCallbackPlayerStrengths, NativeSourceCallbackDiplomatPreparePolicies, NativeSourceCallbackDiplomatWorldUnion, NativeSourceCallbackBeginRoads, NativeSourceCallbackBeginGaia, NativeSourceCallbackBeginReadiness, NativeSourceCallbackBeginSliders, NativeSourceCallbackSliderSearch, NativeSourceCallbackBeginTrade, NativeSourceCallbackSettleTargets, NativeSourceCallbackExploreTargets, NativeSourceCallbackMiscTargets, NativeSourceCallbackBeginSales}
	case NativeSourceEventEndTurn:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackPlayerEnd, NativeSourceCallbackRemoveDeadPlayers, NativeSourceCallbackChooseNextPlayer, NativeSourceCallbackStartNewYear, NativeSourceCallbackEnqueueBegin, NativeSourceCallbackWorldBegin}
	case NativeSourceEventProcessMatches:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackProcessSquadChanges, NativeSourceCallbackMatchResources}
	case NativeSourceEventComputeMotivations:
		// motivationevent.cpp: eight PRE registrations execute in reverse,
		// followed by the PRIMARY sort/StartNegotiations producer. None may
		// disappear merely because only the primary was previously declared.
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackMotivationFearPollution, NativeSourceCallbackMotivationFearRank, NativeSourceCallbackMotivationPressAdvantage, NativeSourceCallbackMotivationEnlistFriends, NativeSourceCallbackMotivationStopPiracy, NativeSourceCallbackMotivationMakeFriend, NativeSourceCallbackMotivationDesireGold, NativeSourceCallbackMotivationThreatenedCity, NativeSourceCallbackDiplomatMotivations}
	case NativeSourceEventBeginScheduler:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackConsiderNuclearWar, NativeSourceCallbackBeginScheduler, NativeSourceCallbackDirectorReleaseScheduler}
	case NativeSourceEventProposalReady, NativeSourceEventProposalShown, NativeSourceEventToggleInitiative, NativeSourceEventContinueDiplomacy:
		kinds = []NativeSourceCallbackKind{NativeSourceCallbackKind(event)}
	case NativeSourceEventProposalRejected:
		kinds = nativeSourceRejectCallbacks[:]
	default:
		return 0, false
	}
	for n, kind := range kinds {
		if kind == callback {
			return n, true
		}
	}
	return 0, false
}
func validateNativeSourceEvents(state State, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeSourceEvents()
}

func (read *participantValidationRead) validateNativeSourceEvents() error {
	state, runtime := *read.state, read.runtime
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return nil
	}
	p := state.NativeSourceTurn.Events
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p.Version != rules.NativeSourceEventsVersion || p.Queue == nil || p.NextSerial < 2 || len(p.Queue) > MaxNativeSourceEvents {
		return fmt.Errorf("invalid native source event frontier")
	}
	if p.LegacyTriggerLinkVersion != "" && p.LegacyTriggerLinkVersion != NativeLegacySlicLinkVersion {
		return fmt.Errorf("unknown native legacy SLIC link")
	}
	if err := validateNativeSourceCellCombat(state, runtime); err != nil {
		return err
	}
	if err := read.validateNativeSourceFounding(); err != nil {
		return err
	}
	switch p.Pause {
	case "", NativeSourcePauseAwaitCommand, NativeSourcePauseAwaitOutcome:
	default:
		return fmt.Errorf("unknown native source pause")
	}
	if _, known := playerByIDValue(state, p.SelectedActor); !known {
		return ErrNativeSourceFrameUnavailable
	}
	outstanding := uint64(len(p.Queue))
	if p.Current != nil {
		outstanding++
	} else if p.Pause != "" {
		return fmt.Errorf("source pause without current event")
	}
	if p.TerminalCancelled != 0 {
		if !state.Terminal.Ended || (state.Terminal.Reason != nativeWorldUnionVictory && state.Terminal.Reason != "owner_ended") || outstanding != 0 {
			return ErrNativeSourceFrameUnavailable
		}
		outstanding = p.TerminalCancelled
	}
	if p.Consumed > math.MaxUint64-outstanding || p.NextSerial-1 != p.Consumed+outstanding {
		return fmt.Errorf("source event frontier lost/duplicated events")
	}
	seen := map[uint64]bool{}
	check := func(event NativeSourceEvent, current bool) error {
		if event.Serial == 0 || event.Serial >= p.NextSerial || seen[event.Serial] || event.Turn < 1 || (event.Turn > state.Phase.Turn && !nativeSourcePendingWrapBegin(state, event)) || event.PlayerRound < 0 || event.MatchCycle < 0 || event.MatchCycle >= 8 {
			return fmt.Errorf("invalid native source event identity/clock")
		}
		seen[event.Serial] = true
		if _, known := playerByIDValue(state, event.Actor); !known {
			return ErrNativeSourceFrameUnavailable
		}
		if event.Kind != NativeSourceEventCreateImprovement && event.ImprovementSourceIndex != 0 {
			return fmt.Errorf("improvement type on unrelated source event")
		}
		switch event.Kind {
		case NativeSourceEventKillPop:
			if err := validateNativeStarvationEvent(state, event); err != nil {
				return err
			}
		case NativeSourceEventGrantAdvance:
			if err := validateNativeScienceGrant(state, event, runtime); err != nil {
				return err
			}
		case NativeSourceEventCreateImprovement:
			if err := validateNativeSourceCreateImprovement(state, event, runtime); err != nil {
				return err
			}
		case NativeSourceEventImprovementAddTurn, NativeSourceEventImprovementComplete:
			if !physicalBodyToken(event.SubjectID) || event.Actor != p.SelectedActor || event.Turn != state.Phase.Turn {
				return ErrNativeSourceFrameUnavailable
			}
			if !current {
				if _, err := sourceImprovementForEvent(&state, event, runtime); err != nil {
					return err
				}
			}
		case NativeSourceEventBombardOrder:
			if !physicalBodyToken(event.SubjectID) || !physicalBodyToken(event.TargetTileID) || event.Actor != p.SelectedActor || event.Turn != state.Phase.Turn {
				return ErrNativeSourceFrameUnavailable
			}
			if _, known := tileByID(state, event.TargetTileID); !known {
				return ErrNativeSourceFrameUnavailable
			}
		case NativeSourceEventProposalReady, NativeSourceEventProposalShown, NativeSourceEventToggleInitiative, NativeSourceEventProposalRejected, NativeSourceEventContinueDiplomacy:
			if err := validateNativeProposalLifecycleEvent(state, event); err != nil {
				return err
			}
		case NativeSourceEventFearMotivation, NativeSourceEventDesireMotivation, NativeSourceEventReactionMotivation, NativeSourceEventBattle, NativeSourceEventStartCombat, NativeSourceEventRunCombat, NativeSourceEventCombatKill, NativeSourceEventBattleAftermath, NativeSourceEventVictoryMove, NativeSourceEventCombatMoveArmy, NativeSourceEventCombatMoveUnits, NativeSourceEventMoveOrder, NativeSourceEventMoveArmy, NativeSourceEventFinishMove, NativeSourceEventMoveUnits, NativeSourceEventClearOrders, NativeSourceEventSettleOrder, NativeSourceEventSettle, NativeSourceEventCreateCity, NativeSourceEventKillFounder, NativeSourceEventEntrenchOrder, NativeSourceEventEntrenchUnit, NativeSourceEventCreateBuilding, NativeSourceEventCreateUnit, NativeSourceEventCreatedArmy, NativeSourceEventZeroProduction, NativeSourceEventCityInfluenceChanged, NativeSourceEventMakePop, NativeSourceEventOpenInitialCityInterface, NativeSourceEventBuyFront, NativeSourceEventSellBuilding, NativeSourceEventKillTradeRoute, NativeSourceEventSendGood, NativeSourceEventNextDiplomaticState, NativeSourceEventNextStrategicState, NativeSourceEventNukeCity, NativeSourceEventKillTile, NativeSourceEventBeginTurn, NativeSourceEventEndTurn, NativeSourceEventComputeMotivations, NativeSourceEventBeginScheduler, NativeSourceEventProcessMatches,
			NativeSourceEventWormholeTurn, NativeSourceEventPlayerPatience, NativeSourceEventPeaceMovement, NativeSourceEventPollutionTurn, NativeSourceEventBeginAllCities, NativeSourceEventCityPreProduction, NativeSourceEventBeginProduction, NativeSourceEventCityBegin, NativeSourceEventBuildFront, NativeSourceEventBeginSupport, NativeSourceEventBeginImprovements, NativeSourceEventUnitVision, NativeSourceEventCityVision, NativeSourceEventBeginAgreements, NativeSourceEventResetMovement, NativeSourceEventAttemptRevolt, NativeSourceEventBeginEndGame, NativeSourceEventBeginUnit, NativeSourceEventBeginArmy, NativeSourceEventBeginTurnExecute, NativeSourceEventBeginGovernment, NativeSourceEventFinishBegin, NativeSourceEventFinishBuildPhase, NativeSourceEventStartNegotiations, NativeSourceEventStartMovePhase, NativeSourceEventAIFinishBegin:
		default:
			return fmt.Errorf("unknown source event kind")
		}
		if event.TargetTileID != "" && event.Kind != NativeSourceEventBombardOrder {
			return ErrNativeSourceFrameUnavailable
		}
		if nativeNegotiationEvent(event.Kind) || nativeProposalLifecycleEvent(event.Kind) {
			peer, known := playerByIDValue(state, event.SubjectID)
			if event.NegotiationIndex == nil || *event.NegotiationIndex > 10 || !known || peer.NativeIndex == nil || *peer.NativeIndex <= 0 || peer.ID == event.Actor {
				return fmt.Errorf("invalid negotiation peer/iterator argument")
			}
		} else if event.NegotiationIndex != nil {
			return fmt.Errorf("negotiation iterator on unrelated event")
		}
		switch event.Kind {
		case NativeSourceEventKillTradeRoute:
			if event.TradeRemovalCause != NativeRouteRemovedSender && event.TradeRemovalCause != NativeRouteRemovedRetarget {
				return fmt.Errorf("unsupported source trade cancellation cause")
			}
			if _, err := nativeRouteIdentitySequence(event.TradeRouteID); err != nil {
				return err
			}
			if event.TradeSourceCityID != "" || event.TradeDestinationCityID != "" || event.TradeGoodID != "" || event.SubjectID != "" {
				return fmt.Errorf("unrelated argument on source KillTradeRoute")
			}
		case NativeSourceEventSendGood:
			if !physicalBodyToken(event.TradeSourceCityID) || !physicalBodyToken(event.TradeDestinationCityID) || event.TradeSourceCityID == event.TradeDestinationCityID || !physicalBodyToken(event.TradeGoodID) || event.TradeRouteID != "" || event.SubjectID != "" || event.TradeRemovalCause != "" {
				return fmt.Errorf("invalid source SendGood arguments")
			}
		default:
			if event.TradeRemovalCause != "" || event.TradeRouteID != "" || event.TradeSourceCityID != "" || event.TradeDestinationCityID != "" || event.TradeGoodID != "" {
				return fmt.Errorf("trade arguments on unrelated source event")
			}
		}
		if event.Kind == NativeSourceEventCreateUnit {
			if event.UnitSourceIndex < 1 || !physicalBodyToken(event.SubjectID) {
				return fmt.Errorf("invalid source CreateUnit arguments")
			}
		} else if event.UnitSourceIndex != 0 {
			return fmt.Errorf("unit type on unrelated source event")
		}
		if (event.Kind == NativeSourceEventClearOrders || event.Kind == NativeSourceEventSettleOrder || event.Kind == NativeSourceEventEntrenchOrder || event.Kind == NativeSourceEventEntrenchUnit || event.Kind == NativeSourceEventZeroProduction || event.Kind == NativeSourceEventCreatedArmy) && !physicalBodyToken(event.SubjectID) {
			return ErrNativeSourceFrameUnavailable
		}
		if event.Kind == NativeSourceEventCityInfluenceChanged {
			if !validNativeCellObjectID(event.SubjectID) || event.CitySizeDelta < math.MinInt32 || event.CitySizeDelta > math.MaxInt32 {
				return fmt.Errorf("invalid source CityInfluenceChanged city/delta arguments")
			}
		} else if event.CitySizeDelta != 0 {
			return fmt.Errorf("city-size argument on unrelated source event")
		}
		if event.Kind == NativeSourceEventMakePop {
			if !validNativeCellObjectID(event.SubjectID) || event.PopulationOriginRef < 0 || event.PopulationOriginRef > rules.OriginalMaxPlayers {
				return fmt.Errorf("invalid source MakePop city/original-player arguments")
			}
		} else if event.PopulationOriginRef != 0 {
			return fmt.Errorf("population argument on unrelated source event")
		}
		if event.Kind == NativeSourceEventSellBuilding || event.Kind == NativeSourceEventCreateBuilding {
			if !nativePipeline(runtime) || !physicalBodyToken(event.SubjectID) || event.BuildingSourceIndex < 1 || event.BuildingSourceIndex > 64 || event.BuildingSourceIndex > len(runtime.NativeEconomy.Buildings) {
				return fmt.Errorf("source SellBuilding lacks pinned city/building arguments")
			}
		} else if event.BuildingSourceIndex != 0 {
			return fmt.Errorf("building argument on unrelated source event")
		}
		if event.Kind == NativeSourceEventNukeCity {
			if !validNativeCellObjectID(event.SubjectID) || event.InstigatorID == "" {
				return fmt.Errorf("NukeCity lacks source city/nuker arguments")
			}
			if _, known := playerByIDValue(state, event.InstigatorID); !known {
				return ErrNativeSourceFrameUnavailable
			}
		} else if event.InstigatorID != "" {
			return fmt.Errorf("unrelated source event has nuclear argument")
		}
		if event.Kind == NativeSourceEventKillTile {
			if !validNativeCellObjectID(event.SubjectID) {
				return fmt.Errorf("source KillTile lacks actual subject")
			}
			if _, known := tileByID(state, event.SubjectID); !known {
				return fmt.Errorf("source KillTile subject is absent")
			}
		}
		if event.Kind == NativeSourceEventNextDiplomaticState {
			peer, known := playerByIDValue(state, event.SubjectID)
			if !known || peer.NativeIndex == nil || *peer.NativeIndex <= 0 || event.SubjectID == event.Actor {
				return fmt.Errorf("source diplomatic selector lacks actual foreign normal slot")
			}
		}
		if (event.Kind == NativeSourceEventCityBegin || event.Kind == NativeSourceEventBuildFront || event.Kind == NativeSourceEventBuyFront || event.Kind == NativeSourceEventOpenInitialCityInterface) && !physicalBodyToken(event.SubjectID) {
			return fmt.Errorf("source city event lacks actual subject")
		}
		if (event.Kind == NativeSourceEventBeginTurnExecute || event.Kind == NativeSourceEventFinishMove) && !physicalBodyToken(event.SubjectID) {
			return fmt.Errorf("source army event lacks actual army argument")
		}
		if (event.Kind == NativeSourceEventWormholeTurn || event.Kind == NativeSourceEventPlayerPatience || event.Kind == NativeSourceEventPeaceMovement || event.Kind == NativeSourceEventPollutionTurn || event.Kind == NativeSourceEventBeginAllCities) && event.SubjectID != "" {
			return fmt.Errorf("source player event has unrelated subject")
		}
		if event.Kind == NativeSourceEventNextStrategicState && event.SubjectID != "" {
			return fmt.Errorf("source strategic selector has foreign subject")
		}
		if event.Kind == NativeSourceEventResetMovement && event.SubjectID != "" {
			return fmt.Errorf("source ResetAllMovement has foreign subject")
		}
		if event.Kind != NativeSourceEventProcessMatches && event.MatchCycle != 0 {
			return fmt.Errorf("source cycle on unrelated event")
		}
		if !current || event.Callback == "" {
			if event.Callback != "" || event.CallbackOrdinal != 0 || event.CallbackFrameGeneration != 0 {
				return fmt.Errorf("queued source event borrowed callback authority")
			}
			return nil
		}
		ordinal, known := nativeSourceCallbackOrdinal(event.Kind, event.Callback, runtime)
		if !known || ordinal != event.CallbackOrdinal || event.CallbackFrameGeneration == 0 || event.CallbackFrameGeneration > state.NativeSourceTurn.Generation {
			return fmt.Errorf("source callback does not match actual event")
		}
		return nil
	}
	if p.Current != nil {
		if err := check(*p.Current, true); err != nil {
			return err
		}
	}
	for _, event := range p.Queue {
		if err := check(event, false); err != nil {
			return err
		}
	}
	return nil
}

// Genuine first source enqueue. It does not run Player.BeginTurn, manufacture
// an active callback, drain city events, or admit scheduler/DIP work.
func InitializeNativeSourceEvents(state *State) error {
	if state == nil || state.NativeSourcePreflight || state.NativeSourceTurn == nil || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || state.AIObservationTrace != nil {
		return ErrNativeSourceFrameUnavailable
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return ErrNativeSourceFrameUnavailable
	}
	prior := state.NativeSourceTurn.Events
	if prior == nil {
		if state.NativeSourceTurn.Generation != 1 || state.NativeSourceTurn.Stage != NativeSourceStagePlayerBegin {
			return ErrNativeSourceFrameUnavailable
		}
	} else {
		// Already executed pre-Begin constructor children are retained, not
		// discarded/relabelled as a new queue. No active/old frontier is repaired.
		if state.NativeSourceTurn.Stage != NativeSourceStageDispatch || prior.Current != nil || prior.Pause != "" || len(prior.Queue) != 0 || prior.Consumed < 3 || prior.NextSerial != prior.Consumed+1 || prior.NextSerial == math.MaxUint64 || prior.LegacyTriggerLinkVersion != NativeLegacySlicLinkVersion {
			return ErrNativeSourceFrameUnavailable
		}
		if err := validateNativeSourceEvents(*state, runtime); err != nil {
			return err
		}
	}
	for _, player := range state.Players {
		cursor, err := nativeParticipantCursorFor(*state, player.ID, runtime)
		if err != nil || cursor == nil || cursor.SourceRound == nil || *cursor.SourceRound != 0 {
			return ErrNativeSourceFrameUnavailable
		}
		if err := physicalBirthAtCurrent(*state, player.ID); err != nil {
			return err
		}
	}
	actor := state.NativeSourceTurn.Actor
	if prior != nil {
		// Initial city constructors can execute for a later owner's slot. This
		// enqueue selects the real first participant, never that last event actor.
		firstIndex := rules.OriginalMaxPlayers
		for _, player := range state.Players {
			if player.NativeIndex != nil && *player.NativeIndex > 0 && *player.NativeIndex < firstIndex {
				actor = player.ID
				firstIndex = *player.NativeIndex
			}
		}
	}
	frontier := &NativeSourceEventFrontier{LegacyTriggerLinkVersion: NativeLegacySlicLinkVersion, Version: rules.NativeSourceEventsVersion, NextSerial: 2, SelectedActor: actor, Queue: []NativeSourceEvent{{Kind: NativeSourceEventBeginTurn, Serial: 1, Actor: actor, Turn: 1, PlayerRound: 1}}}
	if prior != nil {
		frontier = cloneNativeSourceEvents(prior)
		frontier.SelectedActor = actor
		frontier.Queue = append(frontier.Queue, NativeSourceEvent{Kind: NativeSourceEventBeginTurn, Serial: frontier.NextSerial, Actor: actor, Turn: 1, PlayerRound: 1})
		frontier.NextSerial++
	}
	next := *state
	header := *state.NativeSourceTurn
	header.Events = frontier
	header.Actor = actor
	next.NativeSourceTurn = &header
	if err := validateNativeSourceEvents(next, runtime); err != nil {
		return err
	}
	state.NativeSourceTurn = &header
	return nil
}

// CurrentNativeSourceCallbackReference validates the source turn and binds the
// requested actor and callback. Comparing its result immediately with itself
// repeats that admission. Revalidate references received from callers, across
// an owned copy, or after code that can change the input world.
func CurrentNativeSourceCallbackReference(state State, actor string, required NativeSourceCallbackKind) (NativeSourceCallbackReference, error) {
	ref, _, err := currentSourceReferenceAndRules(state, actor, required)
	return ref, err
}

// Returns the pinned rules actually used for this synchronous full admission.
func currentSourceReferenceAndRules(state State, actor string, required NativeSourceCallbackKind) (NativeSourceCallbackReference, *rules.RuntimeRules, error) {
	return sourceReferenceAndRules(state, actor, required, false)
}

func sourceReferenceAndRules(state State, actor string, required NativeSourceCallbackKind, closed bool) (NativeSourceCallbackReference, *rules.RuntimeRules, error) {
	var zero NativeSourceCallbackReference
	if state.NativeSourcePreflight || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return zero, nil, ErrNativeSourceFrameUnavailable
	}
	runtime, err := readOnlyRuntimeForState(state)
	if err != nil {
		return zero, nil, err
	}
	read := participantValidationRead{state: &state, runtime: runtime}
	if err := read.validateNativeSourceTurnForClosedDispatch(closed); err != nil {
		return zero, nil, err
	}
	ref, err := read.callbackReferenceForValidatedTurn(actor, required)
	return ref, runtime, err
}

// Mechanical binding after complete turn validation, with no intervening writes.
func callbackReferenceForValidatedTurn(state State, actor string, required NativeSourceCallbackKind, runtime *rules.RuntimeRules) (NativeSourceCallbackReference, error) {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.callbackReferenceForValidatedTurn(actor, required)
}

func (read *participantValidationRead) callbackReferenceForValidatedTurn(actor string, required NativeSourceCallbackKind) (NativeSourceCallbackReference, error) {
	state, runtime := *read.state, read.runtime
	var zero NativeSourceCallbackReference
	p := state.NativeSourceTurn.Events
	current := p.Current
	if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || current == nil || required == "" || current.Callback != required || p.SelectedActor != actor || p.Pause == NativeSourcePauseAwaitOutcome || state.NativeSourceTurn.Stage != NativeSourceStageCallback || state.NativeSourceTurn.Actor != actor || state.NativeSourceTurn.Generation != current.CallbackFrameGeneration {
		return zero, ErrNativeSourceFrameUnavailable
	}
	frontier, present, err := read.frontier(actor)
	if err != nil || !present || !frontier.hasRound {
		return zero, ErrNativeSourceFrameUnavailable
	}
	program, err := read.verifiedProgram()
	if err != nil {
		return zero, err
	}
	subject := ""
	if nativeNegotiationEvent(current.Kind) || nativeProposalLifecycleEvent(current.Kind) || nativeCombatCallback(current.Kind) != "" || current.Kind == NativeSourceEventMoveOrder || current.Kind == NativeSourceEventMoveArmy || current.Kind == NativeSourceEventFinishMove || current.Kind == NativeSourceEventMoveUnits || current.Kind == NativeSourceEventClearOrders || current.Kind == NativeSourceEventSettleOrder || current.Kind == NativeSourceEventBombardOrder || current.Kind == NativeSourceEventNextDiplomaticState || current.Kind == NativeSourceEventBuyFront || current.Kind == NativeSourceEventCreateCity || current.Kind == NativeSourceEventKillFounder || current.Kind == NativeSourceEventCreateImprovement || current.Kind == NativeSourceEventImprovementAddTurn || current.Kind == NativeSourceEventImprovementComplete {
		subject = current.SubjectID
	}
	return NativeSourceCallbackReference{SubjectID: subject, Version: rules.NativeSourceEventsVersion, RulesHash: state.Rules.ContentHash, ProgramHash: program.ContentHash(), NativeIdentityHash: frontier.identity, Actor: actor, EventActor: current.Actor, FrameTurn: state.Phase.Turn, PlayerRound: frontier.round, FrameGeneration: current.CallbackFrameGeneration, FrameStage: NativeSourceStageCallback, EventSerial: current.Serial, EventKind: current.Kind, Callback: current.Callback, CallbackOrdinal: current.CallbackOrdinal, MatchCycle: current.MatchCycle, ParticipantInvocation: frontier.invocation}, nil
}

// Short-lived witness for mechanical readers on the current call stack. Never
// store this on a session/request or use it after a write, context call, or
// policy factory. Only the reference (data, not authority) may escape.
type nativeSourceCallbackScope struct {
	state *State
	ref   NativeSourceCallbackReference
}

func openNativeSourceCallbackScope(state *State, actor string, kind NativeSourceCallbackKind) (nativeSourceCallbackScope, error) {
	ref, err := CurrentNativeSourceCallbackReference(*state, actor, kind)
	if err != nil {
		return nativeSourceCallbackScope{}, err
	}
	return nativeSourceCallbackScope{state: state, ref: ref}, nil
}

func ValidateNativeSourceCallbackReference(state State, ref NativeSourceCallbackReference, required NativeSourceCallbackKind, actor string) error {
	actual, err := CurrentNativeSourceCallbackReference(state, actor, required)
	if err != nil {
		return err
	}
	if ref != actual {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

// No public constructor/setter. This clock is an actual active callback's
// selected player round, not Phase.Turn or a supplied timestamp/hash.
type NativeSourceClock struct{ reference NativeSourceCallbackReference }

func (c NativeSourceClock) LogicalTurn() int                   { return c.reference.FrameTurn }
func (c NativeSourceClock) PlayerRound() int32                 { return c.reference.PlayerRound }
func (c NativeSourceClock) Actor() string                      { return c.reference.Actor }
func (c NativeSourceClock) Callback() NativeSourceCallbackKind { return c.reference.Callback }
func CurrentNativeSourceClock(state State) (NativeSourceClock, error) {
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.NativeSourceTurn.Events.Current == nil {
		return NativeSourceClock{}, ErrNativeSourceFrameUnavailable
	}
	p := state.NativeSourceTurn.Events
	ref, err := CurrentNativeSourceCallbackReference(state, p.SelectedActor, p.Current.Callback)
	if err != nil {
		return NativeSourceClock{}, err
	}
	return NativeSourceClock{reference: ref}, nil
}
func ValidateNativeSourceClock(state State, clock NativeSourceClock, required NativeSourceCallbackKind, actor string) error {
	return ValidateNativeSourceCallbackReference(state, clock.reference, required, actor)
}
