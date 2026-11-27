package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeObserverStrategyVersion = "ctp2-source-observed-strategy-estimate-v1"

type NativeObservedAnalysisValues struct {
	Threat          int64 `json:"threat"`
	Power           int64 `json:"power"`
	EnemyValue      int64 `json:"enemy_value"`
	AlliedValue     int64 `json:"allied_value"`
	ValueIncomplete bool  `json:"value_incomplete"`
	Estimated       bool  `json:"estimated"`
}
type NativeObservedAnalysisCell struct {
	TileID string                       `json:"tile_id"`
	X      int                          `json:"x"`
	Y      int                          `json:"y"`
	Values NativeObservedAnalysisValues `json:"values"`
}

type NativeObservedDiplomaticRisk struct {
	PlayerID  string `json:"player_id"`
	Percent   *int64 `json:"percent,omitempty"`
	Estimated bool   `json:"estimated"`
}

func (p *NativeObservedDiplomaticRisk) UnmarshalJSON(raw []byte) error {
	type plain NativeObservedDiplomaticRisk
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeObservedDiplomaticRisk(next)
	return nil
}

type NativeObservedActorTotals struct {
	// Public type costs of actually observed forces only. Nil is an older or
	// unavailable producer, not zero. This is never complete foreign strength.
	UnitCostLowerBound *int64 `json:"unit_cost_lower_bound,omitempty"`
	// Public detected weapon types, never a complete foreign arsenal.
	ObservedNuclearWeapons *int64 `json:"observed_nuclear_weapons,omitempty"`
	PlayerID               string `json:"player_id"`
	Threat                 int64  `json:"threat"`
	Value                  int64  `json:"value"`
	ValueIncomplete        bool   `json:"value_incomplete"`
	Estimated              bool   `json:"estimated"`
}

func (p *NativeObservedActorTotals) UnmarshalJSON(raw []byte) error {
	type plain NativeObservedActorTotals
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeObservedActorTotals(next)
	return nil
}

// This is ONE canonical participant's produced observer analysis, not a second
// private strategic brain or an actual hidden-world maximum certificate.
type NativeParticipantMapAnalysis struct {
	OwnCityRanks []NativeObservedCityRank `json:"own_city_ranks,omitempty"`
	// Produced only by the actual Map callback over a single OWN city.
	// Proves zero own ranges, not absolute economics or hidden global ranges.
	// AI-001 excludes the source's hidden-global rank fallback.
	SingletonRankCityID          string                         `json:"singleton_rank_city_id,omitempty"`
	PeerRisks                    []NativeObservedDiplomaticRisk `json:"peer_risks,omitempty"`
	PeerTotals                   []NativeObservedActorTotals    `json:"peer_totals,omitempty"`
	Version                      string                         `json:"version"`
	Callback                     NativeSourceCallbackReference  `json:"callback"`
	Incomplete                   bool                           `json:"incomplete"`
	ActualMaximumKnown           bool                           `json:"actual_maximum_known"`
	ObservedThreatEstimate       int64                          `json:"observed_threat_estimate"`
	Maxima                       NativeObservedAnalysisValues   `json:"maxima"`
	Cells                        []NativeObservedAnalysisCell   `json:"cells"`
	WarCount                     *int64                         `json:"war_count,omitempty"`
	OwnNuclearWeapons            *int64                         `json:"own_nuclear_weapons,omitempty"`
	OwnPiracyLoss                *int64                         `json:"own_piracy_loss,omitempty"`
	OwnCityCount                 *int64                         `json:"own_city_count,omitempty"`
	OwnPopulation                *int64                         `json:"own_population,omitempty"`
	AverageSettledContinentSize  *int64                         `json:"average_settled_continent_size,omitempty"`
	ObservedSettledContinentSize *int64                         `json:"observed_settled_continent_size,omitempty"`
	Missing                      []string                       `json:"missing"`
}

func (p *NativeParticipantMapAnalysis) UnmarshalJSON(raw []byte) error {
	type plain NativeParticipantMapAnalysis
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeParticipantMapAnalysis(next)
	return nil
}
func (p *NativeObservedAnalysisCell) UnmarshalJSON(raw []byte) error {
	type plain NativeObservedAnalysisCell
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeObservedAnalysisCell(next)
	return nil
}
func (p *NativeObservedAnalysisValues) UnmarshalJSON(raw []byte) error {
	type plain NativeObservedAnalysisValues
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeObservedAnalysisValues(next)
	return nil
}
func cloneNativeParticipantMap(p *NativeParticipantMapAnalysis) *NativeParticipantMapAnalysis {
	if p == nil {
		return nil
	}
	next := *p
	next.OwnCityRanks = append([]NativeObservedCityRank(nil), p.OwnCityRanks...)
	next.PeerRisks = append([]NativeObservedDiplomaticRisk(nil), p.PeerRisks...)
	for n := range next.PeerRisks {
		next.PeerRisks[n].Percent = copyMapValue(next.PeerRisks[n].Percent)
	}
	next.PeerTotals = append([]NativeObservedActorTotals(nil), p.PeerTotals...)
	for i := range next.PeerTotals {
		next.PeerTotals[i].UnitCostLowerBound = copyMapValue(next.PeerTotals[i].UnitCostLowerBound)
		next.PeerTotals[i].ObservedNuclearWeapons = copyMapValue(next.PeerTotals[i].ObservedNuclearWeapons)
	}
	next.Cells = append([]NativeObservedAnalysisCell{}, p.Cells...)
	next.Missing = append([]string{}, p.Missing...)
	for _, pair := range []struct {
		from *int64
		to   **int64
	}{{p.WarCount, &next.WarCount}, {p.OwnNuclearWeapons, &next.OwnNuclearWeapons}, {p.OwnPiracyLoss, &next.OwnPiracyLoss}, {p.OwnCityCount, &next.OwnCityCount}, {p.OwnPopulation, &next.OwnPopulation}, {p.AverageSettledContinentSize, &next.AverageSettledContinentSize}, {p.ObservedSettledContinentSize, &next.ObservedSettledContinentSize}} {
		if pair.from != nil {
			v := *pair.from
			*pair.to = &v
		}
	}
	return &next
}
func validateNativeParticipantMap(state State, cursor *NativeParticipantCursor) error {
	if cursor.MapAnalysis == nil {
		return nil
	}
	runtime, err := readOnlyRuntimeForState(state)
	if err != nil {
		return err
	}
	return validateNativeParticipantMapWithRuntime(state, cursor, runtime)
}

func validateNativeParticipantMapWithRuntime(state State, cursor *NativeParticipantCursor, runtime *rules.RuntimeRules) error {
	return validateNativeParticipantMapWithCatalog(state, cursor, validationCatalogForRuntime(runtime))
}

func validateNativeParticipantMapWithCatalog(state State, cursor *NativeParticipantCursor, catalog nativeValidationCatalog) error {
	p := cursor.MapAnalysis
	if p == nil {
		return nil
	}
	if err := p.validateObservedCityRanks(); err != nil {
		return err
	}
	if p.SingletonRankCityID != "" && (!physicalBodyToken(p.SingletonRankCityID) || p.OwnCityCount == nil || *p.OwnCityCount != 1) {
		return ErrNativeSourceFrameUnavailable
	}
	if catalog.verified == nil && catalog.controller == nil {
		return ErrNativeSourceFrameUnavailable
	}
	ref := p.Callback
	program, err := catalog.program()
	if err != nil {
		return err
	}
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	if !known || ref.CallbackOrdinal != ordinal || ref.EventKind != NativeSourceEventBeginTurn || ref.EventActor != ref.Actor || ref.ProgramHash != program.ContentHash() || ref.EventSerial == 0 || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation || ref.FrameStage != NativeSourceStageCallback || ref.FrameGeneration == 0 || ref.PlayerRound < 1 {
		return fmt.Errorf("observer analysis source entry rebound")
	}
	if p.Version != NativeObserverStrategyVersion || p.Cells == nil || p.Missing == nil || len(p.Cells) > MaxAIPhysicalBodyUnits || len(p.Missing) > 128 || p.ActualMaximumKnown || !p.Incomplete || p.ObservedThreatEstimate < 0 || ref.Callback != NativeSourceCallbackMapAnalysis || ref.Actor != cursor.PlayerID || ref.NativeIdentityHash != cursor.NativeIdentityHash || ref.RulesHash != state.Rules.ContentHash || ref.Version != rules.NativeSourceEventsVersion || cursor.SourceRound == nil || ref.PlayerRound > *cursor.SourceRound || ref.FrameTurn < cursor.Genesis.Turn || ref.FrameTurn > state.Phase.Turn || state.NativeSourceTurn == nil || ref.FrameGeneration > state.NativeSourceTurn.Generation {
		return fmt.Errorf("invalid retained observer source analysis")
	}
	if len(p.PeerTotals) > rules.OriginalMaxPlayers {
		return fmt.Errorf("observer actor totals exceed source slots")
	}
	actors := map[string]bool{}
	for _, total := range p.PeerTotals {
		if total.UnitCostLowerBound != nil && (*total.UnitCostLowerBound < 0 || *total.UnitCostLowerBound > math.MaxInt32) {
			return fmt.Errorf("invalid observed force-cost lower bound")
		}
		if count := total.ObservedNuclearWeapons; count != nil && (*count < 0 || *count > math.MaxInt32 || total.PlayerID == cursor.PlayerID) {
			return fmt.Errorf("invalid observed foreign weapon count")
		}
		player, known := playerByIDValue(state, total.PlayerID)
		if !known || player.NativeIndex == nil || actors[total.PlayerID] || total.Threat < 0 || total.Threat > math.MaxInt32 || total.Value < 0 || total.Value > math.MaxInt32 || total.PlayerID != cursor.PlayerID && !total.Estimated {
			return fmt.Errorf("invalid retained observed actor total")
		}
		actors[total.PlayerID] = true
	}
	if err := validateNativeObservedDiplomaticRisks(state, cursor.PlayerID, p.PeerRisks); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, cell := range p.Cells {
		if !physicalBodyToken(cell.TileID) || seen[cell.TileID] || cell.Values.Threat < 0 || cell.Values.Power < 0 || cell.Values.EnemyValue < 0 || cell.Values.AlliedValue < 0 {
			return fmt.Errorf("invalid observed analysis cell")
		}
		seen[cell.TileID] = true
	}
	if size := p.ObservedSettledContinentSize; size != nil && (*size < 0 || *size > math.MaxInt32 || p.AverageSettledContinentSize != nil) {
		return fmt.Errorf("invalid observed settled continent size")
	}

	for _, value := range []*int64{p.WarCount, p.OwnNuclearWeapons, p.OwnPiracyLoss, p.OwnCityCount, p.OwnPopulation, p.AverageSettledContinentSize} {
		if value != nil && *value < 0 {
			return fmt.Errorf("invalid source analysis summary")
		}
	}
	return nil
}

func validateNativeObservedDiplomaticRisks(state State, actor string, values []NativeObservedDiplomaticRisk) error {
	if len(values) > rules.OriginalMaxPlayers-1 {
		return fmt.Errorf("observed risk exceeds source peer cohort")
	}
	seen := map[string]bool{}
	for _, risk := range values {
		player, known := playerByIDValue(state, risk.PlayerID)
		if !known || player.NativeIndex == nil || risk.PlayerID == actor || seen[risk.PlayerID] || risk.Percent != nil && (*risk.Percent < 0 || *risk.Percent > 100 || !risk.Estimated) || risk.Percent == nil && risk.Estimated {
			return fmt.Errorf("invalid source observed diplomatic risk")
		}
		seen[risk.PlayerID] = true
	}
	return nil
}

// The SAME trusted factory must run the actual observer producers. A typed map
// DTO/hash alone cannot mint this origin or turn missing sections into complete.
func NewNativeParticipantMapAdmission(request NativeParticipantProgressRequest, analysis NativeParticipantMapAnalysis) (*NativeParticipantProgressAdmission, error) {
	if request.origin == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	origin := request.origin
	request.origin = nil
	if !reflect.DeepEqual(request, origin.scope) || request.SourceCallback == nil || !reflect.DeepEqual(*request.SourceCallback, analysis.Callback) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(origin.state, analysis.Callback, NativeSourceCallbackMapAnalysis, request.Cursor.PlayerID); err != nil {
		return nil, err
	}
	if analysis.SingletonRankCityID != "" || analysis.OwnPiracyLoss != nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	r, err := runtimeRulesForState(origin.state)
	if err != nil {
		return nil, err
	}
	if len(analysis.OwnCityRanks) > 0 {
		cities, e := SourceActorCityRoster(origin.state, request.Cursor.PlayerID)
		if e != nil {
			return nil, e
		}
		owners := make(map[string]bool, len(cities))
		for _, id := range cities {
			owners[id] = true
		}
		if len(cities) != len(analysis.OwnCityRanks) {
			return nil, ErrNativeSourceFrameUnavailable
		}
		for _, row := range analysis.OwnCityRanks {
			if !owners[row.CityID] {
				return nil, ErrNativeSourceFrameUnavailable
			}
		}
	}
	analysis.OwnPiracyLoss, err = nativeSourceMapOwnPiracyLoss(origin.state, request.Cursor.PlayerID, r)
	if err != nil {
		return nil, err
	}
	if analysis.OwnCityCount != nil && *analysis.OwnCityCount == 1 {
		cities, err := SourceActorCityRoster(origin.state, request.Cursor.PlayerID)
		if err != nil {
			return nil, err
		}
		if len(cities) == 1 {
			analysis.SingletonRankCityID = cities[0]
		}
	}
	cursor := cloneNativeParticipantCursor(&request.Cursor)
	cursor.MapAnalysis = cloneNativeParticipantMap(&analysis)
	if err := validateNativeParticipantMap(origin.state, cursor); err != nil {
		return nil, err
	}
	return &NativeParticipantProgressAdmission{origin: origin, analysis: cloneNativeParticipantMap(&analysis)}, nil
}

// runMapAnalysis produces exactly ONE observer Map using the same source factory
// and the actual current owned state. It never runs the next Attributes callback.
func (session *nativeSourceResolutionSession) runMapAnalysis() error {
	if err := session.check(); err != nil {
		return err
	}
	admitted, err := requestNativeSourcePolicy(*session.state, session.actor, session.command, session.runtime, session.sources, session.purpose)
	if err != nil {
		return err
	}
	if err := session.check(); err != nil {
		return err
	}
	return applyNativeSourceMap(session.state, admitted, session.runtime)
}

// finishNativeSourceCountryContinuation couples the completed observer Map to
// the actual research body, BEFORE work/events/revision are published. The CAS
// and original source body admission have already succeeded. The source factory
// still sees the original work/frontier but now observes the REAL post-body state.
// An error aborts that entire ordinary transaction, not just its Map section.
//
// This is a typed continuation, not a generic pure-progress checkpoint:
// Research -> Map -> known Attributes -> known Piracy -> known Regard -> source
// begin-cache reset/ComputeMotivations GLOBAL TAIL -> strategic scheduling ->
// mutual diplomatic scheduling -> Incursion -> known Agreements -> WorldUnion -> Roads.
// Deferred selectors never run inline. Unknown relevant effects stop at their real
// callback without publishing its partial writes. None of these callbacks can
// authorize an unrelated command or skip the still-required policy/global work.
func finishNativeSourceCountryContinuation(state *State, sources Sources) error {
	admitted := sources.nativeParticipantProgress
	if admitted == nil || !admitted.callbackBody || admitted.bodyPhase != NativeParticipantPhaseResearch || admitted.disposition != NativeParticipantPolicyProposeBody {
		return nil
	}
	if admitted.origin == nil || admitted.origin.scope.SourceCallback == nil || sources.nativeSourceSession == nil {
		return ErrNativeSourceFrameUnavailable
	}
	old := *admitted.origin.scope.SourceCallback
	if old.Callback != NativeSourceCallbackResearch || admitted.origin.purpose != nativeParticipantExecute {
		return ErrNativeSourceFrameUnavailable
	}
	current, err := CurrentNativeSourceCallbackReference(*state, old.Actor, NativeSourceCallbackMapAnalysis)
	if err != nil {
		return err
	}
	if current.EventSerial != old.EventSerial || current.EventActor != old.EventActor || current.EventKind != old.EventKind || current.PlayerRound != old.PlayerRound || current.ParticipantInvocation != old.ParticipantInvocation || old.FrameGeneration == math.MaxUint64 || current.FrameGeneration != old.FrameGeneration+1 {
		return ErrNativeSourceFrameUnavailable
	}
	// finalizeApply owns a value copy of the completed ordinary trial. Rebind
	// this same session to its current root; do not clone/replace State beneath
	// a borrowed reference or construct a second event-resolution session.
	bound := *sources.nativeSourceSession
	if bound.processing || bound.actor != old.Actor || bound.purpose != nativeParticipantExecute {
		return ErrNativeSourceFrameUnavailable
	}
	bound.state = state
	bound.sources = sources
	if err := bound.runMapAnalysis(); err != nil {
		return err
	}
	complete, err := tryCompleteNativeSourceAttributes(bound.ctx, state, nil)
	if err != nil || !complete {
		return err
	}
	complete, err = bound.tryCompletePiracy(nil)
	if err != nil || !complete {
		return err
	}
	complete, err = bound.tryCompleteRegard(nil)
	if err != nil || !complete {
		return err
	}
	if err := bound.prepareDiplomaticPolicies(nil); err != nil {
		return err
	}
	if err := bound.nextStrategicPolicy(nil); err != nil {
		return err
	}
	complete, err = bound.nextDiplomaticPolicies(nil)
	if err != nil || !complete {
		return err
	}
	complete, err = bound.computeIncursionPermissions(nil)
	if err != nil || !complete {
		return err
	}
	complete, err = bound.checkPersistentAgreements(nil)
	if err != nil || !complete {
		return err
	}
	complete, err = bound.checkWorldUnion(nil)
	if err != nil || !complete || state.Terminal.Ended {
		return err
	}
	complete, err = bound.checkRoadPriorities()
	if err != nil || !complete {
		return err
	}
	complete, err = bound.checkGaiaPlacement()
	if err != nil || !complete {
		return err
	}
	complete, err = bound.tryCompleteReadiness()
	if err != nil || !complete {
		return err
	}
	_, err = bound.tryCompleteSliders()
	return err
}

func applyNativeSourceMap(state *State, admitted *NativeParticipantProgressAdmission, runtime ...*rules.RuntimeRules) error {
	if admitted == nil || admitted.origin == nil || admitted.analysis == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	scope := admitted.origin.scope
	if scope.SourceCallback == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*state, *scope.SourceCallback, NativeSourceCallbackMapAnalysis, scope.Cursor.PlayerID); err != nil {
		return err
	}
	player, _ := playerByIDValue(*state, scope.Cursor.PlayerID)
	nation := nationForID(state, player.NationID)
	if !reflect.DeepEqual(nation.NativeParticipant, &scope.Cursor) {
		return ErrNativeSourceFrameUnavailable
	}
	r, err := nativeValidationRuntime(*state, runtime)
	if err != nil {
		return err
	}
	candidate := *state
	candidate.Nations = append([]Nation{}, state.Nations...)
	if err := updateNativeSourceArmyBounds(&candidate, player.ID, r); err != nil {
		return err
	}
	next := cloneNativeParticipantCursor(nation.NativeParticipant)
	next.MapAnalysis = cloneNativeParticipantMap(admitted.analysis)
	nationForID(&candidate, player.NationID).NativeParticipant = next
	if err := enterNativeSourceCallback(&candidate, NativeSourceCallbackDiplomatAttributes); err != nil {
		return err
	}
	*state = candidate
	return nil
}

type NativeObservedCityRank struct {
	CityID string           `json:"city_id"`
	Ranks  retail.CityRanks `json:"ranks"`
}

func (p *NativeParticipantMapAnalysis) ObservedOwnCityRanks(cityID string) (retail.CityRanks, bool) {
	if p != nil {
		for _, row := range p.OwnCityRanks {
			if row.CityID == cityID {
				return row.Ranks, true
			}
		}
	}
	return retail.CityRanks{}, false
}
func (p *NativeParticipantMapAnalysis) validateObservedCityRanks() error {
	if p.OwnCityRanks == nil {
		return nil
	}
	if p.OwnCityCount == nil || int64(len(p.OwnCityRanks)) != *p.OwnCityCount || len(p.OwnCityRanks) > MaxAIPhysicalBodyUnits {
		return ErrNativeSourceFrameUnavailable
	}
	seen := map[string]bool{}
	for _, row := range p.OwnCityRanks {
		if !physicalBodyToken(row.CityID) || seen[row.CityID] {
			return ErrNativeSourceFrameUnavailable
		}
		seen[row.CityID] = true
		r := row.Ranks
		for _, v := range []float64{r.Production, r.Growth, r.Commerce, r.Happiness, r.Threat, r.Power} {
			if math.IsNaN(v) || v < 0 || v > 1 {
				return ErrNativeSourceFrameUnavailable
			}
		}
	}
	return nil
}

func (row *NativeObservedCityRank) UnmarshalJSON(raw []byte) error {
	var wire struct {
		CityID string          `json:"city_id"`
		Ranks  json.RawMessage `json:"ranks"`
	}
	if err := decodeNativeGenesisObject(raw, &wire); err != nil {
		return err
	}
	var metrics struct {
		Production float64 `json:"Production"`
		Growth     float64 `json:"Growth"`
		Commerce   float64 `json:"Commerce"`
		Happiness  float64 `json:"Happiness"`
		Threat     float64 `json:"Threat"`
		Power      float64 `json:"Power"`
	}
	if err := decodeNativeGenesisObject(wire.Ranks, &metrics); err != nil {
		return err
	}
	*row = NativeObservedCityRank{CityID: wire.CityID, Ranks: retail.CityRanks(metrics)}
	return nil
}
