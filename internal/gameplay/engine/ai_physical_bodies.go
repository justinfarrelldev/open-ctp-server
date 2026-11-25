package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"sort"
	"unicode/utf8"
)

const AIPhysicalBodyObservationVersion = "ctp2-ai-own-physical-bodies-v1"
const MaxAIPhysicalBodyBytes = 8 << 20
const MaxAIPhysicalBodyUnits = 65536
const MaxAIPhysicalReferenceBytes = 4096

// These are call-bound OWN reference frames from the actual ordinary body,
// not reconstructed historical stages or a list of inferred affected objects.
// Absence from OwnAfter NEVER proves consumption: only the removal mutation
// records RemovedOwnUnitIDs. No foreign roster/raw combat result is copied.
type AIPhysicalUnitFact struct {
	ExactHealth    *LegacyExactUnitHealth `json:"exact_health,omitempty"`
	NativeMovement *NativeUnitMovement    `json:"native_movement,omitempty"`
	NativeHealth   *NativeUnitHealth      `json:"native_health,omitempty"`
	UnitID         string                 `json:"unit_id"`
	TypeID         string                 `json:"type_id,omitempty"`
	TileID         string                 `json:"tile_id"`
	ArmyID         string                 `json:"army_id,omitempty"`
	TransportID    string                 `json:"transport_id,omitempty"`
	Movement       int                    `json:"movement"`
	Health         int                    `json:"health"`
	InSpace        bool                   `json:"in_space,omitempty"`
	FirstMove      *bool                  `json:"first_move,omitempty"`
	ActionState    *UnitActionState       `json:"action_state,omitempty"`
	Fortified      bool                   `json:"fortified,omitempty"`
	Asleep         bool                   `json:"asleep,omitempty"`
}
type AIPhysicalBodyObservation struct {
	Lifecycle            *AIPhysicalBodyLifecycleSpan `json:"lifecycle,omitempty"`
	PhysicalOrderVersion string                       `json:"physical_order_version,omitempty"`
	ExecutionVersion     string                       `json:"execution_version,omitempty"`
	OwnArmiesBefore      []AIPhysicalArmyFact         `json:"own_armies_before,omitempty"`
	OwnArmiesAfter       []AIPhysicalArmyFact         `json:"own_armies_after,omitempty"`
	Ordinal              int                          `json:"ordinal"`
	Turn                 int                          `json:"turn"`
	PlayerID             string                       `json:"player_id"`
	CommandID            string                       `json:"command_id"`
	CommandType          string                       `json:"command_type"`
	EventType            string                       `json:"event_type"`
	CommandPayload       json.RawMessage              `json:"command_payload"`
	OwnBefore            []AIPhysicalUnitFact         `json:"own_before"`
	OwnAfter             []AIPhysicalUnitFact         `json:"own_after"`
	RemovedOwnUnitIDs    []string                     `json:"removed_own_unit_ids,omitempty"`
}

// Private identity survives OWNED trial copies but is never serialized or a
// command admission. It binds finalization to this actual begin/body lineage.
type aiPhysicalBodyScope struct{ commandID string }
type aiPhysicalBodyRecorder struct {
	scope      *aiPhysicalBodyScope
	fact       AIPhysicalBodyObservation
	referenced map[string]bool
	removed    map[string]bool
}

func InitializeAIPhysicalBodyHistory(state State) (State, error) {
	if err := ValidateState(state); err != nil {
		return State{}, err
	}
	if state.AIControl == nil || state.AIControl.PhysicalBodyHistoryVersion != "" || state.AIControl.EvidenceVerificationVersion != AIEvidenceVerificationVersion || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Cities) != 0 || len(state.AIControl.Players) != 0 || state.AIObservationTrace != nil {
		return State{}, fmt.Errorf("physical body history requires fresh explicit strict evidence baseline")
	}
	next, err := canonicalClone(state)
	if err != nil {
		return State{}, err
	}
	next.AIControl.PhysicalBodyHistoryVersion = AIPhysicalBodyObservationVersion
	return next, nil
}
func physicalBodyEventAllowed(kind, event string) bool {
	var allowed []string
	switch kind {
	case CommandMoveUnit:
		allowed = []string{EventUnitMoved}
	case CommandFortify:
		allowed = []string{"unit.fortified"}
	case CommandSleep:
		allowed = []string{"unit.slept"}
	case CommandWake:
		allowed = []string{"unit.woke"}
	case CommandUpgradeUnit:
		allowed = []string{EventUnitUpgraded}
	case CommandDisband:
		allowed = []string{EventUnitDisbanded}
	case CommandEmbark:
		allowed = []string{"unit.embarked"}
	case CommandDisembark:
		allowed = []string{"unit.disembarked"}
	case CommandGiftUnit:
		allowed = []string{EventUnitGifted}
	case CommandPirateTrade:
		allowed = []string{EventTradeRoutePirated}
	case CommandSpaceLaunch:
		allowed = []string{EventUnitLaunched}
	case CommandNuclearAttack:
		allowed = []string{EventNuclearAttack, EventNuclearAttackFailed}
	case CommandArmyCreate:
		allowed = []string{"army.created"}
	case CommandArmyJoin:
		allowed = []string{"army.joined"}
	case CommandArmyLeave:
		allowed = []string{"army.left"}
	case CommandCombat:
		allowed = []string{EventCombatResolved}
	case CommandBombard:
		allowed = []string{EventBombarded}
	case CommandFoundCity:
		allowed = []string{"city.founded"}
	case CommandEstablishEmbassy:
		allowed = []string{EventEmbassyEstablished}
	case CommandSoothsaying:
		allowed = []string{EventSoothsayingApplied}
	case CommandCauseUnhappiness:
		allowed = []string{EventCauseUnhappinessApplied, EventCauseUnhappinessFailed, EventCityInvestigationFailed}
	case CommandAdvertise:
		allowed = []string{EventAdvertised, EventCauseUnhappinessFailed}
	case CommandInciteRevolution:
		allowed = []string{EventRevolutionIncited, EventRevolutionFailed, EventCityInvestigationFailed}
	case CommandIndulgenceSales:
		allowed = []string{EventIndulgenceSold, EventCityInvestigationFailed}
	case CommandSlaveUprising:
		allowed = []string{EventSlaveUprising, EventSlaveUprisingFailed, EventCityInvestigationFailed}
	case CommandStealTechnology:
		allowed = []string{EventTechnologyStolen, EventTechnologyFailed, EventTechnologyCapture}
	case CommandConvertCity:
		allowed = []string{EventCityConverted, EventCityConversionFailed}
	case CommandBioTerror:
		allowed = []string{EventBioTerrorApplied, EventTerrorFailed}
	case CommandNanoTerror:
		allowed = []string{EventNanoTerrorApplied, EventTerrorFailed}
	case CommandPlague:
		allowed = []string{EventPlagueApplied, EventTerrorFailed}
	case CommandSlaveRaid, CommandSettlerSlaveRaid:
		allowed = []string{EventSlaveRaidApplied, EventSlaveRaidFailed}
	case CommandCreateFranchise:
		allowed = []string{EventFranchiseCreated, EventFranchiseFailed}
	case CommandInvestigateCity:
		allowed = []string{EventCityInvestigated, EventCityInvestigationFailed}
	case CommandPlantNuke:
		allowed = []string{EventNukePlanted, EventNukeFailed}
	case CommandThrowParty:
		allowed = []string{EventPartyThrown}
	case CommandAssassinateRuler:
		allowed = []string{EventRulerAssassinated, EventRulerAssassinationFailed}
	case CommandInjoin:
		allowed = []string{EventCityInjoined}
	case CommandReform:
		allowed = []string{EventCityReformed}
	case CommandUndergroundRailway:
		allowed = []string{EventUndergroundRailway, EventUndergroundRailwayFailed}
	case CommandSue:
		allowed = []string{EventCitySued, EventUnitsSued}
	case CommandCreatePark:
		allowed = []string{EventParkCreated}
	case CommandExpel:
		allowed = []string{EventUnitExpelled}
	case CommandPillage:
		allowed = []string{EventPillaged}
	case CommandTerraform:
		allowed = []string{EventTerraformQueued}
	case CommandBuildImprovement:
		allowed = []string{EventImprovementQueued}
	default:
		return false
	}
	for _, value := range allowed {
		if event == value {
			return true
		}
	}
	return false
}
func physicalBodyToken(value string) bool {
	return value != "" && len(value) <= MaxAIPhysicalReferenceBytes && utf8.ValidString(value) && !bytes.ContainsRune([]byte(value), 0)
}
func ValidateAIPhysicalBodyObservation(fact AIPhysicalBodyObservation, actor string, turn int) error {
	if fact.Ordinal < 0 || fact.Turn < 1 || fact.Turn > turn || fact.PlayerID != actor || !physicalBodyToken(fact.PlayerID) || !physicalBodyToken(fact.CommandID) || !physicalBodyEventAllowed(fact.CommandType, fact.EventType) || len(fact.OwnBefore) > MaxAIPhysicalBodyUnits || len(fact.OwnAfter) > MaxAIPhysicalBodyUnits || len(fact.RemovedOwnUnitIDs) > MaxAIPhysicalBodyUnits {
		return fmt.Errorf("invalid physical body owner/identity/event/bounds")
	}
	normalized, subjects, err := NormalizePhysicalCommandExecution(fact.CommandType, fact.CommandPayload, fact.ExecutionVersion)
	if err != nil || !physicalJSONEqual(normalized, fact.CommandPayload) {
		return fmt.Errorf("noncanonical physical body semantic request")
	}
	if fact.PhysicalOrderVersion != "" && fact.PhysicalOrderVersion != rules.NativePhysicalOrderVersion || fact.PhysicalOrderVersion == "" && (len(fact.OwnArmiesBefore) != 0 || len(fact.OwnArmiesAfter) != 0) {
		return fmt.Errorf("unbound physical source army reference profile")
	}
	if err := validateAIPhysicalLifecycleSpan(fact.Lifecycle, fact.PhysicalOrderVersion); err != nil {
		return err
	}
	if err := validatePhysicalArmyFacts(fact.OwnArmiesBefore, fact.OwnBefore); err != nil {
		return err
	}
	if err := validatePhysicalArmyFacts(fact.OwnArmiesAfter, fact.OwnAfter); err != nil {
		return err
	}
	before := map[string]bool{}
	beforeArmies := map[string]bool{}
	afterUnits := map[string]bool{}
	for listIndex, list := range [][]AIPhysicalUnitFact{fact.OwnBefore, fact.OwnAfter} {
		seen := map[string]bool{}
		previous := ""
		for _, unit := range list {
			if unit.NativeMovement != nil && (!validNativeUnitMovement(unit.NativeMovement) || unit.Movement != int(math.Floor(unit.NativeMovement.Current))) {
				return fmt.Errorf("physical fact exact movement diverged")
			}
			if unit.ExactHealth != nil && (unit.NativeHealth != nil || !validLegacyExactHealth(unit.ExactHealth) || unit.Health != int(math.Ceil(unit.ExactHealth.Current))) {
				return fmt.Errorf("physical fact legacy exact HP diverged")
			}
			if unit.NativeHealth != nil && (!validNativeUnitHealth(unit.NativeHealth) || unit.Health != int(math.Ceil(unit.NativeHealth.Current))) {
				return fmt.Errorf("physical fact exact HP diverged")
			}
			if !physicalBodyToken(unit.UnitID) || unit.Movement < 0 || unit.Health < 0 || previous != "" && unit.UnitID <= previous || seen[unit.UnitID] {
				return fmt.Errorf("invalid/ambiguous physical own reference frame")
			}
			if err := validateUnitActionState(unit.ActionState); err != nil {
				return err
			}
			previous = unit.UnitID
			seen[unit.UnitID] = true
			if listIndex == 0 {
				before[unit.UnitID] = true
				if unit.ArmyID != "" {
					beforeArmies[unit.ArmyID] = true
				}
			} else if !before[unit.UnitID] {
				return fmt.Errorf("physical post-frame acquired unreferenced own unit")
			}
			if listIndex == 1 {
				afterUnits[unit.UnitID] = true
			}
		}
	}
	for _, id := range subjects.UnitIDs {
		if !before[id] {
			return fmt.Errorf("physical request lacks actual own actor before-reference")
		}
	}
	if fact.CommandType != CommandArmyCreate {
		for _, id := range subjects.ArmyIDs {
			if !beforeArmies[id] {
				return fmt.Errorf("physical request lacks actual own army before-reference")
			}
		}
	}
	previous := ""
	for _, id := range fact.RemovedOwnUnitIDs {
		if !physicalBodyToken(id) || previous != "" && id <= previous || afterUnits[id] {
			return fmt.Errorf("invalid physical removal mutation refs")
		}
		previous = id
	}
	raw, err := json.Marshal(fact)
	if err != nil || len(raw) > MaxAIPhysicalBodyBytes {
		return fmt.Errorf("physical body observation exceeds byte bound")
	}
	return nil
}
func physicalUnitFact(unit Unit) AIPhysicalUnitFact {
	fact := AIPhysicalUnitFact{ExactHealth: cloneLegacyExactHealth(unit.ExactHealth), NativeMovement: cloneNativeUnitMovement(unit.NativeMovement), NativeHealth: cloneNativeUnitHealth(unit.NativeHealth), UnitID: unit.ID, TypeID: unit.TypeID, TileID: unit.TileID, ArmyID: unit.ArmyID, TransportID: unit.TransportID, Movement: unit.Movement, Health: unit.Health, InSpace: unit.InSpace, ActionState: cloneUnitActionState(unit.ActionState), Fortified: unit.Fortified, Asleep: unit.Asleep}
	if unit.FirstMove != nil {
		value := *unit.FirstMove
		fact.FirstMove = &value
	}
	return fact
}
func beginAIPhysicalBody(state *State, command Command, runtime ...*rules.RuntimeRules) *aiPhysicalBodyRecorder {
	if !observesAIOwner(state, command.ActorPlayerID) || state.AIControl.PhysicalBodyHistoryVersion != AIPhysicalBodyObservationVersion {
		return nil
	}
	executionVersion := ""
	if len(runtime) == 1 && runtime[0] != nil && runtime[0].NativeNuclearAttack != nil && command.Type == CommandNuclearAttack {
		executionVersion = rules.NativeNuclearAttackVersion
	}
	payload, subjects, err := NormalizePhysicalCommandExecution(command.Type, command.Payload, executionVersion)
	if err != nil {
		return nil
	}
	referenced := physicalOwnReferenceClosure(state, command.ActorPlayerID, subjects)
	if referenced == nil {
		return nil
	}
	recorder := &aiPhysicalBodyRecorder{scope: &aiPhysicalBodyScope{commandID: command.ID}, fact: AIPhysicalBodyObservation{ExecutionVersion: executionVersion, Turn: state.Phase.Turn, PlayerID: command.ActorPlayerID, CommandID: command.ID, CommandType: command.Type, CommandPayload: payload, OwnBefore: []AIPhysicalUnitFact{}, OwnAfter: []AIPhysicalUnitFact{}}, referenced: referenced, removed: map[string]bool{}}
	for _, unit := range state.Units {
		if unit.OwnerID == command.ActorPlayerID && referenced[unit.ID] {
			recorder.fact.OwnBefore = append(recorder.fact.OwnBefore, physicalUnitFact(unit))
		}
	}
	if state.NativePhysicalOrder != nil {
		recorder.fact.PhysicalOrderVersion = rules.NativePhysicalOrderVersion
		recorder.fact.OwnArmiesBefore = physicalArmyFacts(state, command.ActorPlayerID, referenced)
		if cursor := nativeLifecycleActor(state.NativeLifecycleJournal, command.ActorPlayerID); cursor != nil {
			recorder.fact.Lifecycle = &AIPhysicalBodyLifecycleSpan{Version: NativeLifecycleJournalVersion, NativeIdentityHash: cursor.Baseline.NativeIdentityHash, BeforeMutation: cursor.LastMutation, AfterMutation: cursor.LastMutation}
		}
	}
	sort.Slice(recorder.fact.OwnBefore, func(i, j int) bool { return recorder.fact.OwnBefore[i].UnitID < recorder.fact.OwnBefore[j].UnitID })
	if len(recorder.fact.OwnBefore) > MaxAIPhysicalBodyUnits {
		return nil
	}
	if state.AIObservationTrace == nil {
		state.AIObservationTrace = &aiObservationTrace{}
	}
	state.AIObservationTrace.physicalRecorder = recorder
	return recorder
}
func recordAIPhysicalRemoval(state *State, unit Unit) {
	if state.AIObservationTrace == nil || state.AIObservationTrace.physicalRecorder == nil {
		return
	}
	recorder := state.AIObservationTrace.physicalRecorder
	if unit.OwnerID == recorder.fact.PlayerID {
		recorder.removed[unit.ID] = true
	}
}
func finishAIPhysicalBody(state *State, recorder *aiPhysicalBodyRecorder, eventType string, bodyError error) error {
	if recorder == nil {
		return nil
	}
	if bodyError != nil {
		// Observation must not replace the actual mechanics failure. An aborted
		// trial publishes no fact; do not touch an unrelated nested recorder.
		if state.AIObservationTrace != nil && state.AIObservationTrace.physicalRecorder != nil && state.AIObservationTrace.physicalRecorder.scope == recorder.scope {
			state.AIObservationTrace.physicalRecorder = nil
		}
		return nil
	}
	if state.AIObservationTrace == nil || state.AIObservationTrace.physicalRecorder == nil || recorder.scope == nil || state.AIObservationTrace.physicalRecorder.scope != recorder.scope || recorder.scope.commandID != recorder.fact.CommandID || state.AIObservationTrace.physicalRecorder.fact.CommandID != recorder.scope.commandID {
		return fmt.Errorf("physical body lost actual recorder lineage")
	}
	// Source handlers publish complete owned trials. The active owned recorder
	// contains ACTUAL removal writes; the caller's pre-trial pointer is stale.
	// Never infer consumption from a unit's absence in the current census.
	recorder = state.AIObservationTrace.physicalRecorder
	state.AIObservationTrace.physicalRecorder = nil
	if !physicalBodyEventAllowed(recorder.fact.CommandType, eventType) {
		return nil
	}
	fact := recorder.fact
	fact.EventType = eventType
	if fact.Lifecycle != nil {
		cursor := nativeLifecycleActor(state.NativeLifecycleJournal, fact.PlayerID)
		if cursor == nil || cursor.Baseline.NativeIdentityHash != fact.Lifecycle.NativeIdentityHash {
			return fmt.Errorf("physical body lifecycle birth changed during execution")
		}
		fact.Lifecycle.AfterMutation = cursor.LastMutation
	}
	if fact.PhysicalOrderVersion == rules.NativePhysicalOrderVersion {
		fact.OwnArmiesAfter = physicalArmyFacts(state, fact.PlayerID, recorder.referenced)
	}
	for _, unit := range state.Units {
		if unit.OwnerID == fact.PlayerID && recorder.referenced[unit.ID] {
			fact.OwnAfter = append(fact.OwnAfter, physicalUnitFact(unit))
		}
	}
	sort.Slice(fact.OwnAfter, func(i, j int) bool { return fact.OwnAfter[i].UnitID < fact.OwnAfter[j].UnitID })
	for id := range recorder.removed {
		fact.RemovedOwnUnitIDs = append(fact.RemovedOwnUnitIDs, id)
	}
	sort.Strings(fact.RemovedOwnUnitIDs)
	fact.Ordinal = len(state.AIObservationTrace.physicalBodies)
	if err := ValidateAIPhysicalBodyObservation(fact, fact.PlayerID, state.Phase.Turn); err != nil {
		return err
	}
	state.AIObservationTrace.physicalBodies = append(state.AIObservationTrace.physicalBodies, fact)
	return nil
}
func cloneAIPhysicalBodies(input []AIPhysicalBodyObservation) []AIPhysicalBodyObservation {
	if input == nil {
		return nil
	}
	out := append([]AIPhysicalBodyObservation{}, input...)
	for i := range out {
		if input[i].Lifecycle != nil {
			span := *input[i].Lifecycle
			out[i].Lifecycle = &span
		}
		out[i].CommandPayload = append(json.RawMessage(nil), input[i].CommandPayload...)
		out[i].RemovedOwnUnitIDs = append([]string(nil), input[i].RemovedOwnUnitIDs...)
		out[i].OwnBefore = cloneAIPhysicalUnits(input[i].OwnBefore)
		out[i].OwnAfter = cloneAIPhysicalUnits(input[i].OwnAfter)
		out[i].OwnArmiesBefore = cloneAIPhysicalArmies(input[i].OwnArmiesBefore)
		out[i].OwnArmiesAfter = cloneAIPhysicalArmies(input[i].OwnArmiesAfter)
	}
	return out
}
func cloneAIPhysicalUnits(input []AIPhysicalUnitFact) []AIPhysicalUnitFact {
	if input == nil {
		return nil
	}
	out := append([]AIPhysicalUnitFact{}, input...)
	for i := range out {
		out[i].NativeMovement = cloneNativeUnitMovement(input[i].NativeMovement)
		out[i].NativeHealth = cloneNativeUnitHealth(input[i].NativeHealth)
		out[i].ExactHealth = cloneLegacyExactHealth(input[i].ExactHealth)
		if input[i].FirstMove != nil {
			value := *input[i].FirstMove
			out[i].FirstMove = &value
		}
		out[i].ActionState = cloneUnitActionState(input[i].ActionState)
	}
	return out
}
func cloneAIPhysicalRecorder(input *aiPhysicalBodyRecorder) *aiPhysicalBodyRecorder {
	if input == nil {
		return nil
	}
	out := &aiPhysicalBodyRecorder{scope: input.scope, fact: cloneAIPhysicalBodies([]AIPhysicalBodyObservation{input.fact})[0], referenced: map[string]bool{}, removed: map[string]bool{}}
	for id, value := range input.referenced {
		out.referenced[id] = value
	}
	for id, value := range input.removed {
		out.removed[id] = value
	}
	return out
}

// Shared actual own subject closure; map iteration never defines source member order.
func physicalOwnReferenceClosure(state *State, actor string, subjects PhysicalCommandSubjects) map[string]bool {
	own := make(map[string]int)
	armyMembers := map[string][]string{}
	cargo := map[string][]string{}
	for index, unit := range state.Units {
		if unit.OwnerID != actor {
			continue
		}
		own[unit.ID] = index
		if unit.ArmyID != "" {
			armyMembers[unit.ArmyID] = append(armyMembers[unit.ArmyID], unit.ID)
		}
		if unit.TransportID != "" {
			cargo[unit.TransportID] = append(cargo[unit.TransportID], unit.ID)
		}
	}
	frontier := append([]string(nil), subjects.UnitIDs...)
	for _, id := range subjects.ArmyIDs {
		frontier = append(frontier, armyMembers[id]...)
	}
	referenced := map[string]bool{}
	visitedArmies := map[string]bool{}
	// Linear physical closure, including nested cargo. Never repeatedly scan the
	// whole observer roster for each transport depth or native agent.
	for len(frontier) > 0 {
		id := frontier[len(frontier)-1]
		frontier = frontier[:len(frontier)-1]
		if referenced[id] {
			continue
		}
		index, owned := own[id]
		if !owned {
			continue
		}
		unit := state.Units[index]
		referenced[id] = true
		if len(referenced) > MaxAIPhysicalBodyUnits {
			return nil
		}
		if unit.ArmyID != "" && !visitedArmies[unit.ArmyID] {
			visitedArmies[unit.ArmyID] = true
			frontier = append(frontier, armyMembers[unit.ArmyID]...)
		}
		if unit.TransportID != "" {
			frontier = append(frontier, unit.TransportID)
		}
		frontier = append(frontier, cargo[id]...)
	}
	return referenced
}
