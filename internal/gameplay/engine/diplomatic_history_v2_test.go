package engine

import (
	"encoding/json"
	"testing"
)

// Source Diplomat::BeginTurn/LogViolationEvent: actual round and pre-war edge,
// fixture seed3/turn1. V2 is an explicit fresh profile, never a V1 migration.
func TestDiplomaticV2ActualAttackBeforeWarAndRoundBoundary(t *testing.T) {
	s, err := InitializeDiplomaticHistoryV2(aiCityObservationFixture())
	if err != nil {
		t.Fatal(err)
	}
	c := fixtureCommand()
	c.Type = CommandRoundComplete
	c.Payload = json.RawMessage(`{}`)
	next, ev, _, err := Apply(s, c, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	batch := ev[0].AIObservations
	if batch == nil || batch.DiplomacySchema != AIDiplomaticObservationVersion2 || len(batch.Diplomacy) != 1 || batch.Diplomacy[0].Kind != "turn-start" || batch.Diplomacy[0].Turn != 2 || batch.Diplomacy[0].PlayerID != "player-a" || next.Phase.Turn != 2 {
		t.Fatalf("actual owner turn boundary %+v", batch)
	}
	old := aiCityObservationFixture()
	old, err = InitializeDiplomaticHistory(old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InitializeDiplomaticHistoryV2(old); err == nil {
		t.Fatal("V1 baseline migrated")
	}
	// The actual combat entry hook must retain treaty state BEFORE setWarState.
	s.Diplomacy = []DiplomaticRelation{{ID: "player-a:player-b", PlayerAID: "player-a", PlayerBID: "player-b", Contact: true, Treaty: "peace", Trade: true}}
	recordDiplomaticHotAttack(&s, "player-b", "player-a")
	f := s.AIObservationTrace.diplomacy[0]
	if f.Kind != "hot-attack" || f.Evidence == nil || f.Evidence.War || !f.Evidence.Peace || !f.Evidence.Trade || f.FromPlayerID != "player-b" {
		t.Fatal("prewar bilateral facts lost", f)
	}
}

func TestDiplomaticV2WarRetainsActualOrdinaryInitiator(t *testing.T) {
	s, err := InitializeDiplomaticHistoryV2(aiCityObservationFixture())
	if err != nil {
		t.Fatal(err)
	}
	s.Phase.ActivePlayerIndex = 1
	c := fixtureCommand()
	c.ActorPlayerID = "player-b"
	c.Type = CommandSetWar
	c.Payload = json.RawMessage(`{"target_player_id":"player-a","at_war":true}`)
	_, events, _, err := Apply(s, c, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	got := events[0].AIObservations.Diplomacy
	if len(got) != 1 || got[0].Kind != "war" || got[0].FromPlayerID != "player-b" || got[0].ToPlayerID != "player-a" {
		t.Fatal("normalized pair invented declaration sender", got)
	}
}

func TestDiplomaticV2ResponseQuotesActualLegacyPactsNotIntent(t *testing.T) {
	s, err := InitializeDiplomaticHistoryV2(aiCityObservationFixture())
	if err != nil {
		t.Fatal(err)
	}
	apply := func(actor, kind, body string) AIDiplomaticObservation {
		t.Helper()
		c := fixtureCommand()
		c.ActorPlayerID = actor
		c.Type = kind
		c.Payload = json.RawMessage(body)
		next, events, _, err := Apply(s, c, s.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		s = next
		return events[0].AIObservations.Diplomacy[0]
	}
	apply("player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	apply("player-a", CommandProposeAgreement, `{"proposal_id":"peace","target_player_id":"player-b","kind":"peace"}`)
	peace := apply("player-b", CommandRespondAgreement, `{"proposal_id":"peace","accept":true}`)
	if peace.Evidence == nil || !peace.Evidence.Peace || peace.Evidence.Trade || peace.Evidence.War {
		t.Fatal("accepted actual peace unavailable", peace)
	}
	apply("player-a", CommandProposeAgreement, `{"proposal_id":"trade","target_player_id":"player-b","kind":"trade"}`)
	trade := apply("player-b", CommandRespondAgreement, `{"proposal_id":"trade","accept":true}`)
	if trade.Evidence == nil || trade.Evidence.Peace || !trade.Evidence.Trade || trade.Evidence.War {
		t.Fatal("legacy trade erasure falsely retained native separate peace", trade)
	}
}

func TestDiplomaticV2CannotDowngradeViaV1Initializer(t *testing.T) {
	s, err := InitializeDiplomaticHistoryV2(aiCityObservationFixture())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InitializeDiplomaticHistory(s); err == nil {
		t.Fatal("existing explicit V2 birth was silently rebound to V1")
	}
}
