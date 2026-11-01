package engine

import (
	"context"
	"encoding/json"
	"testing"
)

func activeNativeThreatFixture(t *testing.T, s State, actor, target, kind string) State {
	t.Helper()
	from, _ := playerByIDValue(s, actor)
	to, _ := playerByIDValue(s, target)
	d := nativeDirection(s.DiplomaticProtocol, actor, target, false)
	generation := uint64(1)
	if d != nil {
		generation = d.Generation + 1
	}
	id, _ := NativeDiplomaticProposalID(*from.NativeIndex, *to.NativeIndex, generation)
	s = applyNativeDiplomaticFixture(t, s, actor, CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"`+target+`","kind":"trade"}`)
	s = applyNativeDiplomaticFixture(t, s, target, CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":false}`)
	s = applyNativeDiplomaticFixture(t, s, actor, CommandThreatenAgreement, `{"proposal_id":"`+id+`","threat":{"kind":"`+kind+`"}}`)
	return applyNativeDiplomaticFixture(t, s, target, CommandRespondThreat, `{"proposal_id":"`+id+`","accept":false}`)
}
func TestDiplomaticFollowThroughLawfulWarThenEmbargoUsesOneActualPhaseWithoutDraw(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	s = activeNativeThreatFixture(t, s, "player-a", "player-b", "declare-war")
	s = activeNativeThreatFixture(t, s, "player-a", "player-b", "trade-embargo")
	err = BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-a")
	if err != nil {
		t.Fatal(err)
	}
	phase := cloneNativeDiplomaticPolicyPhase(nativeParticipantPolicy(&s, "player-a").PolicyPhase)
	before := s.RetailRNG.Calls
	payload, _ := json.Marshal(nativeFollowThroughPayload{TargetPlayerID: "player-b", PhaseGeneration: phase.Generation, Threats: phase.Eligible})
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandDiplomaticFollowThrough, string(payload))
	if !playersAtWar(s, "player-a", "player-b") || s.RetailRNG.Calls != before {
		t.Fatal("lawful war didn't short-circuit native shared draw")
	}
	d := nativeDirection(s.DiplomaticProtocol, "player-a", "player-b", false)
	if d.Embargo {
		t.Fatal("embargo must see earlier actual war and skip its setter/draw")
	}
	for _, kind := range []string{"declare-war", "trade-embargo"} {
		threat, known := OwnActiveDiplomaticThreat(s, "player-a", "player-b", kind)
		if !known || threat != nil {
			t.Fatal("source-ordered removal failed", kind)
		}
	}
	c := fixtureCommand()
	c.Type = CommandDiplomaticFollowThrough
	c.Payload = payload
	if _, _, _, err := Apply(s, c, s.Rules, fixtureSources()); err == nil {
		t.Fatal("actual phase retried consumed scope")
	}
}

func TestDiplomaticFollowThroughActualNativeGlobalMissRetainsWarRetiresEmbargo(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	// Fixed source RandGen.cpp seed123 offset1: next values552583698 and347644876,
	// modulo100 =98 and76, both >= .5*100. Not a chooser forecast or trial draw.
	_ = s.RetailRNG.Next(100)
	s = activeNativeThreatFixture(t, s, "player-b", "player-a", "declare-war")
	s = activeNativeThreatFixture(t, s, "player-b", "player-a", "trade-embargo")
	if err := BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-b"); err != nil {
		t.Fatal(err)
	}
	phase := cloneNativeDiplomaticPolicyPhase(nativeParticipantPolicy(&s, "player-b").PolicyPhase)
	payload, _ := json.Marshal(nativeFollowThroughPayload{TargetPlayerID: "player-a", PhaseGeneration: phase.Generation, Threats: phase.Eligible})
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandDiplomaticFollowThrough, string(payload))
	if playersAtWar(s, "player-a", "player-b") || s.RetailRNG.Calls != 3 {
		t.Fatal("misses did not consume exact SAME native stream")
	}
	war, _ := OwnActiveDiplomaticThreat(s, "player-b", "player-a", "declare-war")
	embargo, _ := OwnActiveDiplomaticThreat(s, "player-b", "player-a", "trade-embargo")
	if war == nil || embargo != nil {
		t.Fatal("war miss must remain, embargo independently always retires")
	}
	before, _ := CanonicalStateJSON(s)
	c := fixtureCommand()
	c.ActorPlayerID = "player-b"
	c.Type = CommandDiplomaticFollowThrough
	c.Payload = payload
	if _, _, _, err := Apply(s, c, s.Rules, fixtureSources()); err == nil {
		t.Fatal("native miss retried phase")
	}
	after, _ := CanonicalStateJSON(s)
	if string(before) != string(after) {
		t.Fatal("rejected retry mutated RNG/state")
	}
}

func TestDiplomaticActiveThreatFIFOIsNotSupersededByNewSameKindNegotiation(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	_ = s.RetailRNG.Next(100) // source offset1 ->98 war MISS
	s = activeNativeThreatFixture(t, s, "player-b", "player-a", "declare-war")
	old, _ := OwnActiveDiplomaticThreat(s, "player-b", "player-a", "declare-war")
	oldID := old.ID
	if err := BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-b"); err != nil {
		t.Fatal(err)
	}
	phase := cloneNativeDiplomaticPolicyPhase(nativeParticipantPolicy(&s, "player-b").PolicyPhase)
	payload, _ := json.Marshal(nativeFollowThroughPayload{TargetPlayerID: "player-a", PhaseGeneration: phase.Generation, Threats: phase.Eligible})
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandDiplomaticFollowThrough, string(payload))
	s = activeNativeThreatFixture(t, s, "player-b", "player-a", "declare-war")
	first, known := OwnActiveDiplomaticThreat(s, "player-b", "player-a", "declare-war")
	if !known || first == nil || first.ID != oldID {
		t.Fatal("new same-kind proposal/threat erased older actual missed threat")
	}
	s.Phase.Turn = 2
	if err := BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-b"); err != nil {
		t.Fatal(err)
	}
	phase = cloneNativeDiplomaticPolicyPhase(nativeParticipantPolicy(&s, "player-b").PolicyPhase)
	if len(phase.Eligible) != 1 || phase.Eligible[0].ID != oldID {
		t.Fatal("source HasThreat must choose OLDEST active, not latest/all")
	}
}

// A genuine SetDiplomaticState cohort is frozen at entry. A later ordinary
// proposal/rejection may issue another kind, but it must wait for the next
// actual phase, not borrow this earlier marker. Lawful P1/seed123: war consumes
// no draws; later embargo remains ACTIVE with no follow-through receipt.
func TestDiplomaticFollowThroughDoesNotConsumeLaterBornKindOutsideFrozenPhase(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	s = activeNativeThreatFixture(t, s, "player-a", "player-b", "declare-war")
	if err := BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-a"); err != nil {
		t.Fatal(err)
	}
	phase := cloneNativeDiplomaticPolicyPhase(nativeParticipantPolicy(&s, "player-a").PolicyPhase)
	s = activeNativeThreatFixture(t, s, "player-a", "player-b", "trade-embargo")
	later, _ := OwnActiveDiplomaticThreat(s, "player-a", "player-b", "trade-embargo")
	payload, _ := json.Marshal(nativeFollowThroughPayload{TargetPlayerID: "player-b", PhaseGeneration: phase.Generation, Threats: phase.Eligible})
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandDiplomaticFollowThrough, string(payload))
	remaining, known := OwnActiveDiplomaticThreat(s, "player-a", "player-b", "trade-embargo")
	if !known || remaining == nil || remaining.ID != later.ID {
		t.Fatal("later kind was retired outside actual frozen phase")
	}
	if s.RetailRNG.Calls != 0 || !playersAtWar(s, "player-a", "player-b") {
		t.Fatal("lawful war ordering or no-draw changed")
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	s, err = DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	s.Phase.Turn = 2
	if err := BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-a"); err != nil {
		t.Fatal(err)
	}
	phase = cloneNativeDiplomaticPolicyPhase(nativeParticipantPolicy(&s, "player-a").PolicyPhase)
	if len(phase.Eligible) != 1 || phase.Eligible[0].ID != later.ID {
		t.Fatal("next actual phase lost later kind")
	}
	payload, _ = json.Marshal(nativeFollowThroughPayload{TargetPlayerID: "player-b", PhaseGeneration: phase.Generation, Threats: phase.Eligible})
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandDiplomaticFollowThrough, string(payload))
	if remaining, _ := OwnActiveDiplomaticThreat(s, "player-a", "player-b", "trade-embargo"); remaining != nil {
		t.Fatal("eligible next-phase embargo was not retired")
	}
}
