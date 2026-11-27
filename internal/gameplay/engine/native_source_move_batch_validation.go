package engine

import (
	"bytes"
	"context"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func validateNativeSourceMoveBatch(state State, w *NativeSourceSchedulerWork, p *NativeSourceMatchingPass, cp retail.ScheduleCheckpoint) error {
	b := p.Batch
	if b == nil || len(b.Offers) > len(cp.Allocation.Plans)+len(cp.Input.Squads) || p.Human || p.NoMatch || p.Move != nil || p.ClearOnly != nil || p.Founding != nil || p.Paired != nil || p.Completion != nil || p.NoActionTail != nil || p.RuinFollowup != nil || p.SelectionBounds != nil {
		return ErrNativeSourceFrameUnavailable
	}
	ctx := context.Background()
	s, err := retail.DecodeSchedule(ctx, b.First, b.Digest, cp.Identity)
	if err != nil {
		return err
	}
	first := s.Checkpoint()
	if b.PreviousDigest != "" {
		var prior *NativeSourceMatchingPass
		for _, record := range w.MatchingHistory {
			old := record.borrow()
			if old == nil {
				return ErrNativeSourceFrameUnavailable
			}
			if old.Callback.FrameGeneration >= p.Callback.FrameGeneration {
				break
			}
			prior = old
		}
		if prior == nil || prior.Digest != b.PreviousDigest {
			return ErrNativeSourceFrameUnavailable
		}
		id := first.Identity
		id.Pass = prior.Callback.EventSerial
		last, err := retail.DecodeSchedule(ctx, prior.Checkpoint.raw, prior.Digest, id)
		if err != nil {
			return err
		}
		replayed, err := resumeNativeSourceMoveBatch(ctx, prior, last, p.Callback)
		if err != nil {
			return err
		}
		if replayed.Digest != b.Digest {
			return ErrNativeSourceFrameUnavailable
		}
	} else {
		if !nativeSourceMoveBatchEligible(first, nil) || first.Serial != 1 || first.Pending == nil || first.Done || first.LastReceipt != nil {
			return ErrNativeSourceFrameUnavailable
		}
		initial, err := retail.NewSchedule(ctx, first.Identity, first.Input)
		if err != nil {
			return err
		}
		initial, _, err = initial.Next(ctx)
		if err != nil {
			return err
		}
		_, digest, err := retail.EncodeSchedule(initial)
		if err != nil || digest != b.Digest {
			return ErrNativeSourceFrameUnavailable
		}
	}
	s, _, err = nextNativeSourceFieldTask(ctx, s)
	if err != nil {
		return err
	}
	if err := validateNativeSourceBatchWork(state, w, p, first, cp); err != nil {
		return err
	}
	for i, o := range b.Offers {
		// A later command may have moved or consumed the unit; do not
		// compare an archived destination to the current physical position.
		army, live := armyByID(&state, o.ArmyID)
		bound := live && army.OwnerID == p.Callback.Actor && slices.Equal(army.UnitIDs, []string{o.UnitID})
		if !bound {
			bound = slices.ContainsFunc(w.AgentDeaths, func(d NativeSourceAgentDeath) bool {
				// CombatKill runs on the attacker, even for a defender's
				// army. Bind its retained birth to this batch owner's identity.
				ownerBound := d.Callback.Actor == p.Callback.Actor
				if d.Callback.Callback == NativeSourceCallbackCombatKill {
					ownerBound = d.Birth.NativeIdentityHash == p.Callback.NativeIdentityHash
				}
				return ownerBound && d.UnitID == o.UnitID && d.ArmyID == o.ArmyID && d.Callback.FrameGeneration > p.Callback.FrameGeneration
			})
		}
		from, exists := tileByID(state, o.From)
		if !bound || !exists {
			return ErrNativeSourceFrameUnavailable
		}
		destination := o.To
		if o.BlockedTo != "" {
			if destination != "" || o.DeferredGoal != "" {
				return ErrNativeSourceFrameUnavailable
			}
			destination = o.BlockedTo
		}
		ok := destination != ""
		if ok {
			to, exists := tileByID(state, destination)
			if !exists || !state.adjacent(from, to) {
				return ErrNativeSourceFrameUnavailable
			}
		}
		if !physicalBodyToken(o.UnitID) || !physicalBodyToken(o.From) || ok && (o.From == destination || !physicalBodyToken(destination) || o.CommandID != NativeSourceMatchingCommandID(o.TaskID, p.Callback)) || !ok && o.CommandID != "" {
			return ErrNativeSourceFrameUnavailable
		}
		s, _, err = resolveNativeSourceBatchOffer(ctx, s, b.Offers[:i], o)
		if err != nil {
			return err
		}
	}
	raw, digest, err := retail.EncodeSchedule(s)
	if err != nil || digest != p.Digest || !bytes.Equal(raw, p.Checkpoint.bytes()) {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

// A suspended batch resumes at precisely the work committed with its last
// physical body. Historical callbacks need not match today's work or tiles.
func validateNativeSourceBatchWork(state State, w *NativeSourceSchedulerWork, p *NativeSourceMatchingPass, first, cp retail.ScheduleCheckpoint) error {
	b := p.Batch
	if b.WorkBase == nil {
		// Pre-extension exploration checkpoints did not store a work head.
		for _, plan := range first.Allocation.Plans {
			if !nativeSourceScheduleGoal(first, plan.GoalID, "GOAL_EXPLORE") {
				return ErrNativeSourceFrameUnavailable
			}
		}
		for _, offer := range b.Offers {
			if offer.ExpectedWorkHash != "" || offer.WorkHash != "" || offer.DeferredGoal != "" {
				return ErrNativeSourceFrameUnavailable
			}
		}
		return nil
	}
	head := *b.WorkBase
	if head.Sequence == 0 && head.Hash != "" || head.Sequence != 0 && !aiHashValid(head.Hash) {
		return ErrNativeSourceFrameUnavailable
	}
	for _, offer := range b.Offers {
		if offer.To == "" && offer.BlockedTo == "" {
			if offer.ExpectedWorkHash != "" || offer.WorkHash != "" {
				return ErrNativeSourceFrameUnavailable
			}
			continue
		}
		if offer.ExpectedWorkHash != head.Hash || !aiHashValid(offer.WorkHash) || head.Sequence == ^uint64(0) {
			return ErrNativeSourceFrameUnavailable
		}
		head.Sequence++
		head.Hash = offer.WorkHash
	}
	if w.Matching == p && (cp.Pending != nil || state.NativeSourceTurn != nil && state.NativeSourceTurn.Generation == p.Callback.FrameGeneration) {
		// A released army can receive a later task. Check its latest body
		// against the world and earlier attempts against the later origin.
		origins := map[string]string{}
		for i := len(b.Offers) - 1; i >= 0; i-- {
			o := b.Offers[i]
			if o.To == "" && o.BlockedTo == "" {
				continue
			}
			location := o.To
			if o.BlockedTo != "" {
				location = o.From
			}
			if from, later := origins[o.UnitID]; later {
				if location != from {
					return ErrNativeSourceFrameUnavailable
				}
			} else {
				unit, ok := unitByID(state, o.UnitID)
				if !ok || unit.OwnerID != p.Callback.Actor || unit.ArmyID != o.ArmyID || unit.TileID != location {
					return ErrNativeSourceFrameUnavailable
				}
			}
			origins[o.UnitID] = o.From
		}
		if state.NativeSourceTurn == nil || state.NativeSourceTurn.Generation != p.Callback.FrameGeneration || head != *nativeSourceBatchWork(state, p.Callback.Actor) {
			return ErrNativeSourceFrameUnavailable
		}
	}
	return nil
}

// Only the exhausted traversal of this very callback can enter its no-more-
// matches branch. A retained round or a valid partial checkpoint is not enough.
func checkNativeSourceBatchExhaustion(p *NativeSourceMatchingPass, ref NativeSourceCallbackReference, cp retail.ScheduleCheckpoint) error {
	if p == nil || p.Batch == nil || p.Callback != ref || !cp.Done || cp.Pending != nil {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
