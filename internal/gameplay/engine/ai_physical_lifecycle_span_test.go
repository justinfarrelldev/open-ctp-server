package engine

import (
	"bytes"
	"encoding/json"
	"testing"
)

// Actual ChangeArmy callbacks delimit body references; these highwaters are not
// permission tokens and HP/MP-only bodies legitimately have an empty span.
func TestAIPhysicalLifecycleSpanCapturesActualBodyCallbacks(t *testing.T) {
	s := nativeLifecycleJournalFixture(t)
	var err error
	s, err = InitializeAIOrdinaryBodyHistory(s)
	if err != nil {
		t.Fatal(err)
	}
	s, err = InitializeAIEvidenceVerification(s)
	if err != nil {
		t.Fatal(err)
	}
	s, err = InitializeAIPhysicalBodyHistory(s)
	if err != nil {
		t.Fatal(err)
	}
	cmd := fixtureCommand()
	cmd.Type = CommandArmyCreate
	cmd.Payload = []byte(`{"army_id":"span","unit_ids":["z","a"]}`)
	next, events, _, err := Apply(s, cmd, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	fact := events[0].AIObservations.PhysicalBodies[0]
	if fact.Lifecycle == nil || fact.Lifecycle.Version != NativeLifecycleJournalVersion || fact.Lifecycle.BeforeMutation != 0 || fact.Lifecycle.AfterMutation != 2 || fact.Lifecycle.NativeIdentityHash != s.NativeLifecycleJournal.Actors[0].Baseline.NativeIdentityHash {
		t.Fatalf("actual span missing: %+v", fact.Lifecycle)
	}
	copy := cloneAIPhysicalBodies([]AIPhysicalBodyObservation{fact})
	copy[0].Lifecycle.AfterMutation = 99
	if fact.Lifecycle.AfterMutation != 2 {
		t.Fatal("span aliases copied trace")
	}
	cmd.ID = "sleep-span"
	cmd.Type = CommandSleep
	cmd.Payload = []byte(`{"unit_id":"z"}`)
	_, events, _, err = Apply(next, cmd, next.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	span := events[0].AIObservations.PhysicalBodies[0].Lifecycle
	if span == nil || span.BeforeMutation != 2 || span.AfterMutation != 2 {
		t.Fatalf("non-lifecycle body invented callback: %+v", span)
	}
}

func TestAIPhysicalLifecycleSpanClosedAndRequiresBothProfiles(t *testing.T) {
	s := physicalBodyFixture(t)
	cmd := fixtureCommand()
	cmd.Type = CommandSleep
	cmd.Payload = []byte(`{"unit_id":"actor"}`)
	_, events, _, err := Apply(s, cmd, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	fact := events[0].AIObservations.PhysicalBodies[0]
	raw, _ := json.Marshal(fact)
	if bytes.Contains(raw, []byte(`"lifecycle"`)) {
		t.Fatal("legacy span emitted")
	}
	fact.Lifecycle = &AIPhysicalBodyLifecycleSpan{Version: NativeLifecycleJournalVersion, NativeIdentityHash: s.AIControl.RulesHash}
	if ValidateAIPhysicalBodyObservation(fact, "player-a", 1) == nil {
		t.Fatal("span accepted without source physical profile")
	}
	valid := `{"version":"` + NativeLifecycleJournalVersion + `","native_identity_hash":"` + s.AIControl.RulesHash + `","before_mutation":0,"after_mutation":2}`
	for _, replacement := range []string{`"before_mutation":null`, `"before_mutation":0,"before_mutation":0`, `"Before_Mutation":0`, `"extra":0`, `"before_mutation":3`} {
		bad := bytes.Replace([]byte(valid), []byte(`"before_mutation":0`), []byte(replacement), 1)
		var span AIPhysicalBodyLifecycleSpan
		if json.Unmarshal(bad, &span) == nil {
			t.Fatal("malformed span admitted", string(bad))
		}
	}
}
