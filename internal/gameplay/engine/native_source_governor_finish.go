package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/governorpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Actual Governor::ComputeDesiredUnits retained output, not a completion grant.
type nativeGovernorOwnedUnit struct {
	ID     string `json:"id"`
	TypeID string `json:"type_id"`
}

func (p *nativeGovernorOwnedUnit) UnmarshalJSON(raw []byte) error {
	type plain nativeGovernorOwnedUnit
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = nativeGovernorOwnedUnit(next)
	return nil
}

type nativeGovernorCity struct {
	ID                  string   `json:"id"`
	QueueUnitID         string   `json:"queue_unit_id"`
	GarrisonUnitTypeIDs []string `json:"garrison_unit_type_ids"`
}

func (p *nativeGovernorCity) UnmarshalJSON(raw []byte) error {
	type plain nativeGovernorCity
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.ID == "" || next.GarrisonUnitTypeIDs == nil {
		return ErrNativeSourceFrameUnavailable
	}
	*p = nativeGovernorCity(next)
	return nil
}

type NativeGovernorDemandState struct {
	Cities   []nativeGovernorCity          `json:"cities,omitempty"`
	Owned    []nativeGovernorOwnedUnit     `json:"owned,omitempty"`
	Callback NativeSourceCallbackReference `json:"callback"`
	Demand   retail.GovernorDemand         `json:"demand"`
}

func (p *NativeGovernorDemandState) UnmarshalJSON(raw []byte) error {
	if len(raw) > 8<<20 {
		return fmt.Errorf("governor demand cache exceeds source bound")
	}
	type plain NativeGovernorDemandState
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	var envelope struct {
		Demand json.RawMessage `json:"demand"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return err
	}
	var wire nativeGovernorDemandWire
	if err := json.Unmarshal(envelope.Demand, &wire); err != nil {
		return err
	}
	if len(wire.Roles) != int(retail.UnitRoleCount) {
		return fmt.Errorf("governor demand requires all10 roles")
	}
	*p = NativeGovernorDemandState(next)
	return nil
}

// Explicit wire shapes close every nested static field; the kernel's plain
// arithmetic structs intentionally do not carry source-state decoder policy.
type nativeGovernorDemandWire struct {
	Roles             []nativeGovernorRoleWire   `json:"Roles"`
	CurrentCounts     nativeGovernorCountWire    `json:"CurrentCounts"`
	GarrisonComplete  nativeGovernorGarrisonWire `json:"GarrisonComplete"`
	MaximumShieldCost int64                      `json:"MaximumShieldCost"`
	CurrentShieldCost int64                      `json:"CurrentShieldCost"`
}
type nativeGovernorCountWire map[string]int64
type nativeGovernorGarrisonWire map[string]bool

func (p *nativeGovernorCountWire) UnmarshalJSON(raw []byte) error {
	value, err := decodeNativeScalarMap[int64](raw)
	if err == nil {
		*p = value
	}
	return err
}
func (p *nativeGovernorGarrisonWire) UnmarshalJSON(raw []byte) error {
	value, err := decodeNativeScalarMap[bool](raw)
	if err == nil {
		*p = value
	}
	return err
}
func decodeNativeScalarMap[T any](raw []byte) (map[string]T, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("governor map requires object")
	}
	out := map[string]T{}
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok {
			return nil, fmt.Errorf("invalid governor map key")
		}
		if _, duplicate := out[key]; duplicate {
			return nil, fmt.Errorf("duplicate governor map key")
		}
		var data json.RawMessage
		if err := d.Decode(&data); err != nil {
			return nil, err
		}
		if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
			return nil, fmt.Errorf("null governor map value")
		}
		var value T
		if err := json.Unmarshal(data, &value); err != nil {
			return nil, err
		}
		out[key] = value
	}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing governor map data")
	}
	return out, nil
}

type nativeGovernorRoleWire struct {
	BestID          string `json:"BestID"`
	Maximum         int64  `json:"Maximum"`
	Desired         int64  `json:"Desired"`
	PerCityGarrison int64  `json:"PerCityGarrison"`
	GarrisonMissing int64  `json:"GarrisonMissing"`
}

func (p *nativeGovernorDemandWire) UnmarshalJSON(raw []byte) error {
	type plain nativeGovernorDemandWire
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = nativeGovernorDemandWire(next)
	return nil
}
func (p *nativeGovernorRoleWire) UnmarshalJSON(raw []byte) error {
	type plain nativeGovernorRoleWire
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = nativeGovernorRoleWire(next)
	return nil
}

func cloneNativeGovernorDemand(p *NativeGovernorDemandState) *NativeGovernorDemandState {
	if p == nil {
		return nil
	}
	next := *p
	if p.Cities != nil {
		next.Cities = append([]nativeGovernorCity{}, p.Cities...)
		for i := range next.Cities {
			next.Cities[i].GarrisonUnitTypeIDs = append([]string{}, p.Cities[i].GarrisonUnitTypeIDs...)
		}
	}
	if p.Owned != nil {
		next.Owned = append([]nativeGovernorOwnedUnit{}, p.Owned...)
	}
	next.Demand.CurrentCounts = maps.Clone(p.Demand.CurrentCounts)
	next.Demand.GarrisonComplete = maps.Clone(p.Demand.GarrisonComplete)
	return &next
}
func nativeSourceNeededTransport(state State, actor string, runtime *rules.RuntimeRules) (int32, bool, error) {
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Scheduler == nil || state.NativeSourceTurn.Scheduler.NeededTransport == nil {
		return 0, false, nil
	}
	if err := validateNativeSourceSchedulerState(state, runtime); err != nil {
		return 0, false, err
	}
	player, known := playerByIDValue(state, actor)
	if !known || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= rules.OriginalMaxPlayers {
		return 0, false, ErrNativeSourceFrameUnavailable
	}
	return state.NativeSourceTurn.Scheduler.NeededTransport[*player.NativeIndex], true, nil
}
func validateNativeGovernorDemand(state State, cursor *NativeParticipantCursor, runtime *rules.RuntimeRules) error {
	if f := cursor.GovernorNeededFreight; f != nil {
		if math.IsNaN(*f) || math.IsInf(*f, 0) || *f < -math.MaxInt32 {
			return fmt.Errorf("invalid governor needed-freight cache")
		}
		if cursor.GoodsTrade != nil && *f != cursor.GoodsTrade.NeededFreight {
			return fmt.Errorf("governor freight cache detached from actual trade writer")
		}
	}
	p := cursor.GovernorDemand
	if p == nil {
		return nil
	}
	ref := p.Callback
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	if !known || ref.CallbackOrdinal != ordinal || ref.EventKind != NativeSourceEventAIFinishBegin || ref.Callback != NativeSourceCallbackAIFinishBegin || ref.Version != rules.NativeSourceEventsVersion || ref.Actor != cursor.PlayerID || ref.EventActor != cursor.PlayerID || ref.NativeIdentityHash != cursor.NativeIdentityHash || ref.RulesHash != state.Rules.ContentHash || runtime.NativeController == nil || ref.ProgramHash != runtime.NativeController.CatalogHash || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 {
		return fmt.Errorf("unbound actual governor demand")
	}
	if cursor.SourceRound == nil || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.FrameTurn < cursor.Genesis.Turn || ref.FrameTurn > state.Phase.Turn || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || ref.EventSerial == 0 || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial || ref.FrameGeneration == 0 || ref.FrameGeneration > state.NativeSourceTurn.Generation {
		return fmt.Errorf("rebound actual governor demand clock")
	}
	d := p.Demand
	if d.CurrentCounts == nil || len(d.CurrentCounts) != len(runtime.Units) || d.GarrisonComplete == nil || len(d.GarrisonComplete) != len(p.Cities) || d.MaximumShieldCost < 0 || d.MaximumShieldCost > math.MaxInt32 || d.CurrentShieldCost < 0 || d.CurrentShieldCost > math.MaxInt32 {
		return fmt.Errorf("invalid governor retained counts/costs")
	}
	expectedCounts := map[string]int64{}
	seenOwned := map[string]bool{}
	for _, unit := range p.Owned {
		if !physicalBodyToken(unit.ID) || seenOwned[unit.ID] {
			return fmt.Errorf("invalid retained governor owned-unit snapshot")
		}
		seenOwned[unit.ID] = true
		definition, known := runtime.Unit(unit.TypeID)
		if !known {
			return fmt.Errorf("unknown governor owned-unit type")
		}
		expectedCounts[definition.ID]++
	}
	seenCities := map[string]bool{}
	for _, city := range p.Cities {
		if !physicalBodyToken(city.ID) || seenCities[city.ID] || city.GarrisonUnitTypeIDs == nil {
			return ErrNativeSourceFrameUnavailable
		}
		seenCities[city.ID] = true
		if _, ok := d.GarrisonComplete[city.ID]; !ok {
			return ErrNativeSourceFrameUnavailable
		}
		if city.QueueUnitID != "" {
			if _, ok := runtime.Unit(city.QueueUnitID); !ok {
				return ErrNativeSourceFrameUnavailable
			}
			expectedCounts[city.QueueUnitID]++
		}
		for _, id := range city.GarrisonUnitTypeIDs {
			if _, ok := runtime.Unit(id); !ok {
				return ErrNativeSourceFrameUnavailable
			}
		}
	}
	for _, u := range runtime.Units {
		n, known := d.CurrentCounts[u.ID]
		if !known || n != expectedCounts[u.ID] || n > math.MaxInt32 {
			return fmt.Errorf("invalid actual governor unit count")
		}
	}
	var expectedCost int64
	for index, role := range d.Roles {
		if role.BestID != "" && (retail.UnitRole(index) == retail.RoleAir || retail.UnitRole(index) == retail.RoleSea || retail.UnitRole(index) == retail.RoleRanged || retail.UnitRole(index) == retail.RoleOffense || retail.UnitRole(index) == retail.RoleDefense) {
			unit, known := runtime.Unit(role.BestID)
			if !known || unit.ProductionCost < 0 {
				return fmt.Errorf("unknown governor retained military type")
			}
			count := d.CurrentCounts[unit.ID]
			cost := int64(unit.ProductionCost)
			if cost != 0 && count > (math.MaxInt32-expectedCost)/cost {
				return fmt.Errorf("governor retained current cost overflow")
			}
			expectedCost += cost * count
		}
		if role.BestID != "" {
			if _, known := runtime.Unit(role.BestID); !known {
				return fmt.Errorf("unbound governor best unit")
			}
		}
		for _, n := range []int64{role.Maximum, role.Desired, role.PerCityGarrison, role.GarrisonMissing} {
			if n < math.MinInt32 || n > math.MaxInt32 {
				return fmt.Errorf("governor role count overflow")
			}
		}
	}
	if expectedCost != d.CurrentShieldCost {
		return fmt.Errorf("governor current cost detached from actual retained owned counts")
	}
	return nil
}

func nativeSourceGovernorDemandInput(ctx context.Context, state State, actor string, runtime *rules.RuntimeRules) (retail.GovernorDemandInput, error) {
	var input retail.GovernorDemandInput
	if !nativeSourcePlayerScriptsExclude(runtime, "AIFinishBeginTurn") {
		return input, ErrNativeSourceTurnCallbacksUnavailable
	}
	cities, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return input, err
	}
	units, err := SourceActorUnitRoster(state, actor)
	if err != nil {
		return input, err
	}
	if _, err := SourceActorArmyRoster(state, actor); err != nil {
		return input, err
	}
	if len(cities) != 0 {
		if err := nativeSourceBusyGovernorInputs(ctx, state, actor, runtime); err != nil {
			return input, err
		}
	}
	// MakeRoomForNewUnits/garrisons/population iterate owned CITIES. Positive
	// armies alone do not make those loops populated. Their actual units must
	// still participate in ComputeDesiredUnits, not disappear as known0.
	cursor, err := nativeParticipantCursorFor(state, actor, runtime)
	if err != nil {
		return input, err
	}
	if cursor == nil || cursor.GovernorNeededFreight == nil {
		return input, ErrNativeSourceTurnCallbacksUnavailable
	}
	transport, known, err := nativeSourceNeededTransport(state, actor, runtime)
	if err != nil {
		return input, err
	}
	if !known {
		return input, ErrNativeSourceTurnCallbacksUnavailable
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return input, err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return input, err
	}
	policy, err := governorpolicy.CompileOriginalGovernorBuildPolicy(ctx, program, strategy)
	if err != nil {
		return input, err
	}
	input.Policy = policy.DemandPolicy()
	input.NeededTransport = int64(transport)
	input.NeededFreight = *cursor.GovernorNeededFreight
	player, _ := playerByIDValue(state, actor)
	nation := nationForID(&state, player.NationID)
	if nation == nil || runtime.NativeEconomy == nil {
		return input, ErrNativeSourceTurnCallbacksUnavailable
	}
	found := false
	for _, government := range runtime.NativeEconomy.Governments {
		if government.ID == nation.GovernmentID {
			value, known := government.Values["TooManyCitiesThreshold"]
			if !known || math.IsNaN(value) || math.IsInf(value, 0) || math.Trunc(value) != value || value < math.MinInt32 || value > math.MaxInt32 {
				return input, ErrNativeSourceTurnCallbacksUnavailable
			}
			input.CityLimit = int64(value)
			found = true
			break
		}
	}
	if !found {
		return input, ErrNativeSourceTurnCallbacksUnavailable
	}
	required := map[string]bool{}
	freight := map[string]bool{}
	for role, list := range input.Policy.Roles {
		for _, id := range list.Units {
			required[strings.ToLower(id)] = true
			if retail.UnitRole(role) == retail.RoleFreight {
				freight[strings.ToLower(id)] = true
			}
		}
	}
	facts := preparePlayerUnitBuildFacts(state, runtime, actor)
	for _, unit := range runtime.Units {
		decision := facts.decide(unit)
		if required[strings.ToLower(unit.ID)] && !decision.Known {
			return input, ErrNativeSourceTurnCallbacksUnavailable
		}
		movement := float64(0)
		if unit.NativeMovement != nil {
			movement = unit.NativeMovement.Maximum
		} else if freight[strings.ToLower(unit.ID)] {
			return input, ErrNativeSourceTurnCallbacksUnavailable
		}
		input.Units = append(input.Units, retail.GovernorUnit{ID: unit.ID, PlayerCanBuild: decision.CanBuild, ShieldCost: int64(unit.ProductionCost), ShieldHunger: int64(unit.ShieldHunger), FreightPerUnit: movement})
	}
	input.Owned = []retail.GovernorOwnedUnit{}
	for _, id := range units {
		unit, known := unitByID(state, id)
		if !known || unit.OwnerID != actor {
			return input, ErrNativePhysicalOrderUnknown
		}
		input.Owned = append(input.Owned, retail.GovernorOwnedUnit{ID: unit.ID, TypeID: unit.TypeID})
	}
	input.Cities = []retail.GovernorCity{}
	for _, id := range cities {
		city, _ := cityByID(state, id)
		head := ""
		if len(city.Queue) != 0 && city.Queue[0].Kind == ProductionUnit {
			head = city.Queue[0].ID
		}
		garrison, err := nativeSourceGarrisonUnitTypes(state, *city, actor)
		if err != nil {
			return input, err
		}
		input.Cities = append(input.Cities, retail.GovernorCity{ID: id, QueueUnitID: head, GarrisonUnitTypeIDs: garrison})
	}
	if len(cities) != 0 {
		input.TotalProduction = int64(nation.NativeEconomy.SourceProduction.TotalProduction)
	}
	// Player::GetTotalProduction is the ACTUAL retained production assignment,
	// not post-tax shields or a newly reconstructed foreign/world census.
	return input, nil
}

func nativeSourceBusyGovernorInputs(ctx context.Context, state State, actor string, r *rules.RuntimeRules) error {
	player, ok := playerByIDValue(state, actor)
	if !ok || (player.Controller != ControllerHuman && player.Controller != ControllerAI) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	cohort, err := nativeDiplomaticParticipantCohort(state)
	if err != nil {
		return err
	}
	// Contactlessness is not an agreement-duration proof. Use the actual
	// source AgreementMatrix declaration history for the queue-clearing gate.
	if player.Controller == ControllerAI {
		first, err := nativeSourceFirstTurnOfWar(state, actor, r)
		if err != nil {
			return err
		}
		if first {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	if len(cohort) > 1 && r.NativePlayerContactsVersion != rules.NativePlayerContactsVersion {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, peer := range cohort {
		if peer.ID == actor {
			continue
		}
		contact, err := nativeSourceHasContactWith(ctx, state, actor, peer.ID, r)
		if err != nil {
			return err
		}
		if contact && !nativeSourceGovernorIgnoresContactedPeer(state, actor, peer.ID) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	if _, err := SourceActorUnitRoster(state, actor); err != nil {
		return err
	}
	armies, err := SourceActorArmyRoster(state, actor)
	if err != nil {
		return err
	}
	for _, id := range armies {
		a, known := armyByID(&state, id)
		if !known || a.NativeOrders == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if a.NativeOrders.Empty {
			if _, err := nativeSourceArmyRawStrength(ctx, state, actor, id, r); err != nil {
				return err
			}
		}
	}
	n := nationForID(&state, player.NationID)
	cursor, err := nativeParticipantCursorFor(state, actor, r)
	if err != nil || cursor == nil || cursor.SourceRound == nil || n == nil || n.NativeEconomy == nil || n.NativeEconomy.SourceProduction == nil || n.NativeEconomy.SourceSupport == nil || n.NativeEconomy.SourceProduction.Callback.PlayerRound != *cursor.SourceRound || n.NativeEconomy.SourceSupport.Callback.PlayerRound != *cursor.SourceRound {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ids, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return err
	}
	for _, id := range ids {
		c, _ := cityByID(state, id)
		// MakeRoomForNewUnits has no body below source's full-cell branch.
		if c != nil && stackCount(state, c.TileID) >= maxArmySize {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		// AssignPopulations1485 skips a robot city ONLY at actual cached
		// sizeIndex0, not because UseGovernor happens to be disabled. The
		// empty proved unit roster also makes MakeRoomForNewUnits1620 false.
		if player.Controller == ControllerAI && (c == nil || c.NativeEconomy == nil || c.NativeEconomy.Size == nil || c.NativeEconomy.Size.Index < 0) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if player.Controller == ControllerAI && c != nil && c.NativeEconomy != nil && c.NativeEconomy.Size != nil && c.NativeEconomy.Size.Index > 0 {
			plan, err := nativeSourcePopulationPlan(ctx, state, actor, id, r)
			if err != nil {
				return err
			}
			if !plan.Feasible {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
		}
		if c == nil || c.NativeEconomy == nil || c.NativeEconomy.TurnState == nil || c.NativeEconomy.TurnState.UseGovernor || (c.Governor != nil && c.Governor.Enabled) || c.NativeEconomy.TurnState.LastBegin == nil || c.NativeEconomy.TurnState.LastBegin.PlayerRound != *cursor.SourceRound || c.NativeEconomy.TurnState.LastBuildFront == nil || c.NativeEconomy.TurnState.LastBuildFront.PlayerRound != *cursor.SourceRound {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return nil
}

// MapAnalysis::GetThreat omits a contacted slot if the actor's effective
// NEUTRAL predicate is true. At AIFinishBegin, the scheduler's temporary
// matching caches are inactive; use the actual already-recomputed own regard.
// No known enemy grid or global arsenal is needed to prove an empty sum.
func nativeSourceGovernorIgnoresContactedPeer(state State, actor, receiver string) bool {
	row := nativeDiplomaticParticipantFor(&state, actor)
	if row == nil || playersAtWar(state, actor, receiver) {
		return false
	}
	p := diplomacy.ParticipantPeerFor(&row.Core, receiver)
	return p != nil && p.RegardComplete && p.Regard.Effective > diplomacy.DiplomaticColdwarRegard
}

func applyNativeSourceBusyGarrisons(s *nativeSourceResolutionSession, ref NativeSourceCallbackReference, demand retail.GovernorDemand) error {
	if err := nativeSourceBusyGovernorInputs(s.ctx, *s.state, s.actor, s.runtime); err != nil {
		return err
	}
	cursor, err := nativeParticipantCursorFor(*s.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return err
	}
	policy, err := goalpolicy.ComposeOriginalGarrisonPolicy(strategy)
	if err != nil {
		return err
	}
	ids, err := SourceActorCityRoster(*s.state, s.actor)
	if err != nil {
		return err
	}
	for _, id := range ids {
		c, _ := cityByID(*s.state, id)
		// The input guard proved every slot excluded by the actual contact
		// and effective-neutral filters. The sum is zero, not an estimate.
		garrison, err := retail.ComputeNeededCityGarrison(s.ctx, &policy, int64(c.Specialists["POP_SLAVE"]), retail.GarrisonThreatObservation{Known: true})
		if err != nil {
			return err
		}
		if !garrison.Known {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		p := c.NativeEconomy.TurnState
		p.GarrisonComplete = demand.GarrisonComplete[id]
		p.NeededGarrison, p.NeededGarrisonStrength = int32(garrison.State.Count), garrison.State.Strength
		p.CurrentGarrison, p.CurrentGarrisonStrength = 0, 0
		p.LastGarrison = copyMapValue(&ref)
	}
	return applyNativeSourceCurrentGarrisons(s)
}

func (s *nativeSourceResolutionSession) runGovernorFinishEvent() error {
	trial, checkOwned, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, trial.actor, NativeSourceCallbackAIFinishBegin)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*trial.state, ref, ref.Callback, trial.actor); err != nil {
		return err
	}
	input, err := nativeSourceGovernorDemandInput(trial.ctx, *trial.state, trial.actor, trial.runtime)
	if err != nil {
		return err
	}
	demand, err := retail.ComputeUnitDemand(input)
	if err != nil {
		return err
	}
	if err = trial.fillNativeSourceEmptyQueues(input, &demand); err != nil {
		return err
	}
	player, _ := playerByIDValue(*trial.state, s.actor)
	nation := nationForID(trial.state, player.NationID)
	output := &NativeGovernorDemandState{Callback: ref, Demand: demand}
	for _, city := range input.Cities {
		output.Cities = append(output.Cities, nativeGovernorCity{ID: city.ID, QueueUnitID: city.QueueUnitID, GarrisonUnitTypeIDs: append([]string{}, city.GarrisonUnitTypeIDs...)})
	}
	for _, u := range input.Owned {
		output.Owned = append(output.Owned, nativeGovernorOwnedUnit{ID: u.ID, TypeID: u.TypeID})
	}
	nation.NativeParticipant.GovernorDemand = output
	if len(input.Cities) != 0 {
		if err := applyNativeSourceBusyGarrisons(trial, ref, demand); err != nil {
			return err
		}
	}
	if err := trial.assignNativeSourcePopulations(ref); err != nil {
		return err
	}
	// Cityless loops are empty. Disabled human governors skip assignment, not
	// demand/garrisons. Robots with positive cached size execute the real source
	// population policy and shared physical assignment, regardless of that flag.
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := validateNativeParticipantCursors(*trial.state); err != nil {
		return err
	}
	if err := checkOwned(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
