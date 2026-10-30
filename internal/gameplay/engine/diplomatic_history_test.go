package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

// Diplomat::AddAgreement/Execute_Agreement require actual response terms even
// after canonical proposal removal. Seed/round are fixtureState's 3/1.
func TestDiplomaticHistoryActualContactProposalResponseRestartAndLegacy(t *testing.T) {
	state := aiCityObservationFixture()
	var err error
	state, err = InitializeDiplomaticHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	if state.AIControl.DiplomaticHistoryVersion != AIDiplomaticObservationVersion {
		t.Fatal("missing explicit baseline")
	}
	apply := func(actor, kind, body string) AIDiplomaticObservation {
		t.Helper()
		c := fixtureCommand()
		c.ActorPlayerID = actor
		c.Type = kind
		c.Payload = json.RawMessage(body)
		next, events, _, err := Apply(state, c, state.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(state.RNG, next.RNG) {
			t.Fatal("journal consumed RNG")
		}
		if events[0].AIObservations == nil || len(events[0].AIObservations.Diplomacy) != 1 {
			t.Fatalf("missing actual owner evidence %+v", events)
		}
		f := events[0].AIObservations.Diplomacy[0]
		raw, err := CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		state, err = DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	f := apply("player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	if f.Kind != "contact" || f.PlayerID != "player-a" || f.FromPlayerID != "player-a" || f.ToPlayerID != "player-b" {
		t.Fatalf("contact %+v", f)
	}
	f = apply("player-a", CommandProposeAgreement, `{"proposal_id":"p","target_player_id":"player-b","kind":"trade"}`)
	if f.Kind != "proposed" || f.ProposalID != "p" || f.Term != "trade" || f.CreatedTurn != 1 {
		t.Fatalf("proposal %+v", f)
	}
	f = apply("player-b", CommandRespondAgreement, `{"proposal_id":"p","accept":true}`)
	if f.Kind != "responded" || !f.Accept || f.FromPlayerID != "player-a" || f.ToPlayerID != "player-b" || f.ProposalID != "p" || f.Term != "trade" || len(state.Proposals) != 0 {
		t.Fatalf("response %+v", f)
	}
	legacy := aiCityObservationFixture()
	c := fixtureCommand()
	c.Type = CommandEstablishContact
	c.Payload = json.RawMessage(`{"target_player_id":"player-b"}`)
	_, events, _, err := Apply(legacy, c, legacy.Rules, fixtureSources())
	if err != nil || events[0].AIObservations != nil {
		t.Fatal("old AIControl migrated", err)
	}
	if _, err := InitializeDiplomaticHistory(state); err != nil {
		t.Fatal("same activation should be idempotent", err)
	}
	legacy.Revision = 1
	if _, err := InitializeDiplomaticHistory(legacy); err == nil {
		t.Fatal("fabricated old baseline")
	}
}
func TestDiplomaticHistoryRejectsUnknownVersionAndRejectedCommand(t *testing.T) {
	state := aiCityObservationFixture()
	state.AIControl.DiplomaticHistoryVersion = "future"
	if err := ValidateState(state); err == nil {
		t.Fatal("unknown history admitted")
	}
	state = aiCityObservationFixture()
	state, err := InitializeDiplomaticHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	c := fixtureCommand()
	c.Type = CommandProposeAgreement
	c.Payload = json.RawMessage(`{"proposal_id":"p","target_player_id":"player-b","kind":"trade"}`)
	_, events, _, err := Apply(state, c, state.Rules, fixtureSources())
	if err == nil || len(events) != 0 || state.AIObservationTrace != nil {
		t.Fatal("failed trial published history")
	}
}
