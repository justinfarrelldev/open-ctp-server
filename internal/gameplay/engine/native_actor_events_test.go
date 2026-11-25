package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// The fixture models the accepted event boundary, not a current roster census.
func TestNativeActorEventRetention(t *testing.T) {
	run := func(extra bool, population int) NativeActorEvents {
		s := State{Revision: 4, EventSequence: 9, Players: []Player{{ID: "a", NationID: "a"}, {ID: "b", NationID: "b"}}}
		for _, p := range s.Players {
			s.Nations = append(s.Nations, Nation{ID: p.ID, NativeParticipant: &NativeParticipantCursor{PlayerID: p.ID, NativeIdentityHash: strings.Repeat(p.ID, 64), ActorEvents: &NativeActorEvents{}}})
		}
		b := AIObservationBatch{Schema: AIObservationVersion}
		if extra {
			b.Cities = append(b.Cities, AICityObservation{PlayerID: "b"})
		}
		b.Cities = append(b.Cities, AICityObservation{PlayerID: "a", Ordinal: len(b.Cities), Turn: 2, Kind: AICityPopulationChanged, CityID: "capital", TileID: "home", PositionKnown: true, PreviousPopulation: 2, Population: population})
		if err := retainNativeActorEvents(context.Background(), &s, &b); err != nil {
			t.Fatal(err)
		}
		return *s.Nations[0].NativeParticipant.ActorEvents
	}
	one := run(false, 3)
	if one != run(true, 3) || one == run(false, 4) || one.Cities != (NativeActorEventHead{Count: 1, Revision: 4, Sequence: 9, Digest: "7e95d499f2d8d155e02b71d0e4c2634dda1de040cc933a13022991f4ef4dcd98"}) {
		t.Fatal("actor chain lost fact provenance or incorporated another recipient")
	}
}

func TestNativeActorEventPolicyRequiresCompleteHistoryProducers(t *testing.T) {
	if err := validateNativeActorEventProducers(State{AIControl: &AIControlState{}}); err == nil {
		t.Fatal("selected profile silently starts missing event families")
	}
}

func TestNativeActorEventRetentionHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := retainNativeActorEvents(ctx, &State{}, &AIObservationBatch{Cities: []AICityObservation{{PlayerID: "a"}}}); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled admission: ", err)
	}
}

func TestNativeActorEventsRejectsSkippedOrBorrowedMutation(t *testing.T) {
	for _, f := range []NativeLifecycleObservation{{PlayerID: "a", Mutation: 2, NativeIdentityHash: strings.Repeat("a", 64)}, {PlayerID: "a", Mutation: 1, NativeIdentityHash: strings.Repeat("b", 64)}} {
		c := &NativeParticipantCursor{PlayerID: "a", NativeIdentityHash: strings.Repeat("a", 64), ActorEvents: &NativeActorEvents{}}
		s := State{Revision: 1, EventSequence: 1, Nations: []Nation{{NativeParticipant: c}}}
		b := AIObservationBatch{LifecycleSchema: NativeLifecycleJournalVersion, Lifecycle: []NativeLifecycleObservation{f}}
		if err := retainNativeActorEvents(context.Background(), &s, &b); err == nil {
			t.Fatal("accepted missing/foreign actual lifecycle parent", f)
		}
	}
}

// Restore the retained summary, then replay exactly the second accepted batch.
// No current census or notification window participates in this codec test.
func TestNativeActorEventsSevenFamilyRestart(t *testing.T) {
	c := &NativeParticipantCursor{PlayerID: "a", NativeIdentityHash: strings.Repeat("a", 64), ActorEvents: &NativeActorEvents{}}
	s := State{Revision: 1, EventSequence: 1, Nations: []Nation{{NativeParticipant: c}}}
	b := AIObservationBatch{Schema: AIObservationVersion, Cities: []AICityObservation{{PlayerID: "a"}}, ProductionSchema: AIProductionObservationVersion, Production: []AIProductionObservation{{PlayerID: "a"}}, RejectionSchema: AIRejectionObservationVersion, Rejections: []AIRejectionObservation{{PlayerID: "a"}}, OrdinaryBodySchema: AIOrdinaryBodyObservationVersion, OrdinaryBodies: []AIOrdinaryBodyObservation{{PlayerID: "a"}}, PhysicalBodySchema: AIPhysicalBodyObservationVersion, PhysicalBodies: []AIPhysicalBodyObservation{{PlayerID: "a"}}, LifecycleSchema: NativeLifecycleJournalVersion, Lifecycle: []NativeLifecycleObservation{{PlayerID: "a", NativeIdentityHash: c.NativeIdentityHash, Mutation: 1}}, DiplomacySchema: AIDiplomaticObservationVersion3, Diplomacy: []AIDiplomaticObservation{{PlayerID: "a"}}}
	fold := func() {
		t.Helper()
		if err := retainNativeActorEvents(context.Background(), &s, &b); err != nil {
			t.Fatal(err)
		}
	}
	fold()
	saved, err := json.Marshal(c.ActorEvents)
	if err != nil {
		t.Fatal(err)
	}
	s.EventSequence++
	s.Revision++
	b.Lifecycle[0].Mutation = 2
	fold()
	want := *c.ActorEvents
	seen := map[string]bool{}
	for _, h := range want.heads() {
		if h.Count != 2 || h.Sequence != 2 || h.Revision != 2 || seen[h.Digest] {
			t.Fatal("unbound/omitted/repeated family", h)
		}
		seen[h.Digest] = true
	}
	c.ActorEvents = nil
	if err := json.Unmarshal(saved, &c.ActorEvents); err != nil {
		t.Fatal(err)
	}
	fold()
	if *c.ActorEvents != want {
		t.Fatal("replaying immutable second parent changed heads")
	}
}

func TestNativeActorEventPublicationRejectsDroppedLifecycleTrace(t *testing.T) {
	const actor = "a"
	hash := strings.Repeat("a", 64)
	s := State{Players: []Player{{ID: actor, NationID: actor, Lifecycle: PlayerActive}}, Nations: []Nation{{ID: actor, NativeParticipant: &NativeParticipantCursor{PlayerID: actor, NativeIdentityHash: hash, ActorEvents: &NativeActorEvents{}}}}, AIControl: &AIControlState{DiplomaticHistoryVersion: AIDiplomaticObservationVersion3, EvidenceVerificationVersion: AIEvidenceVerificationVersion, OrdinaryBodyHistoryVersion: AIOrdinaryBodyObservationVersion, PhysicalBodyHistoryVersion: AIPhysicalBodyObservationVersion}, NativeLifecycleJournal: &NativeLifecycleJournalState{Version: NativeLifecycleJournalVersion, Actors: []NativeLifecycleCursor{{Baseline: NativeObserverLifecycleBaseline{PlayerID: actor, NativeIdentityHash: hash}, LastMutation: 1}}}}
	if err := publishNativeActorEvents(context.Background(), &s, nil); err == nil {
		t.Fatal("committed positive lifecycle mutation without its immutable event")
	}
}
