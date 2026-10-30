package engine

import (
	"strings"
	"testing"
)

func TestAIHistoryFamiliesCoexistThroughQueuedBodiesAndRestart(t *testing.T) {
	state, err := InitializeAIOrdinaryBodyHistory(ordinaryBodyFixture())
	if err != nil {
		t.Fatal(err)
	}
	state, err = InitializeDiplomaticHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	state.Phase.Mode = "simultaneous"
	command := fixtureCommand()
	for _, body := range []struct{ kind, payload string }{{CommandEstablishContact, `{"target_player_id":"player-b"}`}, {CommandSetPublicWorksRate, `{"public_works_percent":58}`}} {
		command.ID = body.kind
		command.Type = body.kind
		command.Payload = []byte(body.payload)
		var events []Event
		state, events, _, err = Apply(state, command, state.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		if events[0].AIObservations != nil {
			t.Fatal("queued intent credited actual body")
		}
		raw, err := CanonicalStateJSON(state)
		if err != nil {
			t.Fatal(err)
		}
		state, err = DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
	}
	command.Type = CommandRoundComplete
	command.ID = "finish-a"
	command.Payload = []byte(`{}`)
	state, _, _, err = Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	command.ID = "finish-b"
	command.ActorPlayerID = "player-b"
	_, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	batch := events[0].AIObservations
	if batch == nil || len(batch.Diplomacy) != 1 || len(batch.OrdinaryBodies) != 1 || batch.DiplomacySchema != AIDiplomaticObservationVersion || batch.OrdinaryBodySchema != AIOrdinaryBodyObservationVersion {
		t.Fatalf("independent actual families lost: %+v", batch)
	}
	if batch.Diplomacy[0].Turn != 2 || batch.OrdinaryBodies[0].Turn != 2 || batch.Diplomacy[0].Ordinal != 0 || batch.OrdinaryBodies[0].Ordinal != 0 {
		t.Fatal("families borrowed chronology or ordinals")
	}
}

func TestAIHistoryVersionFieldsRejectNullAndDuplicatesIndependently(t *testing.T) {
	state := ordinaryBodyFixture()
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"ordinary_body_history_version", "diplomatic_history_version"} {
		for _, extra := range []string{`"` + field + `":null,`, `"` + field + `":"","` + field + `":"",`} {
			malformed := strings.Replace(string(raw), `"ai_control":{`, `"ai_control":{`+extra, 1)
			if _, err := DecodeCanonicalStateJSON([]byte(malformed)); err == nil {
				t.Fatalf("%s null/duplicate history version admitted", field)
			}
		}
	}
}
