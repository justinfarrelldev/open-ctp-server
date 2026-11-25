package engine

import (
	"fmt"
	"math"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// nativeSourceScienceBalance is only Player::AddScience's integer transition
// (Player.cpp3936–3970). A true grant is ONE deferred GrantAdvance event, not
// permission to acquire advances synchronously or drain excess science here.
// The caller must supply the actual retained science and source research cost,
// perform the source wonder RNG branch, and publish gold statistics and the
// queued grant atomically. This arithmetic helper grants no callback authority.
func nativeSourceScienceBalance(level, delta, cost int32, randomAdvance bool) (int32, bool, error) {
	if level < 0 || delta < 0 || cost < 0 || int64(level)+int64(delta) > math.MaxInt32 {
		// Exclude the original unchecked signed addition/negative-cost behavior.
		return 0, false, fmt.Errorf("unsafe native source science balance")
	}
	next := level + delta
	grant := randomAdvance || next >= cost
	if grant {
		if next < cost {
			next = 0
		} else {
			next -= cost
		}
	}
	return next, grant, nil
}

// Acquisition shared by annual research and the native deferred grant. The
// producer, not the discovery callback, owns the science debit.
func grantNativeResearchAdvance(s *State, n *Nation, r *rules.RuntimeRules, id string) error {
	advance, ok := r.Advance(id)
	if !ok {
		return ErrNativeSourceFrameUnavailable
	}
	if containsString(n.Advances, id) {
		return nil
	}
	if err := recordNativeAdvanceKnowledge(s, n, advance, r); err != nil {
		return err
	}
	n.Advances = append(n.Advances, id)
	sort.Strings(n.Advances)
	// Obsolescence removes ongoing modifiers, not the acquired physical wonder.
	for _, w := range s.Wonders {
		if !w.Destroyed && w.ObsoletedBy == id && nationForPlayer(*s, w.OwnerID) == n.ID {
			if err := refreshLostWonderEffects(s, w, r); err != nil {
				return err
			}
		}
	}
	maybeEnterAdvanceAge(n, advance, *r)
	applyAdvanceTriggerFeat(s, n, advance, r)
	clearCompletedResearchGoal(n)
	if err := recordNativeResearchDiscovery(s, n, r, id); err != nil {
		return err
	}
	if n.ResearchTargetID == id {
		n.ResearchTargetID = nextResearchAdvance(*n, *r)
	}
	return nil
}
func validateNativeScienceGrant(s State, e NativeSourceEvent, r *rules.RuntimeRules) error {
	n := nationForID(&s, nationForPlayer(s, e.Actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.SourceSupport == nil {
		return ErrNativeSourceFrameUnavailable
	}
	p := n.NativeEconomy.SourceSupport
	if _, known := r.Advance(e.SubjectID); !known || p.GrantSerial != e.Serial || p.GrantAdvanceID != e.SubjectID || p.Callback.Actor != e.Actor || p.Callback.PlayerRound != e.PlayerRound || p.Callback.FrameTurn != e.Turn || p.Callback.EventSerial >= e.Serial {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
func (s *nativeSourceResolutionSession) runNativeScienceGrant() error {
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !trial.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if _, err = CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackGrantAdvance); err != nil {
		return err
	}
	e := *trial.state.NativeSourceTurn.Events.Current
	if err = validateNativeScienceGrant(*trial.state, e, s.runtime); err != nil {
		return err
	}
	n := nationForID(trial.state, nationForPlayer(*trial.state, s.actor))
	if err = grantNativeResearchAdvance(trial.state, n, s.runtime, e.SubjectID); err != nil {
		return err
	}
	n.NativeEconomy.SourceSupport.GrantSerial = 0
	n.NativeEconomy.SourceSupport.GrantAdvanceID = ""
	if err = trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
