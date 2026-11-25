package engine

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Shared ordinary-mechanics query. No foreign technology or wonder inventory
// is projected to a planner; only this actor's actual contact/embassy predicate.
// Self contact is intentionally TRUE (Player.cpp9762); foreign-only consumers
// must separately exclude self rather than falsifying the underlying getter.
func nativeSourceHasContactWith(ctx context.Context, state State, actor, target string, runtime *rules.RuntimeRules) (bool, error) {
	if ctx == nil {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if _, known := playerByIDValue(state, actor); !known {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	other, known := playerByIDValue(state, target)
	if !known || other.Lifecycle != PlayerActive {
		return false, nil
	}
	if actor == target {
		return true, nil
	}
	if runtime != nil && runtime.NativePlayerContactsVersion == rules.NativePlayerContactsVersion {
		own, err := nativeParticipantCursorFor(state, actor, runtime)
		if err != nil {
			return false, err
		}
		peer, err := nativeParticipantCursorFor(state, target, runtime)
		if err != nil {
			return false, err
		}
		player, _ := playerByIDValue(state, actor)
		if own == nil || peer == nil || player.NativeIndex == nil || other.NativeIndex == nil {
			return false, ErrNativeDiplomaticParticipantUnavailable
		}
		// Mutual constructor/contact history, NOT a legacy relation boolean.
		if own.ContactedPlayers != nil && peer.ContactedPlayers != nil && *own.ContactedPlayers&(uint32(1)<<uint(*other.NativeIndex)) != 0 && *peer.ContactedPlayers&(uint32(1)<<uint(*player.NativeIndex)) != 0 {
			return true, nil
		}
		embassy, err := nativeSourceHasEmbassyWith(ctx, state, actor, target, runtime)
		if err != nil || embassy {
			return embassy, err
		}
		if own.ContactedPlayers == nil || peer.ContactedPlayers == nil {
			return false, ErrNativeDiplomaticParticipantUnavailable
		}
		return false, nil
	}
	// Unselected numerical compatibility fixture; no source-event admission.
	relation := relationForPlayers(state, actor, target)
	if relation != nil && relation.Contact {
		return true, nil
	}
	return nativeSourceHasEmbassyWith(ctx, state, actor, target, runtime)
}
func nativeSourceHasEmbassyWith(ctx context.Context, state State, actor, target string, runtime *rules.RuntimeRules) (bool, error) {
	close, err := nativeSourceOwnedWonderFlag(ctx, state, target, "CloseEmbassies", runtime)
	if err != nil {
		return false, err
	}
	if close {
		return false, nil
	}
	own := nationForID(&state, nationForPlayer(state, actor))
	targetNation := nationForPlayer(state, target)
	if own == nil || targetNation == "" {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	// After the target veto, an actual embassy bit independently proves true;
	// unknown positive own wonder capabilities cannot negate it.
	if containsString(own.Embassies, targetNation) {
		return true, nil
	}
	even, err := nativeSourceOwnedWonderFlag(ctx, state, actor, "EmbassiesEverywhereEvenAtWar", runtime)
	if err != nil {
		return false, err
	}
	if even {
		return true, nil
	}
	everywhere, err := nativeSourceOwnedWonderFlag(ctx, state, actor, "EmbassiesEverywhere", runtime)
	if err != nil {
		return false, err
	}
	if everywhere && !playersAtWar(state, actor, target) {
		return true, nil
	}
	return false, nil
}

func nativeSourceOwnedWonderFlag(ctx context.Context, state State, actor, key string, runtime *rules.RuntimeRules) (bool, error) {
	assets, err := nativeSourceOwnedActiveWonders(ctx, state, actor, runtime)
	if err != nil {
		return false, err
	}
	result := false
	for _, asset := range assets {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		fields, err := asset.Fields()
		if err != nil {
			return false, err
		}
		found := false
		for _, field := range fields {
			if field.Key == key {
				if found || len(field.Values) != 0 || len(field.Fields) != 0 {
					return false, fmt.Errorf("invalid source wonder Bit %s", key)
				}
				found = true
				result = true
			}
		}
	}
	return result, nil
}
