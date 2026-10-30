package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Source: CtpAi::BeginTurn early scalar chronology. A later matching snapshot
// cannot prove SetResearch/SetGovernment accepted in the earlier phase. This
// journal records actual ordinary bodies, NOT planning acceptance, and adds no
// permission, IDs or RNG. Fixed fixture turn1/seed; source body payload58.
func ordinaryBodyFixture() State {
	state := aiWorkFixture()
	state.Nations = []Nation{{ID: "nation-a"}, {ID: "nation-b"}}
	return state
}

func TestAIOrdinaryBodiesActualAcceptedCommandAndRestart(t *testing.T) {
	before := ordinaryBodyFixture()
	state, err := InitializeAIOrdinaryBodyHistory(before)
	if err != nil {
		t.Fatal(err)
	}
	if before.AIControl.OrdinaryBodyHistoryVersion != "" {
		t.Fatal("constructor mutated caller")
	}
	command := fixtureCommand()
	command.Type = CommandSetPublicWorksRate
	command.Payload = []byte(`{"public_works_percent":58}`)
	next, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	batch := events[0].AIObservations
	if batch == nil || batch.OrdinaryBodySchema != AIOrdinaryBodyObservationVersion || len(batch.OrdinaryBodies) != 1 {
		t.Fatalf("missing actual body: %+v", batch)
	}
	fact := batch.OrdinaryBodies[0]
	if fact.Ordinal != 0 || fact.Turn != 1 || fact.PlayerID != "player-a" || fact.CommandID != command.ID || fact.CommandType != command.Type || fact.EventType != EventPublicWorksRateChanged || !bytes.Equal(fact.CommandPayload, command.Payload) || !bytes.Equal(fact.BodyPayload, command.Payload) {
		t.Fatalf("wrong body: %+v", fact)
	}
	if !reflect.DeepEqual(next.RNG, state.RNG) || next.EventSequence != 1 || next.Revision != 1 {
		t.Fatal("journal added resource/sequence/RNG work")
	}
	raw, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	var restored []Event
	if err = json.Unmarshal(raw, &restored); err != nil || !reflect.DeepEqual(events, restored) {
		t.Fatalf("event reload: %v", err)
	}
	canonical, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(canonical)
	if err != nil || loaded.AIControl.OrdinaryBodyHistoryVersion != AIOrdinaryBodyObservationVersion {
		t.Fatalf("policy restart: %v", err)
	}
	// Ordinary rejection publishes neither private body nor mechanics memory.
	bad := command
	bad.Payload = []byte(`{"public_works_percent":101}`)
	if _, events, _, err := Apply(state, bad, state.Rules, fixtureSources()); err == nil || events != nil {
		t.Fatal("rejected body published")
	}
	// A stale work CAS must fail before the same ordinary body can be published.
	bad = command
	bad.AI = &AIWorkTransition{ExpectedSequence: 5, Next: aiWork(t, "player-a", 1, 6, "early")}
	if _, events, _, err := Apply(state, bad, state.Rules, fixtureSources()); err == nil || events != nil {
		t.Fatal("stale CAS published body")
	}
}

func TestAIOrdinaryBodyTraceOwnsPayloadsAndDiscardsCallerProof(t *testing.T) {
	state, err := InitializeAIOrdinaryBodyHistory(ordinaryBodyFixture())
	if err != nil {
		t.Fatal(err)
	}
	command := fixtureCommand()
	command.Type = CommandSetPublicWorksRate
	command.Payload = []byte(`{"public_works_percent":58,"ignored":"PRIVATE_CALLER_CANARY"}`)
	state.AIObservationTrace = &aiObservationTrace{ordinaryBodies: []AIOrdinaryBodyObservation{{CommandID: "FORGED_CALLER_PROOF"}}}
	next, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(events[0].AIObservations.OrdinaryBodies) != 1 || events[0].AIObservations.OrdinaryBodies[0].CommandID == "FORGED_CALLER_PROOF" {
		t.Fatal("caller trace laundered into accepted evidence")
	}
	fact := events[0].AIObservations.OrdinaryBodies[0]
	if bytes.Contains(fact.CommandPayload, []byte("CANARY")) {
		t.Fatal("ignored caller fields crossed ordinary body boundary")
	}
	command.Payload = []byte(`{"public_works_percent":37}`)
	recordAIOrdinaryBody(&next, command, EventPublicWorksRateChanged, command.Payload)
	copy := State{}
	copyAIObservationTrace(&copy, next)
	copy.AIObservationTrace.ordinaryBodies[0].BodyPayload[0] = 'x'
	if next.AIObservationTrace.ordinaryBodies[0].BodyPayload[0] == 'x' {
		t.Fatal("trial aliases body payload")
	}
}

func TestAIOrdinaryBodyJournalAllFiveActualSharedBodies(t *testing.T) {
	state := runtimeStartedState(t)
	state.Players[0].Controller = ControllerAI
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	runtime.Governments = []rules.RuntimeGovernmentDefinition{{ID: "GOVERNMENT_BODY"}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = RulesPin{Version: runtime.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	state.AIControl = &AIControlState{Version: AIControllerVersion, GameID: 7, RulesHash: hash, CatalogHash: strings.Repeat("b", 64)}
	state, err = InitializeAIOrdinaryBodyHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []struct{ kind, payload, event string }{
		{CommandSetGovernment, `{"government_id":"GOVERNMENT_BODY"}`, EventGovernmentChanged},
		{CommandSetPublicWorksRate, `{"public_works_percent":58}`, EventPublicWorksRateChanged},
		{CommandSetScienceRate, `{"science_percent":37}`, EventScienceRateChanged},
		{CommandSetResearch, `{"advance_id":"ADVANCE_SYNTHETIC_ROOT"}`, "research.selected"},
		{CommandSetReadiness, `{"readiness":"war"}`, EventReadinessChanged},
	} {
		command := fixtureCommand()
		command.ID = body.kind
		command.Type = body.kind
		command.Payload = []byte(body.payload)
		var events []Event
		state, events, _, err = Apply(state, command, state.Rules, fixtureSources())
		if err != nil {
			t.Fatalf("%s: %v", body.kind, err)
		}
		if events[0].AIObservations == nil || len(events[0].AIObservations.OrdinaryBodies) != 1 {
			t.Fatalf("%s missing actual body", body.kind)
		}
		fact := events[0].AIObservations.OrdinaryBodies[0]
		if fact.EventType != body.event || !bytes.Equal(fact.BodyPayload, []byte(body.payload)) {
			t.Fatalf("%s wrong actual proof %+v", body.kind, fact)
		}
	}
}

func TestAIOrdinaryBodyHistoryOnlyFreshExplicitPolicy(t *testing.T) {
	state := ordinaryBodyFixture()
	command := fixtureCommand()
	command.Type = CommandSetScienceRate
	command.Payload = []byte(`{"science_percent":37}`)
	_, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil || events[0].AIObservations != nil {
		t.Fatal("legacy acquired journal", err)
	}
	for _, mutate := range []func(*State){func(s *State) { s.Revision = 1 }, func(s *State) { s.EventSequence = 1 }, func(s *State) { s.Phase.Turn = 2 }, func(s *State) { s.AIControl = nil }, func(s *State) { s.AIControl.Players = []AIPlayerWork{aiWork(t, "player-a", 1, 1, "old")} }} {
		candidate, err := canonicalClone(state)
		if err != nil {
			t.Fatal(err)
		}
		mutate(&candidate)
		if _, err := InitializeAIOrdinaryBodyHistory(candidate); err == nil {
			t.Fatal("nonfresh history silently reconstructed")
		}
	}
	state, err = InitializeAIOrdinaryBodyHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	state.AIControl.OrdinaryBodyHistoryVersion = "future"
	if err := ValidateState(state); err == nil {
		t.Fatal("unknown history version admitted")
	}
}

func TestAIOrdinaryBodiesQueuedAcceptanceIsNotBodyAndReplayOrderSurvives(t *testing.T) {
	state, err := InitializeAIOrdinaryBodyHistory(ordinaryBodyFixture())
	if err != nil {
		t.Fatal(err)
	}
	state.Phase.Mode = "simultaneous"
	command := fixtureCommand()
	command.Type = CommandSetPublicWorksRate
	for _, request := range []struct{ id, payload string }{{"first", `{"public_works_percent":58}`}, {"second", `{"public_works_percent":37}`}} {
		command.ID = request.id
		command.Payload = []byte(request.payload)
		var events []Event
		state, events, _, err = Apply(state, command, state.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		if events[0].AIObservations != nil {
			t.Fatal("planning manufactured body proof")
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
	command.Payload = []byte(`{}`)
	command.ID = "complete-a"
	state, _, _, err = Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	command.ActorPlayerID = "player-b"
	command.ID = "complete-b"
	var events []Event
	state, events, _, err = Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	batch := events[0].AIObservations
	if batch == nil || len(batch.OrdinaryBodies) != 2 || batch.OrdinaryBodies[0].CommandID != "first" || batch.OrdinaryBodies[1].CommandID != "second" || batch.OrdinaryBodies[0].Turn != 2 || batch.OrdinaryBodies[1].Ordinal != 1 {
		t.Fatalf("accepted chronology=%+v", batch)
	}
	if *state.Nations[0].PublicWorksPercent != 37 {
		t.Fatal("fixture didn't overwrite snapshot")
	}
}
