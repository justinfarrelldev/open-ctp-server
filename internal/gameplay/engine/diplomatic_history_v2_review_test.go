package engine

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestDiplomaticV2EvidenceMissingNullDuplicateAndFutureRejected(t *testing.T) {
	for _, raw := range []string{`{}`, `{"war":null,"peace":false,"trade":false}`, `{"war":false,"war":true,"peace":false,"trade":false}`, `{"war":false,"peace":false,"trade":false,"hidden":true}`} {
		var e DiplomaticEventEvidence
		if err := json.Unmarshal([]byte(raw), &e); err == nil {
			t.Fatal("malformed prewar proof admitted", raw)
		}
	}
}
func TestDiplomaticV2ActualBattleKeepsPrewarAndLegacyRNG(t *testing.T) {
	s := combatState()
	s.AIControl = &AIControlState{Version: AIControllerVersion, GameID: 7, RulesHash: s.Rules.ContentHash, CatalogHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	for n := range s.Players {
		s.Players[n].Controller = ControllerAI
	}
	var err error
	s, err = InitializeDiplomaticHistoryV2(s)
	if err != nil {
		t.Fatal(err)
	}
	// Actual shared combat, not a direct arithmetic event fixture.
	next, events, _, err := Apply(s, combatCommand(), s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	f := events[0].AIObservations.Diplomacy
	if len(f) < 4 || f[0].Kind != "hot-attack" || f[1].Kind != "hot-attack" || f[0].Evidence == nil || f[0].Evidence.War || f[2].Kind != "war" {
		t.Fatal("battle source order/prewar evidence", f)
	}
	legacy := s
	legacy.AIControl = cloneAIControl(s.AIControl)
	legacy.AIControl.DiplomaticHistoryVersion = ""
	control, _, _, err := Apply(legacy, combatCommand(), legacy.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(next.RNG)
	b, _ := json.Marshal(control.RNG)
	if string(a) != string(b) || len(next.Units) != len(control.Units) {
		t.Fatal("journal changed combat/RNG")
	}
}

func TestDiplomaticV2ActualEmptyCityLossHasOneUnattributedLocalMarker(t *testing.T) {
	s := aiCityObservationFixture()
	runtimeState := runtimeStartedState(t)
	s.Rules = serverOwnedRulesPin(t)
	s.Nations = runtimeState.Nations
	s.AIControl.RulesHash = s.Rules.ContentHash
	s.Tiles[1].X = 1
	s.Tiles[0].OwnerID = "player-a"
	s.Phase.ActivePlayerIndex = 1
	s.Units = []Unit{{ID: "invader", OwnerID: "player-b", TileID: "foreign", Domain: DomainLand, Movement: 2, MaxMovement: 2, Health: 10, MaxHealth: 10}}
	s.Cities = []City{{ID: "owned", OwnerID: "player-a", TileID: "home", Population: 3}}
	var err error
	s, err = InitializeDiplomaticHistoryV2(s)
	if err != nil {
		t.Fatal(err)
	}
	setWarState(&s, "player-b", "player-a", true)
	s.AIObservationTrace = nil
	c := fixtureCommand()
	c.ActorPlayerID = "player-b"
	c.Type = CommandMoveUnit
	c.Payload = json.RawMessage(`{"unit_id":"invader","path":["home"]}`)
	next, events, _, err := Apply(s, c, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, f := range events[0].AIObservations.Diplomacy {
		if f.Kind == "local-regard-unsupported" {
			count++
			if f.PlayerID != "player-a" || f.FromPlayerID != "player-a" || f.ToPlayerID != "player-a" {
				t.Fatal("loss invented actor attribution", f)
			}
		}
	}
	if count != 1 || next.Cities[0].OwnerID != "player-b" {
		t.Fatal("real noncombat own loss lacked exactly one marker", count, events)
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCanonicalStateJSON(raw); err != nil {
		t.Fatal("restart", err)
	}
}

func TestDiplomaticV2CityLossMarkerHasNoCovertCauseOrForeignCanary(t *testing.T) {
	s, err := InitializeDiplomaticHistoryV2(aiCityObservationFixture())
	if err != nil {
		t.Fatal(err)
	}
	s.Cities = []City{{ID: "own-city", OwnerID: "player-a", TileID: "home", Population: 3}}
	s.Players = append(s.Players, Player{ID: "COVERT_INSTIGATOR_CANARY", Lifecycle: PlayerActive, Controller: ControllerHuman})
	// This SAME shared revolt callback also serves successful covert incitement;
	// it has actual own loss/new rebel ownership but NO disclosed instigator.
	transferRevoltingCity(&s, &s.Cities[0])
	batch := takeAIObservationBatch(&s)
	if batch == nil || len(batch.Diplomacy) != 1 {
		t.Fatal("single actual own callback", batch)
	}
	f := batch.Diplomacy[0]
	raw, _ := json.Marshal(f)
	if f.Kind != "local-regard-unsupported" || f.Reason != "city-loss" || f.FromPlayerID != "player-a" || f.ToPlayerID != "player-a" || bytes.Contains(raw, []byte("CANARY")) || bytes.Contains(raw, []byte("rebels")) {
		t.Fatal("unsupported marker invented covert attribution", string(raw))
	}
	if err := ValidateAIDiplomaticObservationV2(f, "player-a", 1); err != nil {
		t.Fatal(err)
	}
	if err := ValidateAIDiplomaticObservation(f, "player-a", 1); err == nil {
		t.Fatal("legacy V1 admitted future callback")
	}
	f.ToPlayerID = "COVERT_INSTIGATOR_CANARY"
	if err := ValidateAIDiplomaticObservationV2(f, "player-a", 1); err == nil {
		t.Fatal("foreign source substituted for closed self marker")
	}
}
