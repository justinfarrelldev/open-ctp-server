package engine

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeDiplomaticPiracyVersion = "ctp2-source-diplomatic-piracy-v1"

// Sole source m_piracyHistory. Absent old history is UNKNOWN, not reconstructed
// from today's routes. Historical endpoints need not remain live cities.
type NativeDiplomaticPiracyHistory struct {
	Version  string                         `json:"version"`
	Callback *NativeSourceCallbackReference `json:"callback,omitempty"`
	Events   []NativeDiplomaticPiracyEvent  `json:"events"`
}
type NativeDiplomaticPiracyEvent struct {
	SourceCityID      string `json:"source_city_id"`
	DestinationCityID string `json:"destination_city_id"`
	PiratingPlayerID  string `json:"pirating_player_id"`
	AccumulatedEvents int32  `json:"accumulated_events"`
	LastRound         int32  `json:"last_round"`
}
type nativePiracyKey struct{ source, destination, pirate string }

func nativePiracyEventKey(event NativeDiplomaticPiracyEvent) nativePiracyKey {
	return nativePiracyKey{event.SourceCityID, event.DestinationCityID, event.PiratingPlayerID}
}
func (p *NativeDiplomaticPiracyHistory) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticPiracyHistory
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeDiplomaticPiracyHistory(next)
	return nil
}
func (p *NativeDiplomaticPiracyEvent) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticPiracyEvent
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeDiplomaticPiracyEvent(next)
	return nil
}
func cloneNativeDiplomaticPiracy(p *NativeDiplomaticPiracyHistory) *NativeDiplomaticPiracyHistory {
	if p == nil {
		return nil
	}
	next := *p
	next.Callback = copyMapValue(p.Callback)
	if p.Events != nil {
		next.Events = append([]NativeDiplomaticPiracyEvent{}, p.Events...)
	}
	return &next
}
func validateNativeDiplomaticPiracy(state State, row NativeDiplomaticParticipant) error {
	p := row.Piracy
	if p == nil {
		return nil
	}
	player, known := playerByIDValue(state, row.PlayerID)
	if !known {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	nation := nationForID(&state, player.NationID)
	if nation == nil || nation.NativeParticipant == nil || nation.NativeParticipant.SourceRound == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	if p.Version != NativeDiplomaticPiracyVersion || p.Events == nil || len(p.Events) > MaxNativeSourceEvents {
		return fmt.Errorf("invalid source piracy history envelope")
	}
	if p.Callback == nil {
		if len(p.Events) != 0 {
			return fmt.Errorf("piracy events without actual source callback")
		}
		return nil
	}
	ref := p.Callback
	if row.LastCallback == nil || ref.FrameGeneration > row.LastCallback.FrameGeneration || ref.PlayerRound > *nation.NativeParticipant.SourceRound {
		return fmt.Errorf("piracy history exceeds actual source callback chronology")
	}
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	if !known || ref.Callback != NativeSourceCallbackDiplomatPiracy || ref.CallbackOrdinal != ordinal || ref.EventKind != NativeSourceEventBeginTurn || ref.EventActor != row.PlayerID || ref.Actor != row.PlayerID || ref.Version != rules.NativeSourceEventsVersion || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 || ref.NativeIdentityHash != row.NativeIdentityHash || ref.RulesHash != state.Rules.ContentHash || state.NativeDiplomacy == nil || ref.ProgramHash != state.NativeDiplomacy.CatalogHash || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || ref.FrameGeneration == 0 || ref.FrameGeneration > state.NativeSourceTurn.Generation || ref.EventSerial == 0 || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > row.Invocation || ref.FrameTurn < row.BirthTurn || ref.FrameTurn > row.Turn || ref.PlayerRound < 1 {
		return fmt.Errorf("unbound source piracy callback history")
	}
	seen := map[nativePiracyKey]bool{}
	for _, event := range p.Events {
		_, known := playerByIDValue(state, event.PiratingPlayerID)
		key := nativePiracyEventKey(event)
		if !physicalBodyToken(event.SourceCityID) || !physicalBodyToken(event.DestinationCityID) || !known || event.PiratingPlayerID == row.PlayerID || event.AccumulatedEvents < 1 || event.LastRound < 1 || event.LastRound > ref.PlayerRound || seen[key] {
			return fmt.Errorf("invalid source piracy event")
		}
		seen[key] = true
	}
	return nil
}

// A detected independent public member can disclose this army's owner. Merely
// knowing an own route's pirate army handle does NOT license its hidden owner,
// cargo/manifest, roster or another country's diplomatic cache.
func observedNativePirateOwner(ctx context.Context, state State, actor, armyID string, visible map[string]bool) (string, error) {
	if ctx == nil {
		return "", ErrNativeSourceFrameUnavailable
	}
	owner := ""
	for _, unit := range state.Units {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if unit.ArmyID != armyID || unit.TransportID != "" || !visible[unit.TileID] || !MovementUnitVisible(state, actor, visible, unit) {
			continue
		}
		if owner != "" && owner != unit.OwnerID {
			return "", fmt.Errorf("public pirate army has inconsistent owners")
		}
		owner = unit.OwnerID
	}
	return owner, nil
}

// ComputeTradeRoutePiracyRisk4824+: strict source-round expiry, own city/source
// route order, one GOLD event per pirated route, tuple counters and push_front.
// Missing relevant history/attribution/strategy is UNAVAILABLE. No callback prefix
// is published; even earlier known routes/pruning stay private on late unknown.
func (session *nativeSourceResolutionSession) tryCompletePiracy() (bool, error) {
	if err := session.check(); err != nil {
		return false, err
	}
	state, runtime, ctx, actor := session.state, session.runtime, session.ctx, session.actor
	ref, err := CurrentNativeSourceCallbackReference(*state, actor, NativeSourceCallbackDiplomatPiracy)
	if err != nil {
		return false, err
	}
	if err := validateNativeDiplomaticParticipants(*state); err != nil {
		return false, err
	}
	candidate := *state
	candidate.NativeDiplomacy = cloneNativeDiplomacyState(state.NativeDiplomacy)
	row := nativeDiplomaticParticipantFor(&candidate, actor)
	if row == nil {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	if row.Piracy == nil {
		return false, nil
	}
	if row.Piracy.Callback != nil && row.Piracy.Callback.EventSerial == ref.EventSerial && row.Piracy.Callback.ParticipantInvocation == ref.ParticipantInvocation {
		return false, fmt.Errorf("source piracy callback already applied")
	}
	if row.Core.CacheGeneration == math.MaxUint64 {
		return false, fmt.Errorf("diplomatic cache generation exhausted")
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return false, err
	}
	policy := nativePiracyPolicy{
		memory: func() (int64, bool, error) {
			cursor, err := nativeParticipantCursorFor(candidate, actor, runtime)
			if err != nil || cursor == nil {
				return 0, false, ErrNativeDiplomaticParticipantUnavailable
			}
			_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
			if err != nil {
				return 0, false, err
			}
			raw, present := strategy.Scalar("PiracyMemoryTurns")
			if !present {
				return 0, false, nil
			}
			value, err := strconv.ParseInt(raw, 10, 32)
			return value, true, err
		},
		cost: func(pirate string) (int64, bool, error) {
			peer := diplomacy.ParticipantPeerFor(&row.Core, pirate)
			if peer == nil {
				return 0, false, ErrNativeDiplomaticParticipantUnavailable
			}
			policy, err := program.Diplomacy(peer.PolicyID)
			if err != nil {
				return 0, false, err
			}
			raw, present := policy.Scalar("PerRoutePiracyRegardCost")
			if !present {
				return 0, false, nil
			}
			value, err := strconv.ParseInt(raw, 10, 32)
			return value, true, err
		},
	}
	complete, err := computeNativePiracyRoutes(ctx, candidate, row, ref.PlayerRound, runtime, policy)
	if err != nil || !complete {
		return false, err
	}
	row.Piracy.Callback = copyMapValue(&ref)
	row.Core.CacheGeneration++
	row.Core.Phase = string(ref.Callback)
	row.LastCallback = copyMapValue(&ref)
	row.Turn = ref.FrameTurn
	row.Invocation = ref.ParticipantInvocation
	if err := validateNativeDiplomaticParticipants(candidate); err != nil {
		return false, err
	}
	if err := enterNativeSourceCallback(&candidate, NativeSourceCallbackDiplomatRegard); err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	state.NativeDiplomacy, state.NativeSourceTurn = candidate.NativeDiplomacy, candidate.NativeSourceTurn
	return true, nil
}
