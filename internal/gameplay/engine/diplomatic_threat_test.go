package engine

import (
	"encoding/json"
	"testing"
)

func TestDiplomaticThreatAcceptsOriginalFirstOnlyNotCounterSecond(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	id, _ := NativeDiplomaticProposalID(1, 2, 1)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"player-b","kind":"peace"}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandCounterAgreement, `{"proposal_id":"`+id+`","second":{"kind":"trade"}}`)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandThreatenAgreement, `{"proposal_id":"`+id+`","threat":{"kind":"declare-war"}}`)
	if len(s.Proposals) != 1 || s.Proposals[0].Kind != "peace" || s.Proposals[0].Counter != nil || s.Proposals[0].Threat == nil || s.Proposals[0].FromPlayerID != "player-a" || s.Proposals[0].ToPlayerID != "player-b" {
		t.Fatal("threat changed original direction/first or reused counter", s.Proposals)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondThreat, `{"proposal_id":"`+id+`","accept":true}`)
	if !NativeDiplomaticPactActive(s, "player-a", "player-b", "peace") || NativeDiplomaticPactActive(s, "player-a", "player-b", "trade") {
		t.Fatal("native AddAgreement1254 threat acceptance applied countersecond", s.DiplomaticProtocol)
	}
	if threat, known := OwnActiveDiplomaticThreat(s, "player-a", "player-b", "declare-war"); known && threat != nil {
		t.Fatal("accepted real threat became active follow-through", threat)
	}
}
func TestDiplomaticThreatRejectedCreatesActualTypedActiveOnce(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	id, _ := NativeDiplomaticProposalID(1, 2, 1)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"player-b","kind":"trade"}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":false}`)
	c := fixtureCommand()
	c.Type = CommandThreatenAgreement
	c.ActorPlayerID = "player-b"
	c.Payload = json.RawMessage(`{"proposal_id":"` + id + `","threat":{"kind":"declare-war"}}`)
	if _, _, _, err := Apply(s, c, s.Rules, fixtureSources()); err == nil {
		t.Fatal("AI069 wrong original sender was permitted")
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandThreatenAgreement, string(c.Payload))
	if threat, known := OwnActiveDiplomaticThreat(s, "player-a", "player-b", "declare-war"); !known || threat != nil {
		t.Fatal("message intent credited actual active threat", threat, known)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondThreat, `{"proposal_id":"`+id+`","accept":false}`)
	threat, known := OwnActiveDiplomaticThreat(s, "player-a", "player-b", "declare-war")
	if !known || threat == nil || threat.EndedTurn != nil || threat.Generation != 1 || threat.ProposalID != id || threat.FromPlayerID != "player-a" || threat.ToPlayerID != "player-b" {
		t.Fatal("AI063 nil active sentinel/actual birth", threat, known)
	}
	c.Type = CommandRespondThreat
	c.Payload = json.RawMessage(`{"proposal_id":"` + id + `","accept":false}`)
	if _, _, _, err := Apply(s, c, s.Rules, fixtureSources()); err == nil {
		t.Fatal("replayed response recreated same active threat")
	}
}
