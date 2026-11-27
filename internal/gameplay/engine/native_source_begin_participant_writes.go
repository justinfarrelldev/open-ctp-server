package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

type playerBeginReferenceCheck func(State, NativeSourceCallbackReference) error

func coldPlayerBeginReference(s State, ref NativeSourceCallbackReference) error {
	return ValidateNativeSourceCallbackReference(s, ref, NativeSourceCallbackPlayerBegin, ref.Actor)
}

// Used only inside Player.Begin after the detached scheduler and flags were
// admitted. The four writers change turn flags, one viewer's grants, PlayerRequests
// and GoldStats, never the scheduler, roster, tile geometry or political identities.
func checkPlayerBeginResetReference(s State, ref NativeSourceCallbackReference) error {
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		return err
	}
	if err := validateBeginParticipantWrites(s, r, ref); err != nil {
		return err
	}
	actual, err := callbackReferenceForValidatedTurn(s, ref.Actor, NativeSourceCallbackPlayerBegin, r)
	if err != nil {
		return err
	}
	if actual != ref {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

// For the private Begin resets and tail, Strengths record, and post-factory
// country phase assignment. None changes the goal origin, geometry, or the
// sequence set shared across slots. Validate the actual cursor again: its
// invocation depends on LastBegin, and its pending body depends on Phase.
// On failure the full validator decides which consumer (if any) reports first.
func validateBeginParticipantWrites(s State, r *rules.RuntimeRules, ref NativeSourceCallbackReference) error {
	h := s.NativeSourceTurn
	// A completed founding receipt has a value-preserving copy writer.
	// Active body/FIFO witnesses and combat normalization stay cold.
	if !schedulerFIFOWithoutProposals(s) || h.Events.Combat != nil || h.Events.Founding != nil && !h.Events.Founding.Killed {
		return validateNativeSourceTurn(s, r)
	}
	current := h.Events.Current
	if current == nil || current.Kind != NativeSourceEventBeginTurn || h.Actor != h.Events.SelectedActor || h.Actor != ref.Actor || current.Serial != ref.EventSerial || current.Kind != ref.EventKind {
		return validateNativeSourceTurn(s, r)
	}
	p, ok := playerByIDValue(s, h.Actor)
	if !ok || p.NativeIndex == nil {
		return validateNativeSourceTurn(s, r)
	}
	for _, other := range s.Players {
		if other.ID != p.ID && (other.NationID == p.NationID || other.NativeIndex != nil && *other.NativeIndex == *p.NativeIndex) {
			return validateNativeSourceTurn(s, r)
		}
	}
	if err := validateNativeSourceTurnBeforeScheduler(s, r); err != nil {
		return err
	}
	c, err := validatedParticipantCursor(s, h.Actor, r)
	if err != nil || c == nil || c.Invocation != ref.ParticipantInvocation || c.NativeIdentityHash != ref.NativeIdentityHash || c.SourceRound == nil || *c.SourceRound != ref.PlayerRound {
		return validateNativeSourceTurn(s, r)
	}
	if err := validateParticipantAndFIFOSlots(s, r, *p.NativeIndex); err != nil {
		return err
	}
	return validateNativeSourceTurnAfterScheduler(s, r)
}

// An admitted legacy exploration batch replays from the checkpoint, offers,
// retained deaths, army membership and tile adjacency. Without a work head
// validateNativeSourceBatchWork never joins the live generation or unit position.
// Begin changes none of those replay inputs in a foreign slot.
func beginIndependentMoveBatch(p *NativeSourceMatchingPass) bool {
	return !p.Human && p.Batch != nil && p.Batch.WorkBase == nil && p.Checkpoint.present && p.Paired == nil && p.RuinFollowup == nil
}
