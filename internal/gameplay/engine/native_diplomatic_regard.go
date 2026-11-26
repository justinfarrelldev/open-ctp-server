package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// tryCompleteRegard atomically joins the owned pinned-wonder mechanical result,
// attributed peer influences, and own old-policy/base/decay writer. Missing
// relevant source data leaves this callback unavailable without partial writes.
func (session *nativeSourceResolutionSession) tryCompleteRegard() (bool, error) {
	if err := session.check(); err != nil {
		return false, err
	}
	state, ctx, actor := session.state, session.ctx, session.actor
	ref, err := CurrentNativeSourceCallbackReference(*state, actor, NativeSourceCallbackDiplomatRegard)
	if err != nil {
		return false, err
	}
	row := nativeDiplomaticParticipantFor(state, actor)
	if row == nil {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	own, known := playerByIDValue(*state, actor)
	if !known || own.NativeIndex == nil {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	if *own.NativeIndex > 0 && row.Self == nil {
		return false, nil
	}
	cohort, err := nativeDiplomaticParticipantCohort(*state)
	if err != nil {
		return false, err
	}
	recipients := []string{}
	for _, other := range cohort {
		if *other.NativeIndex > 0 && other.Lifecycle == PlayerActive {
			contact, err := nativeSourceHasContactWith(ctx, *state, actor, other.ID, session.runtime)
			if errors.Is(err, errNativeWonderEffectUnavailable) {
				return false, nil
			}
			if err != nil {
				return false, err
			}
			if contact {
				recipients = append(recipients, other.ID)
			}
		}
	}
	candidate := *state
	if len(recipients) != 0 {
		amount, err := nativeSourceWonderRegardValue(ctx, *state, actor, session.runtime)
		if errors.Is(err, errNativeWonderEffectUnavailable) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if amount != 0 {
			for _, recipient := range recipients {
				if err := logNativeSourceWonderInfluence(ctx, &candidate, ref, recipient, amount); err != nil {
					return false, err
				}
			}
		}
	}
	if err := RecomputeNativeDiplomaticOwnRegardCaches(ctx, &candidate, ref); err != nil {
		return false, err
	}
	// Attributes precedes this real writer. Recheck contacted-human UNKNOWN
	// consumer independence against the new regard before publishing it.
	if own.Controller == ControllerHuman && row.Attributes != nil &&
		row.Attributes.Callback.Callback == NativeSourceCallbackDiplomatAttributes &&
		row.Attributes.Callback.EventSerial == ref.EventSerial &&
		row.Attributes.Callback.ParticipantInvocation == ref.ParticipantInvocation &&
		row.Attributes.Callback.PlayerRound == ref.PlayerRound {
		for _, peer := range nativeDiplomaticParticipantFor(&candidate, actor).Core.Peers {
			if peer.WarDesire.Known {
				continue
			}
			contact, err := nativeSourceHasContactWith(ctx, candidate, actor, peer.PlayerID, session.runtime)
			if err != nil {
				return false, err
			}
			if contact {
				independent, err := nativeSourceContactedIdleHumanWarUncertaintyIrrelevant(ctx, candidate, actor)
				if err != nil || !independent {
					return false, err
				}
				break
			}
		}
	}
	if err := enterNativeSourceCallback(&candidate, NativeSourceCallbackDiplomatPreparePolicies); err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	state.NativeDiplomacy, state.NativeSourceTurn = candidate.NativeDiplomacy, candidate.NativeSourceTurn
	return true, nil
}

// RecomputeNativeDiplomaticOwnRegardCaches is the OWN numeric section of
// Diplomat::RecomputeRegard, after its wonder-regard emission section. It uses
// the old per-peer diplomacy policy, before NextStrategic/NextDiplomatic. It
// neither emits cross-participant wonder events nor completes this callback.
func RecomputeNativeDiplomaticOwnRegardCaches(ctx context.Context, s *State, ref NativeSourceCallbackReference) error {
	if ctx == nil || s == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s, ref, NativeSourceCallbackDiplomatRegard, ref.Actor); err != nil {
		return err
	}
	clock, err := CurrentNativeSourceClock(*s)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceClock(*s, clock, NativeSourceCallbackDiplomatRegard, ref.Actor); err != nil {
		return err
	}
	runtime, err := readOnlyRuntimeForState(*s)
	if err != nil {
		return err
	}
	if !nativeDiplomaticParticipantSelected(runtime) || s.NativeDiplomacy == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	if err := validateNativeDiplomaticParticipants(*s); err != nil {
		return err
	}
	candidate := *s
	candidate.NativeDiplomacy = cloneNativeDiplomacyState(s.NativeDiplomacy)
	row := nativeDiplomaticParticipantFor(&candidate, ref.Actor)
	if row == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	if row.LastCallback != nil && reflect.DeepEqual(*row.LastCallback, ref) {
		return fmt.Errorf("own diplomatic regard callback already applied")
	}
	if row.Core.CacheGeneration == math.MaxUint64 {
		return fmt.Errorf("diplomatic cache generation exhausted")
	}
	p, err := runtime.NativeController.Program()
	if err != nil {
		return err
	}
	if err := recomputeNativeDiplomaticOwnRegard(ctx, candidate, row, clock.PlayerRound(), p, func(peer string) (bool, error) {
		return nativeSourceHasContactWith(ctx, candidate, ref.Actor, peer, runtime)
	}); err != nil {
		return err
	}
	if err := recomputeNativeDiplomaticSelf(ctx, candidate, row, ref, p); err != nil {
		return err
	}
	row.Core.CacheGeneration++
	row.Core.Phase = string(ref.Callback)
	row.Turn = ref.FrameTurn
	row.Invocation = ref.ParticipantInvocation
	row.LastCallback = copyMapValue(&ref)
	if err := validateNativeDiplomaticParticipants(candidate); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.NativeDiplomacy = candidate.NativeDiplomacy
	return nil
}

func recomputeNativeDiplomaticOwnRegard(ctx context.Context, s State, row *NativeDiplomaticParticipant, round int32, p *rules.OriginalAIProgram, contactWith func(string) (bool, error)) error {
	if err := diplomacy.ValidateContext(ctx); err != nil {
		return err
	}
	if row == nil || p == nil || round < 0 || contactWith == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	core := diplomacy.CloneParticipantCore(row.Core)
	for _, peer := range core.Peers {
		if err := ctx.Err(); err != nil {
			return err
		}
		other, known := playerByIDValue(s, peer.PlayerID)
		if !known || other.NativeIndex == nil {
			return ErrNativeDiplomaticParticipantUnavailable
		}
		if *other.NativeIndex == 0 || other.Lifecycle != PlayerActive {
			continue
		}
		contact, err := contactWith(peer.PlayerID)
		if err != nil {
			return err
		}
		if !contact {
			continue
		}
		policy, err := p.Diplomacy(peer.PolicyID)
		if err != nil {
			return err
		}
		decays, err := diplomacy.OriginalDiplomaticRegardDecays(policy)
		if err != nil {
			return err
		}
		active := func(kind string) bool { return NativeDiplomaticPactActive(s, row.PlayerID, peer.PlayerID, kind) }
		base := diplomacy.BaseDiplomaticRegard(diplomacy.DiplomaticTreaties{Alliance: active("alliance"), MilitaryPact: active("military-pact"), ResearchPact: active("research-pact"), TradePact: active("trade"), Peace: active("peace")})
		core, err = diplomacy.RecomputeParticipantRegard(ctx, core, peer.PlayerID, diplomacy.DiplomaticRegardRecompute{Round: int64(round), Decay: true, Base: base, Decays: decays})
		if err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	row.Core = core
	return nil
}
