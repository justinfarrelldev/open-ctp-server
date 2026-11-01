package engine

import (
	"context"
	"testing"
)

func TestNativeDiplomaticPolicyPhaseFreezesEmptyActualScopeWithoutRNGOrReentry(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	before := s.RetailRNG.Calls
	err = BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-a")
	if err != nil {
		t.Fatal(err)
	}
	phase := cloneNativeDiplomaticPolicyPhase(nativeParticipantPolicy(&s, "player-a").PolicyPhase)
	if phase.Generation != 1 || phase.Turn != 1 || phase.Revision != 0 || phase.Sequence != 0 || phase.Eligible == nil || len(phase.Eligible) != 0 || s.RetailRNG.Calls != before {
		t.Fatal("actual phase fabricated scope/history/random", phase)
	}
	if err := BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-a"); err == nil {
		t.Fatal("same-round phase reentry allowed miss/newborn retries")
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	id, _ := NativeDiplomaticProposalID(1, 2, 1)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"player-b","kind":"trade"}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":false}`)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandThreatenAgreement, `{"proposal_id":"`+id+`","threat":{"kind":"declare-war"}}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondThreat, `{"proposal_id":"`+id+`","accept":false}`)
	inspector, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	own := inspector.OwnNativeDiplomacy("player-a")
	if own.PolicyPhase == nil || len(own.PolicyPhase.Eligible) != 0 {
		t.Fatal("later-born same-round threat entered old source phase")
	}
	s.Phase.Turn = 2
	err = BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-a")
	if err != nil {
		t.Fatal(err)
	}
	phase = cloneNativeDiplomaticPolicyPhase(nativeParticipantPolicy(&s, "player-a").PolicyPhase)
	if phase.Generation != 2 || len(phase.Eligible) != 1 || phase.Eligible[0].Generation != 1 || phase.Eligible[0].CreatedTurn != 1 {
		t.Fatal("actual next phase lost original threat birth", phase)
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCanonicalStateJSON(raw); err != nil {
		t.Fatal(err)
	}
}

// Diplomat::BeginTurn725+ visits only mutually contacted counterpart slots1+;
// eliminated players cannot execute fresh ordinary policy. Seed123, turn1,
// one real issued active war threat: losing contact/liveness freezes EMPTY,
// does not retire the threat, and never consumes the shared random stream.
func TestNativeDiplomaticPolicyPhaseExcludesUnavailableCounterpartWithoutRetirement(t *testing.T) {
	for _, unavailable := range []string{"contact", "lifecycle"} {
		t.Run(unavailable, func(t *testing.T) {
			s, p := diplomaticProtocolFixture(t)
			var err error
			s, err = InitializeDiplomaticProtocol(s, p)
			if err != nil {
				t.Fatal(err)
			}
			s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
			s = activeNativeThreatFixture(t, s, "player-a", "player-b", "declare-war")
			original, _ := OwnActiveDiplomaticThreat(s, "player-a", "player-b", "declare-war")
			if unavailable == "contact" {
				relationForPlayers(s, "player-a", "player-b").Contact = false
			} else {
				for n := range s.Players {
					if s.Players[n].ID == "player-b" {
						s.Players[n].Lifecycle = PlayerLeft
					}
				}
			}
			before := s.RetailRNG.Calls
			if err := BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-a"); err != nil {
				t.Fatal(err)
			}
			phase := nativeParticipantPolicy(&s, "player-a").PolicyPhase
			if len(phase.Eligible) != 0 {
				t.Fatal("unavailable source counterpart entered actual policy phase", phase.Eligible)
			}
			remaining, known := OwnActiveDiplomaticThreat(s, "player-a", "player-b", "declare-war")
			if !known || remaining == nil || remaining.ID != original.ID || s.RetailRNG.Calls != before {
				t.Fatal("eligibility filtering retired history or consumed random")
			}
		})
	}
}

func TestNativeDiplomaticPolicyPhaseRejectsReboundAndDuplicateKindReferences(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	s = activeNativeThreatFixture(t, s, "player-a", "player-b", "declare-war")
	s = activeNativeThreatFixture(t, s, "player-a", "player-b", "declare-war")
	if err := BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-a"); err != nil {
		t.Fatal(err)
	}
	original := cloneNativeDiplomaticPolicyPhase(nativeParticipantPolicy(&s, "player-a").PolicyPhase)
	for _, malformed := range []string{"foreign-peer", "proposal-index", "future-generation", "duplicate-kind"} {
		t.Run(malformed, func(t *testing.T) {
			phase := cloneNativeDiplomaticPolicyPhase(original)
			ref := &phase.Eligible[0]
			switch malformed {
			case "foreign-peer":
				ref.ToPlayerID = "absent"
			case "proposal-index":
				ref.ProposalID = "dip:2:1:1"
				ref.ID = ref.ProposalID + ":threat:declare-war"
			case "future-generation":
				ref.Generation = 3
				ref.ProposalID = "dip:1:2:3"
				ref.ID = ref.ProposalID + ":threat:declare-war"
			case "duplicate-kind":
				other := *ref
				other.Generation = 2
				other.ProposalID = "dip:1:2:2"
				other.ID = other.ProposalID + ":threat:declare-war"
				phase.Eligible = append(phase.Eligible, other)
			}
			if err := validateNativeDiplomaticPolicyPhase(s, "player-a", phase); err == nil {
				t.Fatal("rebound/non-oldest phase scope accepted", malformed)
			}
		})
	}
	// Same-round loss of contact after an actual entry does not grant execution
	// merely because an old source marker still names the target.
	relationForPlayers(s, "player-a", "player-b").Contact = false
	if err := ValidateNativeDiplomaticPolicyPhaseAttempt(s, "player-a", "player-b", original.Generation, original.Eligible); err == nil {
		t.Fatal("lost-contact policy attempt authorized")
	}
}
