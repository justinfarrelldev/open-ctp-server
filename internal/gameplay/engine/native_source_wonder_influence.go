package engine

import (
	"context"
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// logNativeSourceWonderInfluence is a private source-event writer, not a callback
// completion or admission. The selected emitter's actual source date is used;
// neither the recipient cursor nor its own callback/cache phase is advanced.
// Production Regard supplies amount from nativeSourceWonderRegardValue on its
// actual owned trial and publishes all recipients plus its own decay atomically.
// amount remains a numeric input, NOT supplier completion evidence by itself.
// This section is deliberately not an ordinary command or public provider.
func logNativeSourceWonderInfluence(ctx context.Context, s *State, ref NativeSourceCallbackReference, receiver string, amount int64) error {
	if ctx == nil || s == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s, ref, NativeSourceCallbackDiplomatRegard, ref.Actor); err != nil {
		return err
	}
	if err := validateNativeDiplomaticParticipants(*s); err != nil {
		return err
	}
	peer, ok := playerByIDValue(*s, receiver)
	if !ok || peer.NativeIndex == nil || *peer.NativeIndex <= 0 || peer.Lifecycle != PlayerActive {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	runtime, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	contact, err := nativeSourceHasContactWith(ctx, *s, ref.Actor, receiver, runtime)
	if err != nil {
		return err
	}
	if !contact {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	if amount < math.MinInt32 || amount > math.MaxInt32 {
		return fmt.Errorf("source wonder regard signed32 overflow")
	}
	if amount == 0 {
		return nil
	}
	original := nativeDiplomaticParticipantFor(s, receiver)
	if original == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	if original.LastWonderInfluence != nil && reflect.DeepEqual(*original.LastWonderInfluence, ref) {
		return fmt.Errorf("source wonder influence already applied")
	}
	inputCore := original.Core
	if receiver == ref.Actor {
		if original.Self == nil {
			return ErrNativeDiplomaticParticipantUnavailable
		}
		if original.Self.LastInfluence != nil && reflect.DeepEqual(*original.Self.LastInfluence, ref) {
			return fmt.Errorf("source self wonder influence already applied")
		}
		inputCore = original.Self.Core
	}
	core, err := diplomacy.LogParticipantRegard(ctx, inputCore, ref.Actor, diplomacy.RegardDiplomacy, int64(ref.PlayerRound), amount, 1, "REGARD_EVENT_WONDER")
	if err != nil {
		return err
	}
	candidate := *s
	candidate.NativeDiplomacy = cloneNativeDiplomacyState(s.NativeDiplomacy)
	target := nativeDiplomaticParticipantFor(&candidate, receiver)
	if receiver == ref.Actor {
		target.Self.Core = core
		target.Self.LastInfluence = copyMapValue(&ref)
	} else {
		target.Core = core
		target.LastWonderInfluence = copyMapValue(&ref)
	}
	if err := validateNativeDiplomaticParticipants(candidate); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.NativeDiplomacy = candidate.NativeDiplomacy
	return nil
}

func validateNativeSourceWonderInfluence(s State, row NativeDiplomaticParticipant) error {
	return validateNativeSourceWonderInfluenceReference(s, row, row.LastWonderInfluence, false)
}
func validateNativeSourceWonderInfluenceReference(s State, row NativeDiplomaticParticipant, ref *NativeSourceCallbackReference, self bool, admitted ...*rules.RuntimeRules) error {
	if ref == nil {
		return nil
	}
	runtime, err := nativeValidationRuntime(s, admitted)
	if err != nil {
		return err
	}
	if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return ErrNativeSourceFrameUnavailable
	}
	emitter := nativeDiplomaticParticipantFor(&s, ref.Actor)
	if emitter == nil || (ref.Actor == row.PlayerID) != self || ref.Actor != ref.EventActor || ref.NativeIdentityHash != emitter.NativeIdentityHash || ref.RulesHash != s.NativeDiplomacy.RulesHash || ref.ProgramHash != s.NativeDiplomacy.CatalogHash || ref.Version != rules.NativeSourceEventsVersion || ref.EventKind != NativeSourceEventBeginTurn || ref.Callback != NativeSourceCallbackDiplomatRegard || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 {
		return fmt.Errorf("unbound source wonder influence")
	}
	cursor, err := OwnNativeParticipantCursor(s, ref.Actor)
	if err != nil {
		return err
	}
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	if cursor == nil || cursor.SourceRound == nil || !known || ordinal != ref.CallbackOrdinal || ref.PlayerRound < 0 || ref.PlayerRound > *cursor.SourceRound || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation || ref.FrameTurn < emitter.BirthTurn || ref.FrameTurn < row.BirthTurn || ref.FrameTurn > s.Phase.Turn || s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || ref.FrameGeneration == 0 || ref.FrameGeneration > s.NativeSourceTurn.Generation || ref.EventSerial == 0 || ref.EventSerial >= s.NativeSourceTurn.Events.NextSerial {
		return fmt.Errorf("impossible source wonder influence frontier")
	}
	return nil
}

// An incoming source event changes only the influence list before the recipient
// begins. Do not loosen constructor trust, policy, cache basis or clock checks.
func validateNativeDiplomaticUnbegunCore(row NativeDiplomaticParticipant) error {
	if row.LastWonderInfluence == nil {
		return diplomacy.ValidateParticipantConstructorCore(context.Background(), row.Core)
	}
	keys := make([]string, len(row.Core.Peers))
	for n := range keys {
		keys[n] = row.Core.Peers[n].PlayerID
	}
	literal, err := diplomacy.NewParticipantCore(keys)
	if err != nil {
		return err
	}
	stripped := diplomacy.CloneParticipantCore(row.Core)
	for n := range stripped.Peers {
		influences := stripped.Peers[n].Influences
		if influences.LastDecayRound != literal.Peers[n].Influences.LastDecayRound {
			return fmt.Errorf("unbegun recipient influence decay changed")
		}
		for _, bucket := range influences.Buckets {
			if bucket.Category != diplomacy.RegardDiplomacy || bucket.Event.Duration != 1 || bucket.Event.Explanation != "REGARD_EVENT_WONDER" || bucket.Event.Delta == 0 {
				return fmt.Errorf("unbegun recipient contains non-wonder influence")
			}
		}
		stripped.Peers[n].Influences = literal.Peers[n].Influences
	}
	if err := diplomacy.ValidateParticipantConstructorCore(context.Background(), stripped); err != nil {
		return err
	}
	checked := diplomacy.CloneParticipantCore(row.Core)
	checked.CacheGeneration = 1
	checked.Phase = "source-influence-validation"
	return diplomacy.ValidateParticipantCore(context.Background(), checked, int64(row.LastWonderInfluence.PlayerRound))
}
