package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeArmyRosterFixture(t *testing.T, configure ...func(*rules.RuntimeRules)) State {
	t.Helper()
	s := nativePhysicalOrderFixture(t, func(rt *rules.RuntimeRules) {
		rt.NativeArmyRosterVersion = rules.NativeArmyRosterVersion
		for _, apply := range configure {
			apply(rt)
		}
	})
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeArmyRoster(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// Player::GetNewArmy/AddArmy appends; RemoveArmy/DelIndex is stable. Every
// independent unit really owns a singleton army, not an invented roster alias.
func TestNativeArmyRosterActualSingletonBirthGroupAndUngroupOrder(t *testing.T) {
	s := nativeArmyRosterFixture(t)
	appendPhysicalUnit(t, &s, "z", "player-a", "t0", 0)
	appendPhysicalUnit(t, &s, "a", "player-a", "t0", 0)
	z, _ := unitByID(s, "z")
	a, _ := unitByID(s, "a")
	first, second := z.ArmyID, a.ArmyID
	if first == "" || second == "" || first == second {
		t.Fatal("actual singleton armies not created")
	}
	ids, err := SourceActorArmyRoster(s, "player-a")
	if err != nil || !reflect.DeepEqual(ids, []string{first, second}) {
		t.Fatal(ids, err)
	}
	// Source array order is independent from both unit/army ID sorting.
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	s, err = DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := createArmy(&s, "player-a", armyCreatePayload{ArmyID: "group", UnitIDs: []string{"z", "a"}}, mustNativeRuntime(t, s)); err != nil {
		t.Fatal(err)
	}
	ids, err = SourceActorArmyRoster(s, "player-a")
	if err != nil || !reflect.DeepEqual(ids, []string{"group"}) {
		t.Fatal("old singleton arrays not removed", ids, err)
	}
	group, _ := armyByID(&s, "group")
	if !reflect.DeepEqual(group.UnitIDs, []string{"z", "a"}) {
		t.Fatal("sole source members changed", group)
	}
	if err := leaveArmy(&s, "player-a", armyUnitPayload{ArmyID: "group", UnitID: "z"}); err != nil {
		t.Fatal(err)
	}
	z, _ = unitByID(s, "z")
	third := z.ArmyID
	if third == "" || third == first || third == second {
		t.Fatal("ungroup reused old implicit identity")
	}
	ids, err = SourceActorArmyRoster(s, "player-a")
	if err != nil || !reflect.DeepEqual(ids, []string{"group", third}) {
		t.Fatal("actual reentry not appended", ids, err)
	}
	removeUnitAndCargo(&s, "a")
	ids, err = SourceActorArmyRoster(s, "player-a")
	if err != nil || !reflect.DeepEqual(ids, []string{third}) {
		t.Fatal("empty army not stable deleted", ids, err)
	}
	ids[0] = "alias"
	ids, err = SourceActorArmyRoster(s, "player-a")
	if err != nil || ids[0] != third {
		t.Fatal("borrowed source array", ids, err)
	}
}
func TestNativeArmyRosterFreshOnlySelectedUnknownAndLegacyOmission(t *testing.T) {
	legacy := nativePhysicalOrderFixture(t)
	raw, _ := CanonicalStateJSON(legacy)
	if bytes.Contains(raw, []byte("native_army_roster")) {
		t.Fatal("old physical-v1 bytes migrated")
	}
	if _, err := SourceActorArmyRoster(legacy, "player-a"); err == nil {
		t.Fatal("old missing source array became knownempty")
	}
	s := nativeArmyRosterFixture(t)
	if err := InitializeNativeArmyRoster(&s); err == nil {
		t.Fatal("duplicate constructor")
	}
	appendPhysicalUnit(t, &s, "z", "player-a", "t0", 0)
	s.NativeArmyRoster = nil
	if err := InitializeNativeArmyRoster(&s); err == nil {
		t.Fatal("postappend source array hydrated")
	}
	if _, err := SourceActorArmyRoster(s, "player-a"); err == nil {
		t.Fatal("selected unknown source array read")
	}
	if err := createArmy(&s, "player-a", armyCreatePayload{ArmyID: "no", UnitIDs: []string{"z"}}, mustNativeRuntime(t, s)); err == nil {
		t.Fatal("selected nil mutated via legacy fallback")
	}
}
func TestNativeArmyRosterClosedOwnedRestartAndReservedNamespace(t *testing.T) {
	s := nativeArmyRosterFixture(t)
	appendPhysicalUnit(t, &s, "z", "player-a", "t0", 0)
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, replacement := range []string{`"native_army_roster":null,"native_army_roster":`, `"Native_Army_Roster":null,"native_army_roster":`} {
		bad := bytes.Replace(raw, []byte(`"native_army_roster":`), []byte(replacement), 1)
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("invalid root envelope", replacement)
		}
	}
	for _, replacement := range []string{`"army_ids":null`, `"army_ids":[],"army_ids":[]`, `"Army_IDs":[]`, `"extra":[]`} {
		bad := bytes.Replace(raw, []byte(`"army_ids":[]`), []byte(replacement), 1)
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("invalid source array codec", replacement)
		}
	}
	if err := createArmy(&s, "player-a", armyCreatePayload{ArmyID: "native-army:" + strings.Repeat("a", 64), UnitIDs: []string{"z"}}, mustNativeRuntime(t, s)); err == nil {
		t.Fatal("caller claimed server singleton namespace")
	}
	copied, err := canonicalClone(s)
	if err != nil {
		t.Fatal(err)
	}
	copied.NativeArmyRoster.Actors[0].ArmyIDs[0] = "alias"
	if s.NativeArmyRoster.Actors[0].ArmyIDs[0] == "alias" {
		t.Fatal("array clone aliases")
	}
	// Getter transport is an owned array, never an initial-order/historical proof.
	got, _ := SourceActorArmyRoster(s, "player-a")
	encoded, _ := json.Marshal(got)
	if bytes.Contains(encoded, []byte("player-b")) {
		t.Fatal("foreign source actor leaked")
	}
}

func TestNativeArmyRosterActualOrdinaryBodiesBothControllersAndModesRestart(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		for _, mode := range []string{"sequential", "simultaneous", "hybrid"} {
			t.Run(controller+"/"+mode, func(t *testing.T) {
				s := nativeArmyRosterFixture(t)
				s.Players[0].Controller = controller
				s.Phase.Mode = mode
				appendPhysicalUnit(t, &s, "foreign-survivor", "player-b", "t1", 0)
				appendPhysicalUnit(t, &s, "z", "player-a", "t0", 0)
				appendPhysicalUnit(t, &s, "a", "player-a", "t0", 0)
				if err := InitializeNativeLifecycleJournal(&s, "player-a"); err != nil {
					t.Fatal(err)
				}
				originalIDs, err := SourceActorArmyRoster(s, "player-a")
				if err != nil {
					t.Fatal(err)
				}
				for i, body := range []struct{ kind, payload string }{{CommandArmyCreate, `{"army_id":"actual-group","unit_ids":["z","a"]}`}, {CommandArmyLeave, `{"army_id":"actual-group","unit_id":"z"}`}, {CommandDisband, `{"unit_id":"a"}`}} {
					cmd := fixtureCommand()
					cmd.ID = "same-reused-command"
					cmd.Type = body.kind
					cmd.Payload = []byte(body.payload)
					next, _, _, err := Apply(s, cmd, s.Rules, fixtureSources())
					if err != nil {
						t.Fatal(i, err)
					}
					if mode != "sequential" {
						next, _ = resolvePhysicalQueue(t, next)
					}
					raw, err := CanonicalStateJSON(next)
					if err != nil {
						t.Fatal(err)
					}
					s, err = DecodeCanonicalStateJSON(raw)
					if err != nil {
						t.Fatal(err)
					}
				}
				ids, err := SourceActorArmyRoster(s, "player-a")
				if err != nil || len(ids) != 1 || ids[0] == originalIDs[0] || ids[0] == originalIDs[1] {
					t.Fatal("real group/remove/ungroup source order failed", ids, err)
				}
				survivor, present := unitByID(s, "z")
				if len(s.Units) != 2 || !present || survivor.ArmyID != ids[0] {
					t.Fatal("actual independent survivor is not in sole canonical singleton", s.Units, s.Armies)
				}
			})
		}
	}
}

func TestNativeArmyRosterCargoDetachesWithoutFakeArmyAndUnloadsAtRealCallback(t *testing.T) {
	s := nativeArmyRosterFixture(t)
	appendPhysicalUnit(t, &s, "cargo", "player-a", "t0", 0)
	appendPhysicalUnit(t, &s, "carrier", "player-a", "t0", 2)
	transport, _ := unitByID(s, "carrier")
	transport.CargoDomains = []string{DomainLand}
	before, _ := SourceActorArmyRoster(s, "player-a")
	if len(before) != 2 {
		t.Fatal(before)
	}
	if err := embark(&s, "player-a", embarkPayload{UnitID: "cargo", TransportID: "carrier"}); err != nil {
		t.Fatal(err)
	}
	ids, err := SourceActorArmyRoster(s, "player-a")
	if err != nil || !reflect.DeepEqual(ids, before[1:]) {
		t.Fatal("transport spawned/kept fake independent cargo army", ids, err)
	}
	cargo, _ := unitByID(s, "cargo")
	if cargo.ArmyID != "" {
		t.Fatal("cargo army was not actually detached")
	}
	if err := disembark(&s, "player-a", disembarkPayload{UnitID: "cargo", TileID: "t1"}, mustNativeRuntime(t, s)); err != nil {
		t.Fatal(err)
	}
	ids, err = SourceActorArmyRoster(s, "player-a")
	if err != nil || len(ids) != 2 || ids[0] != before[1] || ids[1] == before[0] {
		t.Fatal("actual unload did not append new source army", ids, err)
	}
	removeUnitAndCargo(&s, "cargo")
	ids, err = SourceActorArmyRoster(s, "player-a")
	if err != nil || !reflect.DeepEqual(ids, before[1:]) {
		t.Fatal("death minted a phantom singleton", ids, err)
	}
}

func TestNativeArmyRosterServerIdentityCollisionAndRejectedTrialDoNotLeak(t *testing.T) {
	s := nativeArmyRosterFixture(t)
	appendPhysicalUnit(t, &s, "z", "player-a", "t0", 0)
	appendPhysicalUnit(t, &s, "a", "player-a", "t0", 0)
	original, _ := CanonicalStateJSON(s)
	cmd := fixtureCommand()
	cmd.Type = CommandArmyCreate
	cmd.Payload = []byte(`{"army_id":"invalid","unit_ids":["z","foreign"]}`)
	if _, _, _, err := Apply(s, cmd, s.Rules, fixtureSources()); err == nil {
		t.Fatal("failed ordinary group accepted")
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(original, after) {
		t.Fatal("failed trial leaked array/mints/IDs")
	}
	// Query never creates missing singleton objects or repairs a corrupt cohort.
	s.Units[0].ArmyID = ""
	if _, err := SourceActorArmyRoster(s, "player-a"); err == nil {
		t.Fatal("getter certified missing implicit source army")
	}
}

func TestNativeArmyRosterPreparedReaderRejectsIncompleteSoleMemberClosure(t *testing.T) {
	for _, defect := range []string{"missing-unit", "duplicate-member", "wrong-owner"} {
		t.Run(defect, func(t *testing.T) {
			s := nativeArmyRosterFixture(t)
			appendPhysicalUnit(t, &s, "z", "player-a", "t0", 0)
			switch defect {
			case "missing-unit":
				s.Armies[0].UnitIDs = []string{"not-actual"}
			case "duplicate-member":
				s.Armies[0].UnitIDs = []string{"z", "z"}
			case "wrong-owner":
				s.Armies[0].OwnerID = "player-b"
			}
			if _, err := SourceActorArmyRoster(s, "player-a"); err == nil {
				t.Fatal("source array getter certified corrupt sole member authority", defect)
			}
		})
	}
}

func TestNativeArmyRosterCollisionRejectsBeforeMintOrCanonicalMutation(t *testing.T) {
	s := nativeArmyRosterFixture(t)
	appendPhysicalUnit(t, &s, "z", "player-a", "t0", 0)
	key := nativeArmyMintKey{"z", "unit-append:participant-append:0"}
	// Genuine constructor slots do not manufacture an execution trace; their
	// first occurrence is already zero. Reusing that exact slot must collide.
	traceBefore := s.AIObservationTrace
	before, _ := CanonicalStateJSON(s)
	u, _ := unitByID(s, "z")
	if _, _, _, err := nativeSingletonArmyID(&s, *u, key.role); err == nil {
		t.Fatal("same actual callback identity collision accepted")
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) || s.AIObservationTrace != traceBefore {
		t.Fatal("collision consumed canonical/trace IDs or state")
	}
}

func TestNativeArmyRosterSourceOrderIsNotCanonicalArmyKeyOrder(t *testing.T) {
	s := nativeArmyRosterFixture(t)
	appendPhysicalUnit(t, &s, "z", "player-a", "t0", 0)
	appendPhysicalUnit(t, &s, "a", "player-a", "t0", 0)
	for _, p := range []armyCreatePayload{{ArmyID: "Z", UnitIDs: []string{"z"}}, {ArmyID: "A", UnitIDs: []string{"a"}}} {
		if err := createArmy(&s, "player-a", p, mustNativeRuntime(t, s)); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	s, err = DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if s.Armies[0].ID != "A" {
		t.Fatal("fixture not canonically key sorted")
	}
	ids, err := SourceActorArmyRoster(s, "player-a")
	if err != nil || !reflect.DeepEqual(ids, []string{"Z", "A"}) {
		t.Fatal("source array sorted by transport keys", ids, err)
	}
}
