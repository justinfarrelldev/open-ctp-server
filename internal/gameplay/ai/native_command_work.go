package ai

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const nativeActorEventsWorkKey = "native_actor_events"

type nativeActorEventReceipt struct {
	Identity      string                    `json:"identity"`
	BirthRevision int64                     `json:"birth_revision"`
	BirthSequence int64                     `json:"birth_sequence"`
	Revision      int64                     `json:"revision"`
	Through       int64                     `json:"through"`
	Heads         *engine.NativeActorEvents `json:"heads"`
}

// Prepared on the observer read and independently on the locked native body
// request. Pure callbacks never attach work, and facts produced by this body
// become outstanding only on its accepted event, for a subsequent command.
func prepareNativeCommandWork(in ControllerInput, root map[string]json.RawMessage) (*engine.AIWorkTransition, error) {
	c := in.Projection.OwnNativeParticipant
	if c != nil && c.ActorEvents != nil {
		identity := in.Projection.OwnNativeIdentity
		if identity == nil || identity.GameID != in.GameID || identity.RulesHash != in.RulesHash || identity.CatalogHash != in.CatalogHash || identity.PlayerID != in.Projection.ViewerPlayerID || c.PlayerID != identity.PlayerID {
			return nil, fmt.Errorf("native actor event receipt owner unavailable")
		}
		hash, err := engine.NativePlayerIdentityHash(*identity)
		if err != nil || hash != c.NativeIdentityHash {
			return nil, fmt.Errorf("native actor event receipt birth mismatch")
		}
		receipt := nativeActorEventReceipt{hash, c.Genesis.Revision, c.Genesis.Sequence, in.Projection.Revision, in.EventSequence, c.ActorEvents}
		if in.Work != nil {
			if err := receipt.checkPrior(root[nativeActorEventsWorkKey]); err != nil {
				return nil, err
			}
		}
		encoded, err := json.Marshal(receipt)
		if err != nil {
			return nil, err
		}
		root[nativeActorEventsWorkKey], err = json.Marshal(encoded)
		if err != nil {
			return nil, err
		}
	}
	return prepareControllerRootWork(in, root)
}

func (r nativeActorEventReceipt) checkPrior(raw json.RawMessage) error {
	var data []byte
	if err := json.Unmarshal(raw, &data); err != nil {
		return fmt.Errorf("missing or invalid previous native actor event receipt: %w", err)
	}
	var old nativeActorEventReceipt
	if err := decodeStrictControllerJSON(data, &old); err != nil {
		return err
	}
	canonical, err := json.Marshal(old)
	if err != nil || !bytes.Equal(data, canonical) || old.Heads == nil || old.Identity != r.Identity || old.BirthRevision != r.BirthRevision || old.BirthSequence != r.BirthSequence || old.Revision < r.BirthRevision || old.Through < r.BirthSequence || old.Revision >= r.Revision || old.Through >= r.Through {
		return fmt.Errorf("invalid prior native actor event receipt/frontier")
	}
	return r.Heads.CheckContinuation(*old.Heads, old.Revision, old.Through)
}
