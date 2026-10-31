package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSingletonFoundingFixture(t *testing.T, controller, mode string) State {
	t.Helper()
	s := nativeArmyRosterFixture(t, func(rt *rules.RuntimeRules) { rt.FoundingHistoryVersion = rules.OriginalFoundingHistoryVersion })
	s.Players[0].Controller = controller
	s.Phase.Mode = mode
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
	appendPhysicalUnit(t, &s, "founder", "player-a", "t0", 0)
	s.Units[0].Effects = []Effect{{Kind: EffectSettler}}
	if err := InitializeNativeLifecycleJournal(&s, "player-a"); err != nil {
		t.Fatal(err)
	}
	return s
}

// ArmyData::CanSettle599/Settle8492 use real armies. The new ordinary singleton
// source array cannot make EVERY newly born settler permanently ineligible.
func TestNativeSingletonFoundingUsesOrdinaryBodyAndRealRemovalCallbacks(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state := nativeSingletonFoundingFixture(t, controller, "sequential")
			oldArmy := state.Units[0].ArmyID
			inspector, err := NewInspector(state)
			if err != nil {
				t.Fatal(err)
			}
			if !inspector.FoundingUnitEligible("founder", "player-a") {
				t.Fatal("actual source singleton not eligible")
			}
			command := fixtureCommand()
			command.Type = CommandFoundCity
			command.Payload = []byte(`{"unit_id":"founder","city_id":"settled","name":"New City"}`)
			next, events, _, err := ApplyContext(context.Background(), state, command, state.Rules, fixtureSources())
			if err != nil {
				t.Fatal("actual source singleton cannot found", err)
			}
			if len(next.Units) != 0 || len(next.Armies) != 0 || len(next.Cities) != 1 {
				t.Fatal("ordinary consume/source army deletion failed", next.Units, next.Armies, next.Cities)
			}
			armies, err := SourceActorArmyRoster(next, "player-a")
			if err != nil || len(armies) != 0 {
				t.Fatal(oldArmy, armies, err)
			}
			if len(events) != 1 || events[0].AIObservations == nil || len(events[0].AIObservations.PhysicalBodies) != 1 || len(events[0].AIObservations.Lifecycle) != 1 {
				t.Fatal("actual body/removal span missing", events)
			}
			body := events[0].AIObservations.PhysicalBodies[0]
			if len(body.RemovedOwnUnitIDs) != 1 || body.RemovedOwnUnitIDs[0] != "founder" || body.Lifecycle == nil || body.Lifecycle.AfterMutation != body.Lifecycle.BeforeMutation+1 {
				t.Fatal("founding absence substituted for removal evidence", body)
			}
			raw, err := CanonicalStateJSON(next)
			if err != nil {
				t.Fatal(err)
			}
			loaded, err := DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			again, _ := CanonicalStateJSON(loaded)
			if !bytes.Equal(raw, again) {
				t.Fatal("source founding changed after restart")
			}
			if len(state.Units) != 1 || state.Units[0].ArmyID != oldArmy {
				t.Fatal("ordinary body mutated caller")
			}
		})
	}
}
func TestNativeSingletonFoundingQueuedAcceptanceIsNotConsumption(t *testing.T) {
	for _, mode := range []string{"simultaneous", "hybrid"} {
		state := nativeSingletonFoundingFixture(t, ControllerAI, mode)
		command := fixtureCommand()
		command.Type = CommandFoundCity
		command.Payload = []byte(`{"unit_id":"founder","city_id":"settled","name":"New City"}`)
		next, events, _, err := Apply(state, command, state.Rules, fixtureSources())
		if err != nil || len(next.Units) != 1 || len(next.Cities) != 0 || len(next.Policy.Queue) != 1 {
			t.Fatal("singleton queue rejected or executed early", mode, err)
		}
		if events[0].AIObservations != nil && (len(events[0].AIObservations.PhysicalBodies) > 0 || len(events[0].AIObservations.Lifecycle) > 0) {
			t.Fatal("queued receipt minted removal history")
		}
		raw, err := CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		next, err = DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		resolved, events := resolvePhysicalQueue(t, next)
		if len(resolved.Units) != 0 || len(resolved.Cities) != 1 || len(resolved.Armies) != 0 || events[0].AIObservations == nil || len(events[0].AIObservations.PhysicalBodies) != 1 {
			t.Fatal("actual queued source body/removal missing", mode)
		}
	}
}
func TestNativeSingletonFoundingUnknownAndMultigroupNeverBypassLegacyGuard(t *testing.T) {
	state := nativeSingletonFoundingFixture(t, ControllerHuman, "sequential")
	appendPhysicalUnit(t, &state, "escort", "player-a", "t0", 0)
	if err := createArmy(&state, "player-a", armyCreatePayload{ArmyID: "group", UnitIDs: []string{"founder", "escort"}}, mustNativeRuntime(t, state)); err != nil {
		t.Fatal(err)
	}
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if inspector.FoundingUnitEligible("founder", "player-a") {
		t.Fatal("singleton correction enabled full grouped source body")
	}
	command := fixtureCommand()
	command.Type = CommandFoundCity
	command.Payload = []byte(`{"unit_id":"founder","city_id":"settled","name":"New City"}`)
	before, _ := CanonicalStateJSON(state)
	if _, _, _, err := Apply(state, command, state.Rules, fixtureSources()); err == nil {
		t.Fatal("multiarmy founded through singleton guard")
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("rejected founding changed source state")
	}
	state = nativeSingletonFoundingFixture(t, ControllerHuman, "sequential")
	state.NativeArmyRoster = nil
	if _, _, _, err := Apply(state, command, state.Rules, fixtureSources()); err == nil {
		t.Fatal("unknown selected source authority used legacy fallback")
	}
	legacy := physicalBodyFixture(t)
	legacy.Units[0].Effects = []Effect{{Kind: EffectSettler}}
	legacy.Armies = []Army{{ID: "legacy-group", OwnerID: "player-a", UnitIDs: []string{legacy.Units[0].ID}}}
	legacy.Units[0].ArmyID = "legacy-group"
	inspector, err = NewInspector(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if inspector.FoundingUnitEligible(legacy.Units[0].ID, "player-a") {
		t.Fatal("old explicit singleton changed behavior")
	}
}

func TestNativeSingletonFoundingInspectorDoesNotCertifyMalformedSourceArray(t *testing.T) {
	state := nativeSingletonFoundingFixture(t, ControllerHuman, "sequential")
	state.NativeArmyRoster.Actors = []NativeActorArmyRoster{}
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if inspector.FoundingUnitEligible("founder", "player-a") {
		t.Fatal("source array closure was inferred from a singleton-looking ArmyID")
	}
}

func TestNativeSingletonFoundingRejectedStaleWorkAndActualJSONBRestart(t *testing.T) {
	state := nativeSingletonFoundingFixture(t, ControllerAI, "sequential")
	command := fixtureCommand()
	command.Type = CommandFoundCity
	command.Payload = []byte(`{"unit_id":"founder","city_id":"settled","name":"New City"}`)
	command.AI = &AIWorkTransition{ExpectedSequence: 9, Next: aiWork(t, "player-a", 1, 10, "settle")}
	before, _ := CanonicalStateJSON(state)
	sources := fixtureSources()
	if _, events, _, err := Apply(state, command, state.Rules, sources); err == nil || events != nil {
		t.Fatal("stale original work admitted singleton body")
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) || sources.IDs.(*sequenceIDs).next != 0 {
		t.Fatal("stale work consumed unit/army/source/IDs")
	}
	command.AI = nil
	next, events, _, err := Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	db := nativeSourceTEMPDatabase(t)
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	eventRaw, err := CanonicalEventsJSON(events)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TEMP TABLE native_singleton_founding(state JSONB,events JSONB)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO native_singleton_founding VALUES($1::jsonb,$2::jsonb)`, string(raw), string(eventRaw)); err != nil {
		t.Fatal(err)
	}
	var row struct {
		State  []byte `db:"state"`
		Events []byte `db:"events"`
	}
	if err := db.Get(&row, `SELECT state::text,events::text FROM native_singleton_founding`); err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(row.State)
	if err != nil {
		t.Fatal(err)
	}
	var persisted []Event
	err = json.Unmarshal(row.Events, &persisted)
	if err != nil {
		t.Fatal(err)
	}
	// This physical-only profile intentionally keeps legacy raw rules bytes;
	// JSONB reformatting is not a whole-native-controller artifact certificate.
	body := persisted[0].AIObservations.PhysicalBodies[0]
	original := events[0].AIObservations.PhysicalBodies[0]
	if len(loaded.Units) != 0 || len(loaded.Armies) != 0 || len(loaded.Cities) != 1 || loaded.Cities[0].Name != "New City" || !reflect.DeepEqual(loaded.NativeArmyRoster, next.NativeArmyRoster) || !reflect.DeepEqual(loaded.NativePhysicalOrder, next.NativePhysicalOrder) || !reflect.DeepEqual(loaded.NativeLifecycleJournal, next.NativeLifecycleJournal) || body.CommandID != original.CommandID || !reflect.DeepEqual(body.RemovedOwnUnitIDs, original.RemovedOwnUnitIDs) || !reflect.DeepEqual(body.Lifecycle, original.Lifecycle) {
		t.Fatal("actual JSONB changed concrete source consumption/body")
	}

}

func TestNativeSingletonSubjectQueryAdmitsActualOwnerOnlyAndRejectsUnknown(t *testing.T) {
	state := nativeSingletonFoundingFixture(t, ControllerHuman, "sequential")
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if !inspector.NativeSingletonUnit("founder", "player-a") || inspector.NativeSingletonUnit("founder", "player-b") || inspector.NativeSingletonUnit("absent", "player-a") {
		t.Fatal("actual singleton subject quote changed authority")
	}
	state.NativeArmyRoster.Actors = nil
	inspector, err = NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if inspector.NativeSingletonUnit("founder", "player-a") {
		t.Fatal("unknown actor source array gained singleton quote")
	}
}
