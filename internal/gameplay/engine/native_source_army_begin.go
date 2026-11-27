package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeArmyBeginVersion = "ctp2-source-army-begin-v1"

// Genuine ArmyData constructor fields. Absent old state is unknown. The
// executed bit is cleared by actual BeginTurn, not inferred from movement.
type NativeArmyBeginFlags struct {
	Entrench         *NativeSourceEntrench `json:"entrench,omitempty"`
	Version          string                `json:"version"`
	ExecutedThisTurn bool                  `json:"executed_this_turn"`
	Pirating         bool                  `json:"pirating"`
	LaunchTileID     string                `json:"launch_tile_id,omitempty"`
	InSpace          bool                  `json:"in_space"`
}

func (p *NativeArmyBeginFlags) UnmarshalJSON(raw []byte) error {
	type plain NativeArmyBeginFlags
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.Version != nativeArmyBeginVersion {
		return fmt.Errorf("unknown source army Begin fields")
	}
	*p = NativeArmyBeginFlags(next)
	return nil
}

// Actual Player::BeginTurnUnits clears these scalars before queuing units and
// reverse-order armies. ArmyData::BeginTurn then ORs sea ability and adds actual
// empty cargo slots. This is numeric history, never a completion/admission flag.
type NativePlayerArmyBegin struct {
	SeaTab        bool                           `json:"sea_tab"`
	CargoCapacity int64                          `json:"cargo_capacity"`
	Reset         NativeSourceCallbackReference  `json:"reset"`
	LastArmy      *NativeSourceCallbackReference `json:"last_army,omitempty"`
}

func (p *NativePlayerArmyBegin) UnmarshalJSON(raw []byte) error {
	type plain NativePlayerArmyBegin
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.CargoCapacity < 0 {
		return fmt.Errorf("negative source player cargo capacity")
	}
	*p = NativePlayerArmyBegin(next)
	return nil
}
func cloneNativePlayerArmyBegin(p *NativePlayerArmyBegin) *NativePlayerArmyBegin {
	if p == nil {
		return nil
	}
	v := *p
	v.LastArmy = copyMapValue(p.LastArmy)
	return &v
}
func validateNativePlayerArmyBegin(state State, cursor *NativeParticipantCursor, runtime *rules.RuntimeRules) error {
	p := cursor.ArmyBegin
	if p == nil {
		return nil
	}
	if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || cursor.SourceRound == nil || p.CargoCapacity < 0 {
		return ErrNativeSourceFrameUnavailable
	}
	for i, ref := range []*NativeSourceCallbackReference{&p.Reset, p.LastArmy} {
		if ref == nil {
			continue
		}
		kind, callback := NativeSourceEventBeginTurn, NativeSourceCallbackPlayerBegin
		if i == 1 {
			kind, callback = NativeSourceEventBeginArmy, NativeSourceCallbackBeginArmy
		}
		if ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.Actor != cursor.PlayerID || ref.EventActor != cursor.PlayerID || ref.EventKind != kind || ref.Callback != callback || ref.FrameStage != NativeSourceStageCallback || ref.FrameTurn < cursor.Genesis.Turn || ref.FrameTurn > state.Phase.Turn || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.FrameGeneration == 0 || ref.EventSerial == 0 || ref.ParticipantInvocation == 0 {
			return fmt.Errorf("unbound player army Begin scalar")
		}
		if err := validateNativeAllCitiesReferenceHistory(state.NativeSourceTurn, runtime, cursor, ref); err != nil {
			return err
		}
	}
	if p.LastArmy == nil && (p.SeaTab || p.CargoCapacity != 0) {
		return fmt.Errorf("army contribution lacks actual producer")
	}
	if p.LastArmy != nil && (p.LastArmy.PlayerRound != p.Reset.PlayerRound || p.LastArmy.EventSerial <= p.Reset.EventSerial || p.LastArmy.FrameGeneration <= p.Reset.FrameGeneration) {
		return fmt.Errorf("army contribution precedes player reset")
	}
	return nil
}

// CountMovementTypeSea and GetCargo use actual direct members, source movement
// bits, raw unit CargoData and physical direct cargo, not domains/class labels.
func sourceArmyBeginFacts(state State, event NativeSourceEvent, runtime *rules.RuntimeRules) (bool, int64, error) {
	if event.Kind != NativeSourceEventBeginArmy || !nativeSourcePlayerScriptsExclude(runtime, "BeginTurnArmy") {
		return false, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	army, known := armyByID(&state, event.SubjectID)
	if !known || army.OwnerID != event.Actor || army.NativeBegin == nil || army.NativeBegin.Version != nativeArmyBeginVersion || army.NativeBegin.Pirating || len(army.UnitIDs) == 0 {
		return false, 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, route := range state.TradeRoutes {
		if route.PiratingArmyID == army.ID {
			return false, 0, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	var sea bool
	var capacity int64
	for _, id := range army.UnitIDs {
		u, known := unitByID(state, id)
		if !known || u.OwnerID != event.Actor || u.ArmyID != army.ID || u.TransportID != "" || u.InSpace != army.NativeBegin.InSpace || u.InSpace && !sourceOrbitalMember(state, *u, army) {
			return false, 0, ErrNativeSourceTurnCallbacksUnavailable
		}
		d, known := runtime.Unit(u.TypeID)
		if !known || d.Mobility == nil || u.CargoCapacity != d.TransportCapacity {
			return false, 0, ErrNativeSourceTurnCallbacksUnavailable
		}
		sea = sea || d.Mobility.Movement&rules.NativeMoveSea != 0
		used := 0
		if u.CargoCapacity > 0 {
			row, known := physicalCargoRow(state.NativePhysicalOrder, u.ID)
			if !known {
				return false, 0, ErrNativePhysicalOrderUnknown
			}
			used = len(state.NativePhysicalOrder.Cargo[row].UnitIDs)
		}
		if used > d.TransportCapacity || d.TransportCapacity < 0 {
			return false, 0, ErrNativePhysicalOrderUnknown
		}
		delta := int64(d.TransportCapacity - used)
		if capacity > math.MaxInt64-delta {
			return false, 0, fmt.Errorf("source cargo capacity overflow")
		}
		capacity += delta
	}
	return sea, capacity, nil
}
func nativeSourceArmyBeginInputs(state State, event NativeSourceEvent, runtime *rules.RuntimeRules) error {
	_, _, err := sourceArmyBeginFacts(state, event, runtime)
	if err != nil {
		return err
	}
	cursor, err := nativeParticipantCursorFor(state, event.Actor, runtime)
	if err != nil {
		return err
	}
	if cursor == nil || cursor.ArmyBegin == nil || cursor.SourceRound == nil || cursor.ArmyBegin.Reset.PlayerRound != *cursor.SourceRound {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return validateNativePlayerArmyBegin(state, cursor, runtime)
}
func (s *nativeSourceResolutionSession) runArmyBeginEvent(read callbackInputRead) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	p := s.state.NativeSourceTurn.Events
	if p.Current == nil || p.Current.Kind != NativeSourceEventBeginArmy || p.Current.Actor != s.actor {
		return ErrNativeSourceFrameUnavailable
	}
	if err := nativeSourceArmyBeginInputs(*s.state, *p.Current, s.runtime); err != nil {
		return err
	}
	ref, err := read.reference(s, NativeSourceCallbackBeginArmy)
	if err != nil {
		return err
	}
	sea, capacity, err := sourceArmyBeginFacts(*s.state, *p.Current, s.runtime)
	if err != nil {
		return err
	}
	fork := s.cloneTrial
	// Inspect a raw write set only inside the locked synchronous scope. A
	// borrowed reference poll may already have changed/removed the raw army.
	if s.canUseActorSavepoint() {
		armyInput, known := armyByID(s.state, p.Current.SubjectID)
		// Orbital reentry/death changes physical cell membership.
		if known && armyInput.NativeBegin != nil && !armyInput.NativeBegin.InSpace {
			fork = s.cloneTileReadTrial
		}
	}
	trial, err := fork()
	if err != nil {
		return err
	}
	army, _ := armyByID(trial.state, p.Current.SubjectID)
	flags := *army.NativeBegin
	flags.ExecutedThisTurn = false
	army.NativeBegin = &flags
	cursor, err := nativeParticipantCursorFor(*trial.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
	cursor.ArmyBegin = cloneNativePlayerArmyBegin(cursor.ArmyBegin)
	if cursor.ArmyBegin.CargoCapacity > math.MaxInt64-capacity {
		return fmt.Errorf("source player cargo overflow")
	}
	cursor.ArmyBegin.CargoCapacity += capacity
	cursor.ArmyBegin.SeaTab = cursor.ArmyBegin.SeaTab || sea
	cursor.ArmyBegin.LastArmy = &ref
	// The getter returns an OWNED snapshot. Publish it back into this private
	// trial's nation; changing the getter result alone would lose real sums.
	nation := nationForID(trial.state, nationForPlayer(*trial.state, s.actor))
	if nation == nil {
		return ErrNativeSourceFrameUnavailable
	}
	nation.NativeParticipant = cursor
	if flags.InSpace {
		if !nativeSourceScriptsExcludeEvent(s.runtime, "Reentry") {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		err := advanceSourceOrbitalArmy(trial.ctx, trial.state, army)
		if err == errReentryCityLost {
			err = trial.killFailedReentry(army, ref)
		}
		if err != nil {
			return err
		}
	}
	if err := trial.finishOwnedEvent(); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

// Shared source Player Begin reset, used only by the actual PlayerBegin body.
func resetNativeSourceArmyBegin(ctx context.Context, state *State, ref NativeSourceCallbackReference, check playerBeginReferenceCheck) error {
	if ctx == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := check(*state, ref); err != nil {
		return err
	}
	n := nationForID(state, nationForPlayer(*state, ref.Actor))
	if n == nil || n.NativeParticipant == nil {
		return ErrNativeSourceFrameUnavailable
	}
	n.NativeParticipant = cloneNativeParticipantCursor(n.NativeParticipant)
	n.NativeParticipant.ArmyBegin = &NativePlayerArmyBegin{Reset: ref}
	return nil
}
