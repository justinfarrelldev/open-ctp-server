package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

func aiWorkFixture() State {
	s := fixtureState()
	for i := range s.Players {
		if s.Players[i].ID == "player-a" {
			s.Players[i].Controller = ControllerAI
		}
	}
	s.AIControl = &AIControlState{Version: AIControllerVersion, GameID: 7, RulesHash: s.Rules.ContentHash, CatalogHash: strings.Repeat("b", 64)}
	return s
}
func aiWork(t *testing.T, player string, turn int, sequence uint64, phase string) AIPlayerWork {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"schema": AIControllerVersion, "phase": phase})
	state, err := NewAIPlayerWork(player, turn, sequence, raw)
	if err != nil {
		t.Fatal(err)
	}
	return state
}
func aiWorkCommand(t *testing.T, state State) Command {
	t.Helper()
	cmd := fixtureCommand()
	cmd.AI = &AIWorkTransition{Next: aiWork(t, "player-a", state.Phase.Turn, 1, "governor")}
	return cmd
}

// Purpose: work belongs to the exact ordinary command transaction: rejected
// mechanics/CAS cannot consume controller state; accepted commands advance both
// at one revision. No resources, RNG or foreign knowledge are granted by work.
func TestAIWorkAtomicWithOrdinaryCommand(t *testing.T) {
	s := aiWorkFixture()
	cmd := aiWorkCommand(t, s)
	next, events, result, err := Apply(s, cmd, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if next.Revision != 1 || result.Revision != 1 || len(events) != 1 || len(next.AIControl.Players) != 1 || next.AIControl.Players[0].Sequence != 1 {
		t.Fatalf("atomic work=%+v result=%+v", next.AIControl, result)
	}
	if len(s.AIControl.Players) != 0 {
		t.Fatal("AI command mutated caller")
	}
	if !reflect.DeepEqual(next.RNG, s.RNG) {
		t.Fatal("memory bookkeeping consumed RNG")
	}
	if bytes.Contains(events[0].Payload, []byte("governor")) {
		t.Fatal("checkpoint inserted into ordinary public event payload")
	}
	rejected := cmd
	rejected.Type = "not-a-command"
	if _, _, _, err := Apply(s, rejected, s.Rules, fixtureSources()); err == nil {
		t.Fatal("unknown mechanics accepted")
	}
	if len(s.AIControl.Players) != 0 {
		t.Fatal("rejected action changed private work")
	}
}

func TestAIWorkCASAuthorityAndPinAdmission(t *testing.T) {
	// Purpose: the engine independently rejects human/foreign/legacy/pin/version
	// writes and stale step+digest, even if a future adapter is incorrectly wired.
	s := aiWorkFixture()
	cmd := aiWorkCommand(t, s)
	first, _, _, err := Apply(s, cmd, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		state   func() State
		command func() Command
	}{
		{"stale", func() State { return first }, func() Command { return cmd }},
		{"legacy", func() State { s := s; s.AIControl = nil; return s }, func() Command { return cmd }},
		{"foreign", func() State { return s }, func() Command {
			c := cmd
			transition := *c.AI
			transition.Next.PlayerID = "player-b"
			c.AI = &transition
			return c
		}},
		{"human", func() State {
			c := s
			c.Players = append([]Player(nil), s.Players...)
			for i := range c.Players {
				if c.Players[i].ID == "player-a" {
					c.Players[i].Controller = ControllerHuman
				}
			}
			return c
		}, func() Command { return cmd }},
		{"wrong-rules", func() State {
			c := s
			pin := *c.AIControl
			pin.RulesHash = strings.Repeat("c", 64)
			c.AIControl = &pin
			return c
		}, func() Command { return cmd }},
		{"future-version", func() State { c := s; pin := *c.AIControl; pin.Version = "future"; c.AIControl = &pin; return c }, func() Command { return cmd }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := tc.state()
			if _, _, _, err := Apply(state, tc.command(), state.Rules, fixtureSources()); err == nil {
				t.Fatal("invalid private work accepted")
			}
		})
	}
	second := fixtureCommand()
	second.ID = "second"
	second.AI = &AIWorkTransition{ExpectedSequence: 1, ExpectedHash: first.AIControl.Players[0].ContentHash, Next: aiWork(t, "player-a", 1, 2, "scheduler")}
	next, _, _, err := Apply(first, second, first.Rules, fixtureSources())
	if err != nil || next.AIControl.Players[0].Sequence != 2 {
		t.Fatalf("valid CAS=%+v %v", next.AIControl, err)
	}
	second.AI.ExpectedHash = strings.Repeat("0", 64)
	if _, _, _, err := Apply(first, second, first.Rules, fixtureSources()); err == nil {
		t.Fatal("stale memory digest accepted")
	}
}

func TestAIWorkOwnedCanonicalReplayAndLegacyBytes(t *testing.T) {
	// Purpose: absent work serializes identically for old saves; private arrays/raw
	// bytes are deeply owned and included in deterministic save/hash/replay state.
	legacy := fixtureState()
	raw, err := CanonicalStateJSON(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("ai_control")) {
		t.Fatal("legacy save gained AI policy implicitly")
	}
	s := aiWorkFixture()
	cmd := aiWorkCommand(t, s)
	next, events, _, err := Apply(s, cmd, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	want, err := GameplayArtifactHash(next, events)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	// PostgreSQL jsonb reformats/reorders object text. Opaque checkpoint bytes
	// and their digest must survive that storage representation, not just a
	// byte-identical in-memory JSON round trip.
	var jsonb any
	if err := json.Unmarshal(stored, &jsonb); err != nil {
		t.Fatal(err)
	}
	stored, err = json.MarshalIndent(jsonb, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(stored)
	if err != nil {
		t.Fatal(err)
	}
	cmd.AI.Next.Data[0] = 'x'
	if !json.Valid(next.AIControl.Players[0].Data) {
		t.Fatal("work aliases command input")
	}
	restored.AIControl.Players[0].Data[0] = 'x'
	if !json.Valid(next.AIControl.Players[0].Data) {
		t.Fatal("decoded work aliases original state")
	}
	replayed, replayedEvents, _, err := Apply(s, aiWorkCommand(t, s), s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	got, err := GameplayArtifactHash(replayed, replayedEvents)
	if err != nil || got != want {
		t.Fatal("work replay/hash differs")
	}
}

func TestAIWorkRejectsMalformedOrNoncanonicalData(t *testing.T) {
	// Purpose: bounded versioned JSON is opaque controller data, not an arbitrary
	// foreign canonical-state import or an unverified digest hint.
	for _, raw := range [][]byte{nil, []byte(`{}`), []byte(`[]`), []byte(`{"schema":"future"}`), []byte(`{"schema":"` + AIControllerVersion + `","schema":"` + AIControllerVersion + `"}`), []byte(" {\"schema\":\"" + AIControllerVersion + "\"}"), bytes.Repeat([]byte("x"), MaxAIWorkBytes+1)} {
		if _, err := NewAIPlayerWork("player-a", 1, 1, raw); err == nil {
			t.Fatalf("invalid work accepted (%d bytes)", len(raw))
		}
	}
	if _, err := NewAIPlayerWork("player-a", -1, 1, []byte(`{"schema":"`+AIControllerVersion+`"}`)); err == nil {
		t.Fatal("negative turn accepted")
	}
	s := aiWorkFixture()
	work := aiWork(t, "player-a", 1, math.MaxUint64, "end")
	s.AIControl.Players = []AIPlayerWork{work}
	cmd := fixtureCommand()
	cmd.AI = &AIWorkTransition{ExpectedSequence: math.MaxUint64, ExpectedHash: work.ContentHash, Next: aiWork(t, "player-a", 1, 1, "begin")}
	if _, _, _, err := Apply(s, cmd, s.Rules, fixtureSources()); err == nil {
		t.Fatal("work sequence wrapped")
	}
}
