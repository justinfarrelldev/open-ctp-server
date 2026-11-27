package engine

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type NativeParticipantPhase string

// Begin is an actual born participant whose source begin callback has not run.
// Its existence is not permission to skip callbacks or emit overall PASS.
const NativeParticipantPhaseBegin NativeParticipantPhase = "begin"

type NativeParticipantGenesis struct {
	Turn            int                              `json:"turn"`
	Revision        int64                            `json:"revision"`
	Sequence        int64                            `json:"sequence"`
	InitialStrategy rules.OriginalAIRetainedStrategy `json:"initial_strategy"`
}

// NativeParticipantCursor is canonical source lifecycle/retained authority, not
// AI private work. Immutable Genesis records actual birth; CurrentStrategy is
// the single retained composition. Human source policy has the same authority
// but never forces ROBOT-only country/governor choices onto manual users.
type NativeParticipantCursor struct {
	ActorEvents *NativeActorEvents `json:"actor_events,omitempty"`
	// Actual Player::m_contactedPlayers. Nil old/unjoined history is unknown.
	ContactedPlayers      *uint32                       `json:"contacted_players,omitempty"`
	ArmyBegin             *NativePlayerArmyBegin        `json:"army_begin,omitempty"`
	GovernorNeededFreight *float64                      `json:"governor_needed_freight,omitempty"`
	GovernorDemand        *NativeGovernorDemandState    `json:"governor_demand,omitempty"`
	GoodsTrade            *NativeGovernorTrade          `json:"goods_trade,omitempty"`
	MapAnalysis           *NativeParticipantMapAnalysis `json:"map_analysis,omitempty"`
	Strengths             *NativeParticipantStrengths   `json:"strengths,omitempty"`
	// Actual Player.m_current_round; distinct from logical/birth Turn. Nil old
	// history is unknown. Only genuine constructor0 / BeginTurn old+1 write it.
	SourceRound               *int32                           `json:"source_round,omitempty"`
	Version                   string                           `json:"version"`
	PlayerID                  string                           `json:"player_id"`
	NativeIdentityHash        string                           `json:"native_identity_hash"`
	Genesis                   NativeParticipantGenesis         `json:"genesis"`
	Turn                      int                              `json:"turn"`
	Invocation                uint64                           `json:"invocation"`
	Phase                     NativeParticipantPhase           `json:"phase"`
	CurrentStrategy           rules.OriginalAIRetainedStrategy `json:"current_strategy"`
	RetainedStrategySelection *NativeRetainedStrategySelection `json:"retained_strategy_selection,omitempty"`
	Pending                   *NativeParticipantPending        `json:"pending,omitempty"`
}

func (g *NativeParticipantGenesis) UnmarshalJSON(raw []byte) error {
	type plain NativeParticipantGenesis
	var next plain
	if err := decodeParticipantComposition(raw, &next, "initial_strategy", &next.InitialStrategy); err != nil {
		return err
	}
	*g = NativeParticipantGenesis(next)
	return nil
}
func (c *NativeParticipantCursor) UnmarshalJSON(raw []byte) error {
	type plain NativeParticipantCursor
	var next plain
	if len(raw) > 2*rules.MaxRetainedStrategyBytes+16384 {
		return fmt.Errorf("native participant cursor exceeds bound")
	}
	if err := decodeParticipantComposition(raw, &next, "current_strategy", &next.CurrentStrategy); err != nil {
		return err
	}
	*c = NativeParticipantCursor(next)
	return nil
}

// Decode the entire envelope before applying the nested composition guard,
// preserving nested codec and type errors. On ordinary field spellings the
// successful outer scan already located the exact nested object; check its
// raw field shape, then validate the value that json.Unmarshal just produced.
func decodeParticipantComposition(raw []byte, target any, field string, strategy *rules.OriginalAIRetainedStrategy) error {
	var nested []byte
	if matchNativeShapeField(raw, nativeGenesisShapeFor(reflect.TypeOf(target).Elem()), field, &nested) {
		if err := json.Unmarshal(raw, target); err != nil {
			return err
		}
		if matchesNativeJSONShape(nested, nativeGenesisShapeFor(reflect.TypeFor[rules.OriginalAIRetainedStrategy]())) {
			_, err := rules.EncodeRetainedStrategy(*strategy)
			return err
		}
	} else if err := decodeNativeGenesisObject(raw, target); err != nil {
		return err
	}
	return validateNativeParticipantCompositionJSON(raw, field)
}

func validateNativeParticipantCompositionJSON(raw []byte, field string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	var composition rules.OriginalAIRetainedStrategy
	if err := decodeNativeGenesisObject(fields[field], &composition); err != nil {
		return err
	}
	_, err := rules.EncodeRetainedStrategy(composition)
	return err
}

func cloneNativeParticipantCursor(c *NativeParticipantCursor) *NativeParticipantCursor {
	if c == nil {
		return nil
	}
	next := *c
	next.ActorEvents = copyMapValue(c.ActorEvents)
	next.ContactedPlayers = copyMapValue(c.ContactedPlayers)
	next.ArmyBegin = cloneNativePlayerArmyBegin(c.ArmyBegin)
	next.GovernorNeededFreight = copyMapValue(c.GovernorNeededFreight)
	next.GovernorDemand = cloneNativeGovernorDemand(c.GovernorDemand)
	next.GoodsTrade = cloneNativeGovernorTrade(c.GoodsTrade)
	next.MapAnalysis = cloneNativeParticipantMap(c.MapAnalysis)
	next.RetainedStrategySelection = cloneNativeRetainedStrategySelection(c.RetainedStrategySelection)
	next.Strengths = cloneNativeStrengths(c.Strengths)
	if c.SourceRound != nil {
		round := *c.SourceRound
		next.SourceRound = &round
	}
	next.Genesis.InitialStrategy.Overlays = append([]string{}, c.Genesis.InitialStrategy.Overlays...)
	next.CurrentStrategy.Overlays = append([]string{}, c.CurrentStrategy.Overlays...)
	if c.Pending != nil {
		pending := *c.Pending
		pending.Payload = append(json.RawMessage(nil), c.Pending.Payload...)
		next.Pending = &pending
	}
	return &next
}

// Called only by actual identity birth, before publishing that identity. Pure
// preparation means another birth callback can reject without partial metadata.
func prepareBornNativeParticipantCursor(state State, identity NativePlayerIdentity, runtime *rules.RuntimeRules) (*NativeParticipantCursor, error) {
	if runtime == nil || runtime.NativeController == nil || runtime.NativeController.Version != rules.NativeParticipantLifecycleVersion {
		return nil, nil
	}
	nation := nationForID(&state, identity.NationID)
	if nation == nil || nation.NativeParticipant != nil {
		return nil, fmt.Errorf("native lifecycle requires an actual new source birth, not a cache/identity miss")
	}
	if identity.CreatedTurn != state.Phase.Turn {
		return nil, fmt.Errorf("native lifecycle is not actual current participant birth")
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return nil, err
	}
	initial, err := program.InitialStrategicPolicy(identity.PersonalityID)
	if err != nil {
		return nil, err
	}
	hash, err := NativePlayerIdentityHash(identity)
	if err != nil {
		return nil, err
	}
	cursor := &NativeParticipantCursor{Version: rules.NativeParticipantLifecycleVersion, PlayerID: identity.PlayerID, NativeIdentityHash: hash, Genesis: NativeParticipantGenesis{Turn: state.Phase.Turn, Revision: state.Revision, Sequence: state.EventSequence, InitialStrategy: initial}, Turn: state.Phase.Turn, Invocation: 1, Phase: NativeParticipantPhaseBegin, CurrentStrategy: initial}
	if runtime.NativeActorEventsVersion == rules.NativeActorEventsVersion {
		cursor.ActorEvents = &NativeActorEvents{}
	}
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		round := int32(0)
		cursor.SourceRound = &round
		if runtime.NativePlayerContactsVersion == rules.NativePlayerContactsVersion {
			contacts := uint32(0) // Player.cpp489, before any actual DoVision.
			cursor.ContactedPlayers = &contacts
		}
		cursor.Strengths = &NativeParticipantStrengths{Version: NativeParticipantStrengthsVersion, Records: []NativeStrengthRecord{}}
		freight := float64(0)
		cursor.GovernorNeededFreight = &freight
	}
	return cloneNativeParticipantCursor(cursor), nil
}

// A cursor admission verifies the mutable catalog once, then passes only its
// immutable program through nested read-only checks. Standalone validators
// resolve their own controller at their original lookup point. A read may reuse
// the verified program for its fixed runtime, but not across observations.
type nativeValidationCatalog struct {
	controller *rules.RuntimeNativeController
	verified   *rules.OriginalAIProgram
}

func validationCatalogForRuntime(runtime *rules.RuntimeRules) nativeValidationCatalog {
	if runtime == nil {
		return nativeValidationCatalog{}
	}
	return nativeValidationCatalog{controller: runtime.NativeController}
}

func (c nativeValidationCatalog) program() (*rules.OriginalAIProgram, error) {
	if c.verified != nil {
		return c.verified, nil
	}
	return c.controller.Program()
}

type nativeParticipantFrontier struct {
	identity    string
	genesisTurn int
	invocation  uint64
	round       int32
	hasRound    bool
}

// Scalar bindings for reference validation. Never retain a live cursor graph.
func nativeParticipantFrontierFor(state State, actor string, runtime *rules.RuntimeRules) (nativeParticipantFrontier, bool, error) {
	return participantFrontier(validatedParticipantCursor(state, actor, runtime))
}

func (read *participantValidationRead) frontier(actor string) (nativeParticipantFrontier, bool, error) {
	return participantFrontier(read.cursor(actor))
}
func participantFrontier(c *NativeParticipantCursor, e error) (nativeParticipantFrontier, bool, error) {
	if e != nil || c == nil {
		return nativeParticipantFrontier{}, false, e
	}
	v := nativeParticipantFrontier{identity: c.NativeIdentityHash, genesisTurn: c.Genesis.Turn, invocation: c.Invocation}
	if c.SourceRound != nil {
		v.hasRound = true
		v.round = *c.SourceRound
	}
	return v, true, nil
}
func nativeParticipantCursorFor(state State, actor string, runtime *rules.RuntimeRules) (*NativeParticipantCursor, error) {
	c, e := validatedParticipantCursor(state, actor, runtime)
	return cloneNativeParticipantCursor(c), e
}

// Borrowed only for immediate inspection by the scalar and owned readers.
func validatedParticipantCursor(state State, actor string, runtime *rules.RuntimeRules) (*NativeParticipantCursor, error) {
	catalog := validationCatalogForRuntime(runtime)
	return validatedParticipantCursorWithCatalog(state, actor, runtime, &catalog)
}

func validatedParticipantCursorWithCatalog(state State, actor string, runtime *rules.RuntimeRules, catalog *nativeValidationCatalog) (*NativeParticipantCursor, error) {
	player, known := playerByIDValue(state, actor)
	if !known {
		return nil, nil
	}
	nation := nationForID(&state, player.NationID)
	if nation == nil {
		return nil, nil
	}
	selected := runtime != nil && runtime.NativeController != nil && runtime.NativeController.Version == rules.NativeParticipantLifecycleVersion
	cursor := nation.NativeParticipant
	if cursor == nil {
		if selected {
			return nil, fmt.Errorf("native participant source lifecycle unavailable; no history backfill")
		}
		return nil, nil
	}
	if !selected || cursor.Version != rules.NativeParticipantLifecycleVersion || cursor.PlayerID != actor || cursor.Genesis.Turn < 1 || cursor.Genesis.Turn > state.Phase.Turn || cursor.Genesis.Revision < 0 || cursor.Genesis.Revision > state.Revision || cursor.Genesis.Sequence < 0 || cursor.Genesis.Sequence > state.EventSequence || cursor.Turn < cursor.Genesis.Turn || cursor.Turn > state.Phase.Turn || cursor.Invocation == 0 {
		return nil, fmt.Errorf("invalid/unpinned native participant source cursor")
	}
	if err := validateNativeActorEvents(state, cursor, runtime); err != nil {
		return nil, err
	}
	if cursor.ContactedPlayers != nil && (runtime.NativePlayerContactsVersion != rules.NativePlayerContactsVersion || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= rules.OriginalMaxPlayers || *cursor.ContactedPlayers&(uint32(1)<<uint(*player.NativeIndex)) != 0) {
		return nil, fmt.Errorf("unbound/self source contact bits")
	}
	if cursor.SourceRound != nil {
		if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || *cursor.SourceRound < 0 {
			return nil, fmt.Errorf("unbound/invalid native actor source round")
		}
	} else if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		return nil, ErrNativeSourceFrameUnavailable
	}
	identity, err := nativeIdentityFor(state, actor, runtime)
	if err != nil || identity == nil {
		return nil, fmt.Errorf("native participant actual identity unavailable: %v", err)
	}
	hash, err := NativePlayerIdentityHash(*identity)
	if err != nil || hash != cursor.NativeIdentityHash || identity.CreatedTurn != cursor.Genesis.Turn {
		return nil, fmt.Errorf("native participant actual birth identity rebound")
	}
	program, err := catalog.program()
	if err != nil {
		return nil, err
	}
	expected, err := program.InitialStrategicPolicy(identity.PersonalityID)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(expected, cursor.Genesis.InitialStrategy) {
		return nil, fmt.Errorf("native participant immutable constructor policy changed")
	}
	if err := validateNativePlayerArmyBegin(state, cursor, runtime); err != nil {
		return nil, err
	}
	if err := validateNativeGovernorDemand(state, cursor, runtime); err != nil {
		return nil, err
	}
	if err := validateNativeGovernorTrade(state, cursor, runtime); err != nil {
		return nil, err
	}
	catalog.verified = program
	if err := validateNativeParticipantMapWithCatalog(state, cursor, *catalog); err != nil {
		return nil, err
	}
	if err := validateNativeStrengths(state, cursor, program); err != nil {
		return nil, err
	}
	if err := validateNativeCountryCursor(state, cursor, *catalog); err != nil {
		return nil, err
	}
	return cursor, nil
}
func OwnNativeParticipantCursor(state State, actor string) (*NativeParticipantCursor, error) {
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	return nativeParticipantCursorFor(state, actor, runtime)
}
func (i *Inspector) OwnNativeParticipantCursor(actor string) (*NativeParticipantCursor, error) {
	if i == nil {
		return nil, nil
	}
	return nativeParticipantCursorFor(i.state, actor, i.runtime)
}
func validateNativeParticipantCursors(state State, admitted ...*rules.RuntimeRules) error {
	scan := participantScan(&state, admitted)
	return scan.validateParticipantCursors()
}

func (scan *participantValidationRead) validateParticipantCursors() error {
	state := *scan.state
	for _, nation := range state.Nations {
		if nation.NativeParticipant == nil {
			continue
		}
		if err := scan.loadRuntime(); err != nil {
			return err
		}
		owner, exists := playerByIDValue(state, nation.NativeParticipant.PlayerID)
		if !exists || owner.NationID != nation.ID {
			return fmt.Errorf("native participant source cursor has foreign nation namespace")
		}
		cursor, err := scan.cursor(nation.NativeParticipant.PlayerID)
		if err != nil {
			return err
		}
		if cursor == nil {
			return fmt.Errorf("orphan native participant source cursor")
		}
	}
	return nil
}
