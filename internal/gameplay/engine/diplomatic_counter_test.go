package engine

import (
	"encoding/json"
	"testing"
)

func applyNativeDiplomaticFixture(t *testing.T, s State, actor, kind, body string) State {
	t.Helper()
	c := fixtureCommand()
	c.ActorPlayerID = actor
	c.Type = kind
	c.Payload = json.RawMessage(body)
	next, _, _, err := Apply(s, c, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(kind, err)
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	next, err = DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	return next
}

// Source ConsiderCounterResponse2445 and Execute_Agreement1405: FIRST and
// original S/R remain fixed; ORIGINAL S answers counter; first THEN second.
func TestDiplomaticCounterOriginalDirectionFirstThenSecondAndHighwater(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	id, err := NativeDiplomaticProposalID(1, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"proposal_id": id, "target_player_id": "player-b", "kind": "peace"})
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, string(body))
	body, _ = json.Marshal(map[string]any{"proposal_id": id, "second": map[string]string{"kind": "trade"}})
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandCounterAgreement, string(body))
	proposal := s.Proposals[0]
	if proposal.FromPlayerID != "player-a" || proposal.ToPlayerID != "player-b" || proposal.Kind != "peace" || proposal.Counter == nil || proposal.Counter.Second.Kind != "trade" || proposal.ProtocolGeneration != 1 {
		t.Fatal("counter swapped direction/first/birth", proposal)
	}
	if NativeDiplomaticPactActive(s, "player-a", "player-b", "trade") || NativeDiplomaticPactActive(s, "player-a", "player-b", "peace") {
		t.Fatal("intent credited actual pacts")
	}
	c := fixtureCommand()
	c.ActorPlayerID = "player-b"
	c.Type = CommandRespondAgreement
	c.Payload = json.RawMessage(`{"proposal_id":"` + id + `","accept":true}`)
	if _, _, _, err := Apply(s, c, s.Rules, fixtureSources()); err == nil {
		t.Fatal("counter receiver borrowed original sender permission")
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":true}`)
	if len(s.Proposals) != 0 || !NativeDiplomaticPactActive(s, "player-a", "player-b", "peace") || !NativeDiplomaticPactActive(s, "player-a", "player-b", "trade") {
		t.Fatal("actual ordered two-term effect missing", s.DiplomaticProtocol)
	}
	// Retired deterministic identity cannot resurrect; next actual direction birth
	// advances generation while opposite direction remains independently available.
	c.Type = CommandProposeAgreement
	c.ActorPlayerID = "player-a"
	c.Payload = json.RawMessage(`{"proposal_id":"` + id + `","target_player_id":"player-b","kind":"peace"}`)
	if _, _, _, err := Apply(s, c, s.Rules, fixtureSources()); err == nil {
		t.Fatal("retired native generation resurrected")
	}
	nextID, _ := NativeDiplomaticProposalID(1, 2, 2)
	opposite, _ := NativeDiplomaticProposalID(2, 1, 1)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"`+nextID+`","target_player_id":"player-b","kind":"military-pact"}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandProposeAgreement, `{"proposal_id":"`+opposite+`","target_player_id":"player-a","kind":"alliance"}`)
	if len(s.Proposals) != 2 {
		t.Fatal("opposite directional current proposal displaced", s.Proposals)
	}
}
func TestDiplomaticNativePactsDoNotErasePeaceWhenTradeAccepted(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	for n, kind := range []string{"peace", "trade"} {
		id, _ := NativeDiplomaticProposalID(1, 2, uint64(n+1))
		s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"player-b","kind":"`+kind+`"}`)
		s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":true}`)
	}
	if !NativeDiplomaticPactActive(s, "player-a", "player-b", "peace") || !NativeDiplomaticPactActive(s, "player-a", "player-b", "trade") {
		t.Fatal("native separate authoritative pacts collapsed", s.DiplomaticProtocol)
	}
	id, _ := NativeDiplomaticProposalID(1, 2, 3)
	c := fixtureCommand()
	c.Type = CommandProposeAgreement
	c.Payload = json.RawMessage(`{"proposal_id":"` + id + `","target_player_id":"player-b","kind":"union"}`)
	if _, _, _, err := Apply(s, c, s.Rules, fixtureSources()); err == nil {
		t.Fatal("custom union silently relabelled native alliance")
	}
}

func TestDiplomaticNativeWarEndsActualPactsOnceWithoutErasingOtherPairs(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	index := 3
	s.Players = append(s.Players, Player{ID: "player-c", NationID: "nation-c", Lifecycle: PlayerActive, Controller: ControllerHuman, NativeIndex: &index})
	s.Nations = append(s.Nations, Nation{ID: "nation-c", CivilizationID: "CIV_FIXTURE"})
	s.Phase.ActivePlayerOrder = append(s.Phase.ActivePlayerOrder, "player-c")
	if err := InitializeNativePlayerIdentity(&s, "player-c", "male", p); err != nil {
		t.Fatal(err)
	}
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	s = applyNativeDiplomaticFixture(t, s, "player-c", CommandEstablishContact, `{"target_player_id":"player-a"}`)
	other, _ := NativeDiplomaticProposalID(3, 1, 1)
	s = applyNativeDiplomaticFixture(t, s, "player-c", CommandProposeAgreement, `{"proposal_id":"`+other+`","target_player_id":"player-a","kind":"trade"}`)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandRespondAgreement, `{"proposal_id":"`+other+`","accept":true}`)
	for n, kind := range []string{"peace", "trade", "military-pact", "alliance"} {
		id, _ := NativeDiplomaticProposalID(1, 2, uint64(n+1))
		s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"player-b","kind":"`+kind+`"}`)
		s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":true}`)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandSetWar, `{"target_player_id":"player-a","at_war":true}`)
	for _, pact := range s.DiplomaticProtocol.Pacts {
		if pact.B == "player-c" {
			if pact.EndedTurn != nil || !NativeDiplomaticPactActive(s, pact.A, pact.B, pact.Kind) {
				t.Fatal("other pair was cancelled", pact)
			}
			continue
		}
		if pact.EndedTurn == nil || *pact.EndedTurn != 1 || NativeDiplomaticPactActive(s, pact.A, pact.B, pact.Kind) {
			t.Fatal("declared war retained actual pact", pact)
		}
	}
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandSetWar, `{"target_player_id":"player-a","at_war":true}`)
	for _, pact := range s.DiplomaticProtocol.Pacts {
		if pact.B == "player-c" {
			if pact.EndedTurn != nil || !NativeDiplomaticPactActive(s, pact.A, pact.B, pact.Kind) {
				t.Fatal("other pair was cancelled", pact)
			}
			continue
		}
		if pact.EndedTurn == nil || *pact.EndedTurn != 1 {
			t.Fatal("repeated war rebound first actual pact end", pact)
		}
	}
}
