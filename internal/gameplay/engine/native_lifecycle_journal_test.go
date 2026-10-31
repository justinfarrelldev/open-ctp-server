package engine

import (
	"bytes"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"strings"
	"testing"
)

// Player::InsertUnitReference/RemoveUnitReference, UnitData::ResetUnitOwner and
// ChangeArmy: genuine initial cohort is recorded once; later append/transfer/
// group/death callbacks retain ordered positive facts, never snapshot absence.
func nativeLifecycleJournalFixture(t *testing.T) State {
	t.Helper()
	s := nativePhysicalOrderFixture(t)
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	appendPhysicalUnit(t, &s, "z", "player-a", "t0", 0)
	appendPhysicalUnit(t, &s, "a", "player-a", "t0", 0)
	for _, actor := range []string{"player-a", "player-b"} {
		if err := InitializeNativeLifecycleJournal(&s, actor); err != nil {
			t.Fatal(err)
		}
	}
	return s
}
func TestNativeLifecycleJournalInitialThenActualAppendGroupTransferAndLoss(t *testing.T) {
	s := nativeLifecycleJournalFixture(t)
	baseline, err := OwnNativeLifecycleCursor(s, "player-a")
	if err != nil || baseline == nil || baseline.LastMutation != 0 || !reflect.DeepEqual(baseline.Baseline.UnitIDs, []string{"z", "a"}) {
		t.Fatal(baseline, err)
	}
	if s.AIObservationTrace != nil {
		t.Fatal("initial units also minted duplicate append events")
	}
	appendPhysicalUnit(t, &s, "produced", "player-a", "t0", 0)
	if err := createArmy(&s, "player-a", armyCreatePayload{ArmyID: "group", UnitIDs: []string{"z", "a"}}, mustNativeRuntime(t, s)); err != nil {
		t.Fatal(err)
	}
	u, _ := unitByID(s, "produced")
	before := *u
	u.OwnerID = "player-b"
	if err := NativePhysicalUnitMutated(&s, before); err != nil {
		t.Fatal(err)
	}
	removeUnitAndCargo(&s, "a")
	batch := takeAIObservationBatch(&s)
	if batch == nil || batch.LifecycleSchema != NativeLifecycleJournalVersion {
		t.Fatal("actual callbacks not journaled", batch)
	}
	var own, other []NativeLifecycleObservation
	for _, f := range batch.Lifecycle {
		if err := ValidateNativeLifecycleObservation(f, f.PlayerID, s.Phase.Turn); err != nil {
			t.Fatal(err)
		}
		if f.PlayerID == "player-a" {
			own = append(own, f)
		} else {
			other = append(other, f)
		}
	}
	if len(own) != 5 || len(other) != 1 {
		t.Fatalf("actual append, two groups, transfer-loss, death: own=%+v other=%+v", own, other)
	}
	for i, f := range own {
		if f.Mutation != uint64(i+1) {
			t.Fatal("non-contiguous actual owner mutation", own)
		}
	}
	if own[0].Kind != "unit-created" || own[3].Kind != "unit-lost" || own[4].Kind != "unit-removed" || other[0].Kind != "unit-acquired" {
		t.Fatal("birth/transfer/death conflated", own, other)
	}
	encoded, _ := json.Marshal(own[3])
	if bytes.Contains(encoded, []byte("player-b")) {
		t.Fatal("foreign new owner leaked through own loss")
	}
	cursor, err := OwnNativeLifecycleCursor(s, "player-a")
	if err != nil || cursor.LastMutation != 5 || !reflect.DeepEqual(cursor.Baseline.UnitIDs, []string{"z", "a"}) {
		t.Fatal(cursor, err)
	}
	cursor.Baseline.UnitIDs[0] = "alias"
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	cursor, err = OwnNativeLifecycleCursor(restored, "player-a")
	if err != nil || cursor.LastMutation != 5 || cursor.Baseline.UnitIDs[0] != "z" {
		t.Fatal("restart/ownership", cursor, err)
	}
}
func mustNativeRuntime(t *testing.T, s State) *rules.RuntimeRules {
	t.Helper()
	rt, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	return rt
}
func TestNativeLifecycleJournalNoBackfillAndClosedWire(t *testing.T) {
	legacy := ordinaryBodyFixture()
	if err := InitializeNativeLifecycleJournal(&legacy, "player-a"); err == nil {
		t.Fatal("old absent history became known empty")
	}
	s := nativeLifecycleJournalFixture(t)
	if err := InitializeNativeLifecycleJournal(&s, "player-a"); err == nil {
		t.Fatal("duplicate initial baseline")
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, replacement := range []string{`"last_mutation":null`, `"last_mutation":0,"last_mutation":0`, `"unknown":0`} {
		bad := bytes.Replace(raw, []byte(`"last_mutation":0`), []byte(replacement), 1)
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("malformed journal accepted", replacement)
		}
	}
}

func TestNativeLifecycleJournalActualUpgradeAndProductionCallbacks(t *testing.T) {
	var originalType string
	s := nativePhysicalOrderFixture(t, func(rt *rules.RuntimeRules) {
		originalType = rt.Units[0].ID
		target := rt.Units[0]
		target.ID = "UPGRADED"
		target.UpgradeTo = nil
		rt.Units[0].UpgradeTo = []string{target.ID}
		rt.Units = append(rt.Units, target)
	})
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	rt := mustNativeRuntime(t, s)
	appendPhysicalUnit(t, &s, "actual", "player-a", "t0", 0)
	s.Units[0].TypeID = originalType
	if err := InitializeNativeLifecycleJournal(&s, "player-a"); err != nil {
		t.Fatal(err)
	}
	cmd := fixtureCommand()
	cmd.Type = CommandUpgradeUnit
	cmd.Payload = []byte(`{"unit_id":"actual","upgrade_to":"UPGRADED"}`)
	next, events, _, err := Apply(s, cmd, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if events[0].AIObservations == nil || len(events[0].AIObservations.Lifecycle) != 1 || events[0].AIObservations.Lifecycle[0].OwnAfter[0].TypeID != "UPGRADED" {
		t.Fatal("actual ordinary type change missing journal callback", events)
	}
	// Shared actual completion, not a queue-acceptance or free AI-unit callback.
	city := City{ID: "actual-production", OwnerID: "player-a", TileID: "t0", Population: 5}
	if err := completeUnitProduction(&next, &city, ProductionItem{EntryID: "actual-entry", ID: originalType, Kind: ProductionUnit}, rt); err != nil {
		t.Fatal(err)
	}
	batch := takeAIObservationBatch(&next)
	if batch == nil || len(batch.Lifecycle) != 1 || batch.Lifecycle[0].Mutation != 2 || batch.Lifecycle[0].Kind != "unit-created" {
		t.Fatal("actual production missing exact append birth", batch)
	}
}
func TestNativeLifecycleJournalSameIDLossAndReentryDoesNotCollapseToFinalSnapshot(t *testing.T) {
	s := nativeLifecycleJournalFixture(t)
	u, _ := unitByID(s, "z")
	before := *u
	u.OwnerID = "player-b"
	if err := NativePhysicalUnitMutated(&s, before); err != nil {
		t.Fatal(err)
	}
	before = *u
	u.OwnerID = "player-a"
	if err := NativePhysicalUnitMutated(&s, before); err != nil {
		t.Fatal(err)
	}
	removeUnitAndCargo(&s, "a")
	appendPhysicalUnit(t, &s, "a", "player-a", "t0", 0)
	batch := takeAIObservationBatch(&s)
	var kinds []string
	for _, f := range batch.Lifecycle {
		if f.PlayerID == "player-a" {
			kinds = append(kinds, f.Kind)
		}
	}
	if !reflect.DeepEqual(kinds, []string{"unit-lost", "unit-acquired", "unit-removed", "unit-created"}) {
		t.Fatal("same IDs/owner snapshot erased real intervening lifecycle", kinds)
	}
}

func TestNativeLifecycleJournalQueuedAcceptanceIsNotMutationAndResolutionClonesKeepCallbacks(t *testing.T) {
	for _, mode := range []string{"simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			s := nativeLifecycleJournalFixture(t)
			s.Phase.Mode = mode
			command := fixtureCommand()
			command.Type = CommandArmyCreate
			command.Payload = []byte(`{"army_id":"queued","unit_ids":["z","a"]}`)
			queued, events, _, err := Apply(s, command, s.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range events {
				if e.AIObservations != nil && len(e.AIObservations.Lifecycle) > 0 {
					t.Fatal("planning acceptance counted as actual group mutation")
				}
			}
			cursor, _ := OwnNativeLifecycleCursor(queued, "player-a")
			if cursor.LastMutation != 0 {
				t.Fatal("queue acceptance advanced physical highwater")
			}
			command.Type = CommandRoundComplete
			command.ID = "close-a"
			command.Payload = []byte(`{}`)
			waiting, _, _, err := Apply(queued, command, s.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			raw, err := CanonicalStateJSON(waiting)
			if err != nil {
				t.Fatal(err)
			}
			waiting, err = DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			command.ID = "close-b"
			command.ActorPlayerID = "player-b"
			resolved, events, _, err := Apply(waiting, command, s.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			var facts []NativeLifecycleObservation
			for _, e := range events {
				if e.AIObservations != nil {
					facts = append(facts, e.AIObservations.Lifecycle...)
				}
			}
			if len(facts) != 2 || facts[0].Mutation != 1 || facts[1].Mutation != 2 || facts[0].Kind != "unit-grouped" {
				t.Fatal("actual queued callback chronology lost across round clones", facts)
			}
			cursor, _ = OwnNativeLifecycleCursor(resolved, "player-a")
			if cursor.LastMutation != 2 {
				t.Fatal("actual final callback frontier lost")
			}
		})
	}
}
func TestNativeLifecycleJournalRejectedAndStaleWorkPublishNeitherMutationsNorHighwater(t *testing.T) {
	s := nativeLifecycleJournalFixture(t)
	before, _ := CanonicalStateJSON(s)
	command := fixtureCommand()
	command.Type = CommandArmyCreate
	command.Payload = []byte(`{"army_id":"bad","unit_ids":["z","foreign"]}`)
	if _, events, _, err := Apply(s, command, s.Rules, fixtureSources()); err == nil || events != nil {
		t.Fatal("failed ordinary group published callbacks")
	}
	command.Payload = []byte(`{"army_id":"valid","unit_ids":["z","a"]}`)
	command.AI = &AIWorkTransition{ExpectedSequence: 5, Next: aiWork(t, "player-a", 1, 6, "native")}
	if _, events, _, err := Apply(s, command, s.Rules, fixtureSources()); err == nil || events != nil {
		t.Fatal("stale work CAS published native callbacks")
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) {
		t.Fatal("rejected/STALE command modified original journal")
	}
}

func TestNativePhysicalBodyArmyReferencesRequireExplicitSourceOrderProfile(t *testing.T) {
	s := physicalBodyFixture(t)
	s.Units = append(s.Units, Unit{ID: "other", OwnerID: "player-a", TileID: "home", Domain: DomainLand, Movement: 1, MaxMovement: 1, Health: 1, MaxHealth: 1})
	command := fixtureCommand()
	command.Type = CommandArmyCreate
	command.Payload = []byte(`{"army_id":"group","unit_ids":["actor","other"]}`)
	_, events, _, err := Apply(s, command, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	fact := events[0].AIObservations.PhysicalBodies[0]
	fact.OwnArmiesAfter = []AIPhysicalArmyFact{{ArmyID: "group", MemberOrderVersion: rules.OriginalArmyMemberOrderVersion, UnitIDs: []string{"actor", "other"}}}
	if err := ValidateAIPhysicalBodyObservation(fact, "player-a", 1); err == nil {
		t.Fatal("unselected old body profile admitted new source-order historical references")
	}
}

func TestNativeLifecycleGroupCreationRetainsActualPerInsertPrefix(t *testing.T) {
	s := nativeLifecycleJournalFixture(t)
	if err := createArmy(&s, "player-a", armyCreatePayload{ArmyID: "created", UnitIDs: []string{"z", "a"}}, mustNativeRuntime(t, s)); err != nil {
		t.Fatal(err)
	}
	batch := takeAIObservationBatch(&s)
	if len(batch.Lifecycle) != 2 || len(batch.Lifecycle[0].ArmiesAfter) != 1 || !reflect.DeepEqual(batch.Lifecycle[0].ArmiesAfter[0].UnitIDs, []string{"z"}) || !reflect.DeepEqual(batch.Lifecycle[1].ArmiesAfter[0].UnitIDs, []string{"z", "a"}) {
		t.Fatal("actual ArmyData::Insert prefix was replaced with final group snapshot", batch.Lifecycle)
	}
}

func TestNativeLifecycleFactsBoundEveryOwnReferenceBeforeEncoding(t *testing.T) {
	f := NativeLifecycleObservation{Turn: 1, PlayerID: "player-a", NativeIdentityHash: strings.Repeat("a", 64), Mutation: 1, Kind: "unit-created", OwnBefore: []AIPhysicalUnitFact{}, OwnAfter: []AIPhysicalUnitFact{{UnitID: "actual", TileID: "home", TypeID: "TYPE", Health: 1}}, ArmiesBefore: []AIPhysicalArmyFact{}, ArmiesAfter: []AIPhysicalArmyFact{}}
	for _, field := range []string{"type", "tile", "army", "carrier"} {
		t.Run(field, func(t *testing.T) {
			copy := f
			copy.OwnAfter = cloneAIPhysicalUnits(f.OwnAfter)
			bad := strings.Repeat("x", 4097)
			switch field {
			case "type":
				copy.OwnAfter[0].TypeID = bad
			case "tile":
				copy.OwnAfter[0].TileID = bad
			case "army":
				copy.OwnAfter[0].ArmyID = bad
			case "carrier":
				copy.OwnAfter[0].TileID = ""
				copy.OwnAfter[0].TransportID = bad
			}
			if err := ValidateNativeLifecycleObservation(copy, "player-a", 1); err == nil {
				t.Fatal("unbounded own lifecycle reference admitted", field)
			}
		})
	}
}
