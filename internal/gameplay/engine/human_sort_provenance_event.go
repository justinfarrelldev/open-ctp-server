package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// The same private PRIMARY has now actually inserted the ProcessMatches event.
// Finalize its data identity from that queue before publishing the trial.
func (s *nativeSourceResolutionSession) bindNativeSourceHumanSortEvent(ref NativeSourceCallbackReference) error {
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err := s.check(); err != nil {
		return err
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	w := s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	if w == nil || w.HumanSort == nil || w.HumanSort.Callback != ref {
		return nil
	}
	serial, err := nativeSourceHumanSortWaitingPass(*s.state, ref)
	if err != nil {
		return err
	}
	cp, err := decodeNativeSourceHumanSort(s.ctx, w.HumanSort, nativeSourceMatchingIdentity(*s.state, s.actor, ref))
	if err != nil {
		return err
	}
	cp.Identity.Pass = serial
	raw, err := json.Marshal(cp)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	if err := s.pollContext(); err != nil {
		return err
	}
	w.HumanSort.Checkpoint, w.HumanSort.Digest = freezePassCheckpoint(raw), hex.EncodeToString(sum[:])
	// Full callback/world validation must see the finalized durable identity,
	// not the private pre-insertion bytes. Failure discards the whole trial.
	return ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackBeginScheduler, s.actor)
}
