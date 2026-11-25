package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The immutable event rows retain the actual fact payloads. These bounded
// actor-relative prefix commitments are neither event payloads nor body grants.
type NativeActorEventHead struct {
	Count    uint64 `json:"count"`
	Sequence int64  `json:"sequence"`
	Revision int64  `json:"revision"`
	Digest   string `json:"digest"`
}
type NativeActorEvents struct {
	Cities         NativeActorEventHead `json:"cities"`
	Production     NativeActorEventHead `json:"production"`
	Rejections     NativeActorEventHead `json:"rejections"`
	OrdinaryBodies NativeActorEventHead `json:"ordinary_bodies"`
	PhysicalBodies NativeActorEventHead `json:"physical_bodies"`
	Lifecycle      NativeActorEventHead `json:"lifecycle"`
	Diplomacy      NativeActorEventHead `json:"diplomacy"`
}

func (h *NativeActorEventHead) UnmarshalJSON(raw []byte) error {
	type plain NativeActorEventHead
	return decodeNativeGenesisObject(raw, (*plain)(h))
}
func (e *NativeActorEvents) UnmarshalJSON(raw []byte) error {
	type plain NativeActorEvents
	return decodeNativeGenesisObject(raw, (*plain)(e))
}
func validateNativeActorEvents(s State, c *NativeParticipantCursor, r *rules.RuntimeRules) error {
	e := c.ActorEvents
	if (e != nil) != (r.NativeActorEventsVersion == rules.NativeActorEventsVersion) {
		return fmt.Errorf("native actor event birth/pin mismatch")
	}
	if e == nil {
		return nil
	}
	for _, h := range e.heads() {
		if h.Count == 0 && h != (NativeActorEventHead{}) || h.Count != 0 && (!aiHashValid(h.Digest) || h.Sequence <= c.Genesis.Sequence || h.Sequence > s.EventSequence || h.Revision <= c.Genesis.Revision || h.Revision > s.Revision) {
			return fmt.Errorf("invalid native actor event frontier")
		}
	}
	return nil
}

// Validate even an empty batch: a lost mutation trace cannot be published and
// discovered only when the next command tries to consume that history.
func publishNativeActorEvents(ctx context.Context, s *State, b *AIObservationBatch) error {
	if b != nil {
		if err := retainNativeActorEvents(ctx, s, b); err != nil {
			return err
		}
	}
	return validateNativeActorEventProducers(*s)
}

// Fold only actual emitted facts. Replace batch-wide ordinals exactly as the
// SQL owner windows do: unrelated recipients cannot change the owner's digest.
func retainNativeActorEvents(ctx context.Context, s *State, b *AIObservationBatch) error {
	owners := make(map[string]*NativeParticipantCursor, len(s.Nations))
	for i := range s.Nations {
		if c := s.Nations[i].NativeParticipant; c != nil {
			owners[c.PlayerID] = c
		}
	}
	type recipientFamily struct{ actor, family string }
	ordinals := map[recipientFamily]int{}
	fold := func(actor, family, schema string, ordinal *int, fact any) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		c := owners[actor]
		if c == nil || c.ActorEvents == nil {
			return fmt.Errorf("missing %s observation owner birth", family)
		}
		key := recipientFamily{actor, family}
		*ordinal = ordinals[key]
		ordinals[key]++
		var head *NativeActorEventHead
		switch family {
		case "cities":
			head = &c.ActorEvents.Cities
		case "production":
			head = &c.ActorEvents.Production
		case "rejections":
			head = &c.ActorEvents.Rejections
		case "ordinary_bodies":
			head = &c.ActorEvents.OrdinaryBodies
		case "physical_bodies":
			head = &c.ActorEvents.PhysicalBodies
		case "lifecycle":
			head = &c.ActorEvents.Lifecycle
		case "diplomacy":
			head = &c.ActorEvents.Diplomacy
		default:
			return fmt.Errorf("unknown native actor event family %q", family)
		}
		return advanceNativeActorEvent(head, c, s, family, schema, fact)
	}
	for _, fact := range b.Cities {
		if err := fold(fact.PlayerID, "cities", b.Schema, &fact.Ordinal, &fact); err != nil {
			return err
		}
	}
	for _, fact := range b.Production {
		if err := fold(fact.PlayerID, "production", b.ProductionSchema, &fact.Ordinal, &fact); err != nil {
			return err
		}
	}
	for _, fact := range b.Rejections {
		if err := fold(fact.PlayerID, "rejections", b.RejectionSchema, &fact.Ordinal, &fact); err != nil {
			return err
		}
	}
	for _, fact := range b.OrdinaryBodies {
		if err := fold(fact.PlayerID, "ordinary_bodies", b.OrdinaryBodySchema, &fact.Ordinal, &fact); err != nil {
			return err
		}
	}
	for _, fact := range b.PhysicalBodies {
		if err := fold(fact.PlayerID, "physical_bodies", b.PhysicalBodySchema, &fact.Ordinal, &fact); err != nil {
			return err
		}
	}
	for _, fact := range b.Lifecycle {
		c := owners[fact.PlayerID]
		if c == nil || c.ActorEvents == nil || fact.NativeIdentityHash != c.NativeIdentityHash || fact.Mutation != c.ActorEvents.Lifecycle.Count+1 {
			return fmt.Errorf("native actor lifecycle mutation lost source identity or continuity")
		}
		if err := fold(fact.PlayerID, "lifecycle", b.LifecycleSchema, &fact.Ordinal, &fact); err != nil {
			return err
		}
	}
	for _, fact := range b.Diplomacy {
		if err := fold(fact.PlayerID, "diplomacy", b.DiplomacySchema, &fact.Ordinal, &fact); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func advanceNativeActorEvent(h *NativeActorEventHead, c *NativeParticipantCursor, s *State, family, schema string, fact any) error {
	if h.Count == math.MaxUint64 || schema == "" || s.EventSequence <= c.Genesis.Sequence || s.Revision <= c.Genesis.Revision {
		return fmt.Errorf("invalid native actor event scope/frontier")
	}
	// Include the immutable source identity (which binds game/rules/catalog),
	// birth and accepted parent, not the enclosing actor's private command ID.
	raw, err := json.Marshal([]any{rules.NativeActorEventsVersion, c.NativeIdentityHash, c.Genesis.Revision, c.Genesis.Sequence, family, schema, h.Digest, h.Count + 1, s.Revision, s.EventSequence, fact})
	if err != nil {
		return err
	}
	// Embedded body JSON may arrive with different object key ordering after a
	// restart. Preserve number precision while normalizing object keys and space.
	var value any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err = d.Decode(&value); err != nil {
		return err
	}
	raw, err = json.Marshal(value)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	*h = NativeActorEventHead{Count: h.Count + 1, Revision: s.Revision, Sequence: s.EventSequence, Digest: hex.EncodeToString(sum[:])}
	return nil
}

func (e NativeActorEvents) heads() [7]NativeActorEventHead {
	return [...]NativeActorEventHead{e.Cities, e.Production, e.Rejections, e.OrdinaryBodies, e.PhysicalBodies, e.Lifecycle, e.Diplomacy}
}

// CheckContinuation checks a prior command's acknowledged prefix against the
// aggregate-owned current prefix. Only accepted event production can extend it.
func (e NativeActorEvents) CheckContinuation(previous NativeActorEvents, revision, sequence int64) error {
	before := previous.heads()
	for i, now := range e.heads() {
		old := before[i]
		if now == old {
			continue
		}
		if now.Count <= old.Count || now.Revision <= revision || now.Sequence <= sequence {
			return fmt.Errorf("native actor event prefix diverged behind acknowledged frontier")
		}
	}
	return nil
}
func validateNativeActorEventProducers(s State) error {
	c := s.AIControl
	if c == nil || c.DiplomaticHistoryVersion != AIDiplomaticObservationVersion3 || c.EvidenceVerificationVersion != AIEvidenceVerificationVersion || c.OrdinaryBodyHistoryVersion != AIOrdinaryBodyObservationVersion || c.PhysicalBodyHistoryVersion != AIPhysicalBodyObservationVersion || s.NativeLifecycleJournal == nil || s.NativeLifecycleJournal.Version != NativeLifecycleJournalVersion {
		return fmt.Errorf("native actor event producers unavailable; cannot backfill history")
	}
	for _, p := range s.Players {
		if p.Lifecycle != PlayerActive {
			continue
		}
		n := nationForID(&s, p.NationID)
		l := nativeLifecycleActor(s.NativeLifecycleJournal, p.ID)
		if n == nil || n.NativeParticipant == nil || n.NativeParticipant.ActorEvents == nil || l == nil || l.Baseline.NativeIdentityHash != n.NativeParticipant.NativeIdentityHash || l.LastMutation != n.NativeParticipant.ActorEvents.Lifecycle.Count {
			return fmt.Errorf("native actor event producer has no bound participant birth")
		}
	}
	return nil
}
