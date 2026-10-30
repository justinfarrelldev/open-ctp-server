package ai

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func applyPersistentViolation(ctx context.Context, source DiplomaticSourceSnapshot, peer *PersistentDiplomaticPeer, round int, peace bool) error {
	active := peer.Trade
	if peace {
		active = peer.History.PeaceActive
	}
	if !active {
		return nil
	}
	policy, err := source.state(peer.DiplomacyState)
	if err != nil {
		return err
	}
	cost := policy.TradeViolation
	category := retail.RegardDiplomacy
	explanation := "REGARD_EVENT_VIOLATE_TRADE_PACT"
	if peace {
		cost = policy.PeaceViolation
		category = retail.RegardMilitarySafety
		explanation = "REGARD_EVENT_UNPROVOKED_ATTACK"
	}
	// AI-012: native getters otherwise read an uninitialized sint32. A relevant
	// missing cost is unavailable, NEVER a fabricated zero or undefined arithmetic.
	if cost.Regard == nil || cost.Trust == nil {
		return fmt.Errorf("actual pact violation lacks native cost getters")
	}
	peer.Trust, err = retail.ApplyDiplomaticTrustChange(peer.Trust, *cost.Trust)
	if err != nil {
		return err
	}
	event, err := retail.NewDiplomaticRegardEvent(int64(round), *cost.Regard, 0, explanation)
	if err != nil {
		return err
	}
	peer.Influences, err = addSummarizedRegard(peer.Influences, category, event)
	if err != nil {
		return err
	}
	// LogViolationEvent updates the cached total BEFORE cancelling this agreement.
	if err := recomputePersistentPeer(ctx, source, peer, round, false); err != nil {
		return err
	}
	if peace {
		peer.History.PeaceActive = false
	} else {
		peer.Trade = false
	}
	return nil
}
