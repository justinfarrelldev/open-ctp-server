package engine

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestAIWorkPlanningAcceptanceAndResolution(t *testing.T) {
	// Purpose: simultaneous planning advances work once at receipt acceptance,
	// strips it from durable queued orders, and never re-applies it on resolution.
	// Source: engine policyEnvelope/applyPolicyCommand and existing turn-policy-v1
	// semantics, not a claim of original CTP2 AI chronology.
	state := aiWorkFixture()
	state.Phase.Mode = "simultaneous"
	cmd := aiWorkCommand(t, state)
	planned, _, _, err := Apply(state, cmd, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(planned.Policy.Queue) != 1 || len(planned.AIControl.Players) != 1 {
		t.Fatal("planning did not accept command/work together")
	}
	if bytes.Contains(planned.Policy.Queue[0].Payload, []byte(`"ai"`)) || bytes.Contains(planned.Policy.Queue[0].Payload, []byte("governor")) {
		t.Fatal("private work stored in queued ordinary order")
	}
	closeA := fixtureCommand()
	closeA.ID = "close-a"
	closeA.Type = CommandRoundComplete
	closeA.AI = &AIWorkTransition{ExpectedSequence: 1, ExpectedHash: planned.AIControl.Players[0].ContentHash, Next: aiWork(t, "player-a", 1, 2, "turn-closed")}
	waiting, _, _, err := Apply(planned, closeA, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	closeB := fixtureCommand()
	closeB.ID = "close-b"
	closeB.ActorPlayerID = "player-b"
	closeB.Type = CommandRoundComplete
	resolved, events, _, err := Apply(waiting, closeB, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved.Policy.Queue) != 0 || resolved.Phase.Turn != 2 || len(resolved.AIControl.Players) != 1 || resolved.AIControl.Players[0].Sequence != 2 {
		t.Fatalf("resolution changed accepted work: %+v", resolved.AIControl)
	}
	stored, err := CanonicalStateJSON(waiting)
	if err != nil {
		t.Fatal(err)
	}
	restart, err := DecodeCanonicalStateJSON(stored)
	if err != nil {
		t.Fatal(err)
	}
	restarted, restartedEvents, _, err := Apply(restart, closeB, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	hash, err := GameplayArtifactHash(resolved, events)
	if err != nil {
		t.Fatal(err)
	}
	other, err := GameplayArtifactHash(restarted, restartedEvents)
	if err != nil || hash != other {
		t.Fatal("resolution restart differs")
	}
}

func TestAIWorkTerminalCleanup(t *testing.T) {
	// Purpose: terminal commands discard private pending work in the same ordinary
	// transition, while retaining the explicit policy pin for interpreting saves.
	state := aiWorkFixture()
	state.AIControl.Players = []AIPlayerWork{aiWork(t, "player-a", 1, 1, "pending")}
	command := fixtureCommand()
	command.Type = CommandEndGame
	next, _, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if !next.Terminal.Ended || next.AIControl == nil || len(next.AIControl.Players) != 0 {
		t.Fatal("terminal work not cleaned")
	}
	if len(state.AIControl.Players) != 1 {
		t.Fatal("cleanup mutated original memory")
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCanonicalStateJSON(raw); err != nil {
		t.Fatal(err)
	}
}

func TestAIWorkCanonicalSortDoesNotMutateCaller(t *testing.T) {
	// Purpose: canonical ordering is independent of actor insertion/command order,
	// including nested owned bytes, with no map iteration or pointer tie behavior.
	state := aiWorkFixture()
	state.Players[0].Controller = ControllerAI
	state.AIControl.Players = []AIPlayerWork{aiWork(t, "player-b", 1, 3, "other"), aiWork(t, "player-a", 1, 2, "own")}
	first, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if state.AIControl.Players[0].PlayerID != "player-b" {
		t.Fatal("canonical sorting mutated caller")
	}
	copy := state
	pin := *state.AIControl
	pin.Players = append([]AIPlayerWork(nil), pin.Players...)
	pin.Players[0], pin.Players[1] = pin.Players[1], pin.Players[0]
	copy.AIControl = &pin
	second, err := CanonicalStateJSON(copy)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatal("private work actor order changed canonical bytes")
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(first, &body); err != nil {
		t.Fatal(err)
	}
}
