package engine

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Source object/order semantics: an order issued for A cannot rebind after A's
// ordinary upgrade. B also upgrades to C, making current-type preflight alone
// insufficient. Both intents are genuinely legal at their original admission.
func nativePhysicalQueueFixture(t *testing.T, controller, mode string) State {
	t.Helper()
	s := nativePhysicalOrderFixture(t, func(rt *rules.RuntimeRules) {
		rt.NativePhysicalQueueVersion = rules.NativePhysicalQueueVersion
		a := rt.Units[0]
		a.ID = "A"
		a.UpgradeTo = []string{"B", "C"}
		b := a
		b.ID = "B"
		b.UpgradeTo = []string{"C"}
		c := a
		c.ID = "C"
		c.UpgradeTo = nil
		rt.Units = append(rt.Units, a, b, c)
	})
	s.Players[0].Controller = controller
	s.Phase.Mode = mode
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	appendPhysicalUnit(t, &s, "actor", "player-a", "t0", 0)
	s.Units[0].TypeID = "A"
	if err := InitializeNativeLifecycleJournal(&s, "player-a"); err != nil {
		t.Fatal(err)
	}
	return s
}
func queueUpgrade(t *testing.T, s State, id, target string) State {
	t.Helper()
	cmd := fixtureCommand()
	cmd.ID = id
	cmd.Type = CommandUpgradeUnit
	cmd.Payload = []byte(`{"unit_id":"actor","upgrade_to":"` + target + `"}`)
	next, _, _, err := Apply(s, cmd, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	return next
}
func resolvePhysicalQueue(t *testing.T, s State) (State, []Event) {
	t.Helper()
	cmd := fixtureCommand()
	cmd.ID = "end-a"
	cmd.Type = CommandRoundComplete
	cmd.Payload = []byte(`{}`)
	next, _, _, err := Apply(s, cmd, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	cmd.ID = "end-b"
	cmd.ActorPlayerID = "player-b"
	next, events, _, err := Apply(next, cmd, next.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	return next, events
}
func TestNativePhysicalQueueActualTwoLegalUpgradesDoNotRebind(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		for _, mode := range []string{"simultaneous", "hybrid"} {
			t.Run(controller+"/"+mode, func(t *testing.T) {
				s := nativePhysicalQueueFixture(t, controller, mode)
				s = queueUpgrade(t, s, "upgrade-b", "B")
				s = queueUpgrade(t, s, "upgrade-c", "C")
				if len(s.Policy.Queue) != 2 {
					t.Fatal("missing actual queued intents")
				}
				raw, err := CanonicalStateJSON(s)
				if err != nil {
					t.Fatal(err)
				}
				s, err = DecodeCanonicalStateJSON(raw)
				if err != nil {
					t.Fatal(err)
				}
				beforeRNG, _ := json.Marshal(s.RNG)
				next, _ := resolvePhysicalQueue(t, s)
				u, _ := unitByID(next, "actor")
				if u.TypeID != "B" {
					t.Fatalf("second order rebound to replacement: %s", u.TypeID)
				}
				count := 0
				for _, n := range next.Notifications {
					if n.Kind == "order.rejected" && n.CommandID == "upgrade-c" {
						count++
					}
				}
				if count != 1 {
					t.Fatalf("expected exactly one typed rejection: %+v", next.Notifications)
				}
				afterRNG, _ := json.Marshal(next.RNG)
				if !bytes.Equal(beforeRNG, afterRNG) {
					t.Fatal("invalidated body consumed RNG")
				}
			})
		}
	}
}

func TestNativePhysicalQueueCentralMutationsInvalidateOnceBeforeReferenceReuse(t *testing.T) {
	for _, cause := range []string{"removed", "owner", "type", "transport", "space", "army"} {
		t.Run(cause, func(t *testing.T) {
			s := nativePhysicalQueueFixture(t, ControllerHuman, "simultaneous")
			if cause == "transport" {
				appendPhysicalUnit(t, &s, "carrier", "player-a", "t0", 3)
			}
			s = queueUpgrade(t, s, "pending", "B")
			binding := s.Policy.Queue[0].NativePhysicalBinding
			if binding == nil {
				t.Fatal("missing server binding")
			}
			u, _ := unitByID(s, "actor")
			before := *u
			switch cause {
			case "removed":
				removeUnitAndCargo(&s, "actor")
				appendPhysicalUnit(t, &s, "actor", "player-a", "t0", 0)
			case "owner":
				if err := InitializeNativeLifecycleJournal(&s, "player-b"); err == nil {
					t.Fatal("late false baseline accepted")
				}
				u.OwnerID = "player-b"
				if err := NativePhysicalUnitMutated(&s, before); err != nil {
					t.Fatal(err)
				}
				before = *u
				u.OwnerID = "player-a"
				if err := NativePhysicalUnitMutated(&s, before); err != nil {
					t.Fatal(err)
				}
			case "type":
				u.TypeID = "B"
				if err := NativePhysicalUnitMutated(&s, before); err != nil {
					t.Fatal(err)
				}
				before = *u
				u.TypeID = "A"
				if err := NativePhysicalUnitMutated(&s, before); err != nil {
					t.Fatal(err)
				}
			case "transport":
				u.TransportID = "carrier"
				u.TileID = ""
				if err := NativePhysicalUnitMutated(&s, before); err != nil {
					t.Fatal(err)
				}
			case "space":
				u.InSpace = true
				u.TileID = ""
				u.ReentryTileID = "t0"
				if err := NativePhysicalUnitMutated(&s, before); err != nil {
					t.Fatal(err)
				}
			case "army":
				if err := createArmy(&s, "player-a", armyCreatePayload{ArmyID: "alias", UnitIDs: []string{"actor"}}, mustNativeRuntime(t, s)); err != nil {
					t.Fatal(err)
				}
				leaveUnitArmy(&s, "actor")
			}
			binding = s.Policy.Queue[0].NativePhysicalBinding
			if binding.Invalidated == nil || binding.Invalidated.Cause != cause || binding.Invalidated.Mutation != binding.IssuedMutation+1 {
				t.Fatalf("first actual invalidation overwritten/missing: %+v", binding.Invalidated)
			}
			raw, err := CanonicalStateJSON(s)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := DecodeCanonicalStateJSON(raw); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativePhysicalQueueOrdinaryMovementAndHealthDoNotInvalidate(t *testing.T) {
	s := nativePhysicalQueueFixture(t, ControllerAI, "simultaneous")
	s = queueUpgrade(t, s, "pending", "B")
	u, _ := unitByID(s, "actor")
	before := *u
	u.TileID = "t1"
	u.Health = 1
	u.Movement = 0
	if err := NativePhysicalUnitMutated(&s, before); err != nil {
		t.Fatal(err)
	}
	if s.Policy.Queue[0].NativePhysicalBinding.Invalidated != nil {
		t.Fatal("normal movement became lifetime invalidation")
	}
}

func TestNativePhysicalQueueExecutionBatchOwnsBindingsAndRejectedTrialDiscardsInvalidation(t *testing.T) {
	s := nativePhysicalQueueFixture(t, ControllerAI, "simultaneous")
	appendPhysicalUnit(t, &s, "other", "player-a", "t0", 0)
	s = queueUpgrade(t, s, "pending", "B")
	entries := s.AsTurnPolicyState().Queue
	s.Policy.Queue = nil
	if err := StartNativePhysicalQueueBatch(&s, entries); err != nil {
		t.Fatal(err)
	}
	entries[0].NativePhysicalBinding[0] = 'x'
	copy := s
	copyAIObservationTrace(&copy, s)
	key := nativePhysicalQueueKey{"player-a", "pending"}
	copy.AIObservationTrace.physicalQueue[key].Units[0].TypeID = "FORGED"
	if s.AIObservationTrace.physicalQueue[key].Units[0].TypeID != "A" {
		t.Fatal("active trace aliases probe")
	}
	// Two real ChangeArmy callbacks: the first mutates/invalidate guards, second
	// exhausts the source journal counter. Failed ordinary trial must be discarded.
	s.NativeLifecycleJournal.Actors[0].LastMutation = ^uint64(0) - 1
	original, _ := CanonicalStateJSON(s)
	cmd := fixtureCommand()
	cmd.Type = CommandArmyCreate
	cmd.Payload = []byte(`{"army_id":"fail-after-first","unit_ids":["actor","other"]}`)
	trial, _, _, err := planningCommandTrial(s, cmd, mustNativeRuntime(t, s), fixtureSources())
	if err == nil {
		t.Fatal("expected actual second callback overflow")
	}
	if trial.AIObservationTrace.physicalQueue[key].Invalidated == nil {
		t.Fatal("fixture never invalidated in discarded trial")
	}
	if s.AIObservationTrace.physicalQueue[key].Invalidated != nil {
		t.Fatal("failed trial leaked invalidation")
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(original, after) {
		t.Fatal("failed trial leaked state/RNG/IDs")
	}
}

func TestNativePhysicalQueueMissingJournalAndStaleWorkCannotMintBinding(t *testing.T) {
	s := nativePhysicalQueueFixture(t, ControllerAI, "simultaneous")
	raw, _ := CanonicalStateJSON(s)
	cmd := fixtureCommand()
	cmd.Type = CommandUpgradeUnit
	cmd.Payload = []byte(`{"unit_id":"actor","upgrade_to":"B"}`)
	cmd.AI = &AIWorkTransition{ExpectedSequence: 9, Next: aiWork(t, "player-a", 1, 10, "queue")}
	if _, events, _, err := Apply(s, cmd, s.Rules, fixtureSources()); err == nil || events != nil {
		t.Fatal("stale original work CAS admitted queued binding")
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(raw, after) {
		t.Fatal("stale work changed original queue")
	}
	s.NativeLifecycleJournal = nil
	cmd.AI = nil
	if _, events, _, err := Apply(s, cmd, s.Rules, fixtureSources()); err == nil || events != nil {
		t.Fatal("selected ordinary queue minted from missing lifecycle birth")
	}
}

func TestNativePhysicalQueueBindingClosedOptionalWireAndRequestScope(t *testing.T) {
	s := nativePhysicalQueueFixture(t, ControllerHuman, "simultaneous")
	s = queueUpgrade(t, s, "pending", "B")
	raw, _ := CanonicalStateJSON(s)
	for _, replacement := range []string{`"native_physical_binding":null,`, `"Native_Physical_Binding":null,`} {
		bad := bytes.Replace(raw, []byte(`"native_physical_binding":`), []byte(replacement+`"native_physical_binding":`), 1)
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("ambiguous/null guard accepted", replacement)
		}
	}
	binding := s.Policy.Queue[0].NativePhysicalBinding
	braw, _ := json.Marshal(binding)
	for _, replacement := range []string{`"issued_mutation":null`, `"issued_mutation":0,"issued_mutation":0`, `"Issued_Mutation":0`, `"extra":0`} {
		bad := bytes.Replace(braw, []byte(`"issued_mutation":0`), []byte(replacement), 1)
		var b NativeQueuedPhysicalBinding
		if json.Unmarshal(bad, &b) == nil {
			t.Fatal("malformed binding admitted", replacement)
		}
	}
	binding.Request = []byte(`{"unit_id":"actor","upgrade_to":"C"}`)
	if _, err := CanonicalStateJSON(s); err == nil {
		t.Fatal("bound request substituted without queue envelope match")
	}
}

func TestNativePhysicalQueueSelectedPendingEntryCannotLoseItsBinding(t *testing.T) {
	s := nativePhysicalQueueFixture(t, ControllerHuman, "simultaneous")
	s = queueUpgrade(t, s, "pending", "B")
	s.Policy.Queue[0].NativePhysicalBinding = nil
	if _, err := CanonicalStateJSON(s); err == nil {
		t.Fatal("selected physical pending entry lost its required server binding")
	}
}
func TestNativePhysicalQueueLegacyBytesAndOrdinaryRebindingStayUnchanged(t *testing.T) {
	s := nativePhysicalQueueFixture(t, ControllerHuman, "simultaneous")
	// Recreate an old pin BEFORE birth, rather than migrate the selected state.
	s = nativePhysicalOrderFixture(t, func(rt *rules.RuntimeRules) {
		a := rt.Units[0]
		a.ID = "A"
		a.UpgradeTo = []string{"B", "C"}
		b := a
		b.ID = "B"
		b.UpgradeTo = []string{"C"}
		c := a
		c.ID = "C"
		c.UpgradeTo = nil
		rt.Units = append(rt.Units, a, b, c)
	})
	s.Phase.Mode = "simultaneous"
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	appendPhysicalUnit(t, &s, "actor", "player-a", "t0", 0)
	s.Units[0].TypeID = "A"
	s = queueUpgrade(t, s, "legacy-b", "B")
	s = queueUpgrade(t, s, "legacy-c", "C")
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("native_physical_binding")) {
		t.Fatal("old pin queue bytes migrated")
	}
	next, _ := resolvePhysicalQueue(t, s)
	u, _ := unitByID(next, "actor")
	if u.TypeID != "C" {
		t.Fatal("unselected old pin mechanics silently changed")
	}
}
