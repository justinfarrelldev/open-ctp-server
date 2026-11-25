package ai

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type NativeDirectedEffectiveRegardObservation struct {
	identity           ControllerIdentity
	nativeIdentityHash string
	turn               int
	revision, sequence int64
	workSequence       uint64
	workHash           string
	values             map[string]int64
}

// An owned observation of the existing CURRENT drained own runtime. This is not
// historical authentication, mechanics permission or a second numeric store.
// Production must supply the runtime independently reconstructed by the locked
// original-CAS/source-history factory, never a caller-selected checkpoint.
func PrepareNativeDirectedEffectiveRegard(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m NativeDiplomacy) (NativeDirectedEffectiveRegardObservation, error) {
	fail := NativeDirectedEffectiveRegardObservation{}
	if p == nil {
		return fail, fmt.Errorf("directed regard requires actual pinned program")
	}
	if ctx == nil {
		return fail, fmt.Errorf("directed regard requires context")
	}
	if err := ctx.Err(); err != nil {
		return fail, err
	}
	if in.Projection.Rules != nil && in.Projection.Rules.NativeDiplomaticParticipantVersion != "" {
		if in.Projection.Rules.NativeDiplomaticParticipantVersion != rules.NativeDiplomaticParticipantVersion {
			return fail, fmt.Errorf("unsupported canonical participant profile")
		}
		return prepareCanonicalDirectedEffectiveRegard(ctx, in, p)
	}
	if err := validateNativeDiplomaticInput(ctx, in, p); err != nil {
		return fail, err
	}
	if err := validateNativeDiplomaticStructure(ctx, in, m.state); err != nil {
		return fail, err
	}
	core := m.state.Core
	if core.Turn != in.Projection.Turn || core.Revision != in.Projection.Revision || core.Frontier != in.EventSequence || core.Cursor.Sequence != in.EventSequence || core.Cursor.ActorOrdinal != -1 || core.Draining || core.RemainderKnown {
		return fail, fmt.Errorf("directed regard requires current fully drained source runtime")
	}
	q := NativeDirectedEffectiveRegardObservation{identity: in.Identity(), nativeIdentityHash: core.NativeIdentityHash, turn: in.Projection.Turn, revision: in.Projection.Revision, sequence: in.EventSequence, values: map[string]int64{}}
	if in.Work != nil {
		q.workSequence = in.Work.Sequence
		q.workHash = in.Work.ContentHash
	}
	born := map[string]bool{}
	for _, id := range core.Participants {
		born[id] = true
	}
	slots := map[string]int{}
	for _, actor := range in.Projection.Players {
		if born[actor.ID] && actor.NativeIndex != nil && *actor.NativeIndex >= 0 && *actor.NativeIndex < rules.OriginalMaxPlayers {
			slots[actor.ID] = *actor.NativeIndex
		}
	}
	own, ownKnown := slots[core.Identity.PlayerID]
	if ownKnown {
		for actor, slot := range slots {
			if actor != core.Identity.PlayerID && (own == 0 || slot == 0) {
				q.values[actor] = retail.DiplomaticMinRegard
			}
		}
	}
	for _, peer := range core.Peers {
		if err := ctx.Err(); err != nil {
			return fail, err
		}
		slot, known := slots[peer.PlayerID]
		if !ownKnown || !known {
			continue
		}
		if own == 0 || slot == 0 {
			q.values[peer.PlayerID] = retail.DiplomaticMinRegard
			continue
		}
		if peer.RegardComplete {
			q.values[peer.PlayerID] = peer.Regard.Effective
		}
	}
	return q, nil
}
func (q NativeDirectedEffectiveRegardObservation) ForPeer(in ControllerInput, peer string) (value int64, known bool, err error) {
	sequence := uint64(0)
	hash := ""
	if in.Work != nil {
		sequence = in.Work.Sequence
		hash = in.Work.ContentHash
	}
	if q.values == nil || q.identity != in.Identity() || q.turn != in.Projection.Turn || q.revision != in.Projection.Revision || q.sequence != in.EventSequence || q.workSequence != sequence || q.workHash != hash || in.Projection.OwnNativeIdentity == nil {
		return 0, false, fmt.Errorf("directed regard observation rebound")
	}
	identityHash, err := engine.NativePlayerIdentityHash(*in.Projection.OwnNativeIdentity)
	if err != nil || identityHash != q.nativeIdentityHash {
		return 0, false, fmt.Errorf("directed regard source identity changed")
	}
	if peer == "" || peer == q.identity.PlayerID {
		return 0, false, fmt.Errorf("directed regard requires other participant")
	}
	value, known = q.values[peer]
	return value, known, nil
}

func prepareCanonicalDirectedEffectiveRegard(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram) (NativeDirectedEffectiveRegardObservation, error) {
	fail := NativeDirectedEffectiveRegardObservation{}
	own := in.Projection.OwnNativeDiplomaticParticipant
	if own == nil || own.PlayerID != in.Identity().PlayerID || own.Turn < own.BirthTurn || own.Turn > in.Projection.Turn || own.Invocation == 0 || p.ContentHash() != in.CatalogHash {
		return fail, fmt.Errorf("actual canonical own diplomatic cache unavailable")
	}
	identityHash, err := actualNativeDiplomaticIdentityHash(in, in.Projection.OwnNativeIdentity)
	if err != nil || identityHash != own.NativeIdentityHash {
		return fail, fmt.Errorf("canonical diplomatic cache owner/birth rebound")
	}
	birth := in.Projection.OwnDiplomaticGenesis
	if birth == nil || own.NationID != in.Projection.OwnNativeIdentity.NationID || own.BirthTurn != birth.BirthTurn || own.BirthRevision != birth.BirthRevision || own.BirthSequence != birth.BirthSequence || birth.NativeIndex != in.Projection.OwnNativeIdentity.NativeIndex {
		return fail, fmt.Errorf("canonical source birth/frontier/slot rebound")
	}
	// OWN birth is immutable. The canonical current peer cache, however, also
	// contains real later enrollments, in actual native slot order. Public
	// participant identities are not a foreign opinion or inventory oracle.
	slots := map[string]int{}
	usedSlots := map[int]bool{}
	for _, player := range in.Projection.Players {
		if _, duplicate := slots[player.ID]; duplicate || player.ID == "" || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= rules.OriginalMaxPlayers || usedSlots[*player.NativeIndex] {
			return fail, fmt.Errorf("canonical current participant slots unavailable/rebound")
		}
		slots[player.ID] = *player.NativeIndex
		usedSlots[*player.NativeIndex] = true
	}
	ownSlot, ownPresent := slots[own.PlayerID]
	if !ownPresent || ownSlot != in.Projection.OwnNativeIdentity.NativeIndex || len(slots) != len(own.Core.Peers)+1 {
		return fail, fmt.Errorf("canonical current participant cohort unavailable")
	}
	for _, id := range birth.Participants {
		if _, present := slots[id]; !present {
			return fail, fmt.Errorf("canonical own birth participant disappeared")
		}
	}
	previousSlot := -1
	for _, peer := range own.Core.Peers {
		slot, present := slots[peer.PlayerID]
		if !present || peer.PlayerID == own.PlayerID || slot <= previousSlot {
			return fail, fmt.Errorf("canonical current peer cohort/order rebound")
		}
		previousSlot = slot
	}
	if own.LastCallback == nil {
		if err := diplomacy.ValidateParticipantConstructorCore(ctx, own.Core); err != nil {
			return fail, err
		}
	} else {
		ref := own.LastCallback
		if ref.Actor != own.PlayerID || ref.NativeIdentityHash != identityHash || ref.ProgramHash != in.CatalogHash || ref.RulesHash != in.RulesHash || ref.FrameTurn > in.Projection.Turn || own.Core.Phase != string(ref.Callback) {
			return fail, fmt.Errorf("unbound canonical cache callback")
		}
		if err := diplomacy.ValidateParticipantCore(ctx, own.Core, int64(ref.PlayerRound)); err != nil {
			return fail, err
		}
	}
	q := NativeDirectedEffectiveRegardObservation{identity: in.Identity(), nativeIdentityHash: identityHash, turn: in.Projection.Turn, revision: in.Projection.Revision, sequence: in.EventSequence, values: map[string]int64{}}
	if in.Work != nil {
		q.workSequence = in.Work.Sequence
		q.workHash = in.Work.ContentHash
	}
	for _, peer := range own.Core.Peers {
		slot, known := slots[peer.PlayerID]
		if !known {
			continue
		}
		if ownSlot == 0 || slot == 0 {
			q.values[peer.PlayerID] = retail.DiplomaticMinRegard
		} else if peer.RegardComplete {
			q.values[peer.PlayerID] = peer.Regard.Effective
		}
	}
	return q, nil
}
