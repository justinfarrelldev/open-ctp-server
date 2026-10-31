package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativePhysicalOrderFixture(t *testing.T, configure ...func(*rules.RuntimeRules)) State {
	t.Helper()
	s, p := nativeIdentityFixture(t)
	s.Tiles = []Tile{{ID: "t0", X: 0, Y: 0, Terrain: TerrainPlains}, {ID: "t1", X: 1, Y: 0, Terrain: TerrainPlains}}
	runtime, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	for _, apply := range configure {
		apply(runtime)
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions = raw
	s.Rules.ContentHash = hash
	s.AIControl.RulesHash = hash
	for _, player := range s.Players {
		if err := InitializeNativePlayerIdentity(&s, player.ID, rules.NativeGenderMale, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := InitializeNativeDiplomaticGenesis(&s, p); err != nil {
		t.Fatal(err)
	}
	return s
}
func appendPhysicalUnit(t *testing.T, s *State, id, actor, tile string, capacity int) {
	t.Helper()
	u := physicalBodyFixture(t).Units[0]
	u.ID = id
	u.ArmyID = ""
	u.OwnerID = actor
	u.TileID = tile
	u.CargoCapacity = capacity
	s.Units = append(s.Units, u)
	if err := NativePhysicalUnitAppended(s, id); err != nil {
		t.Fatal(err)
	}
}
func assertPhysicalIDs(t *testing.T, got []string, err error, want ...string) {
	t.Helper()
	if err != nil || got == nil || !reflect.DeepEqual(got, append([]string{}, want...)) {
		t.Fatalf("source roster got=%v want=%v err=%v", got, want, err)
	}
}
func TestNativePhysicalOrderRequiresActualEmptyFreshGenesisAndNeverBackfills(t *testing.T) {
	old := ordinaryBodyFixture()
	if err := InitializeNativePhysicalOrder(&old); err == nil {
		t.Fatal("old nil physical metadata backfilled")
	}
	if _, err := SourceActorUnitRoster(old, "player-a"); err == nil {
		t.Fatal("absent authority became known empty")
	}
	s := nativePhysicalOrderFixture(t)
	before, _ := CanonicalStateJSON(s)
	withUnits := s
	withUnits.Units = []Unit{physicalBodyFixture(t).Units[0]}
	if err := InitializeNativePhysicalOrder(&withUnits); err == nil || withUnits.NativePhysicalOrder != nil {
		t.Fatal("sorted/postappend snapshot became source birth authority")
	}
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	a, e := SourceActorUnitRoster(s, "player-a")
	assertPhysicalIDs(t, a, e)
	a, e = SourceCellUnitRoster(s, s.Tiles[0].ID)
	assertPhysicalIDs(t, a, e)
	if _, e = SourceCellUnitRoster(s, "unknown-tile"); e == nil {
		t.Fatal("absent tile became known empty")
	}
	if _, e = SourceActorUnitRoster(s, "not-born"); e == nil {
		t.Fatal("absent actor became known empty")
	}
	if _, e = SourceCargoUnitRoster(s, "not-carrier"); e == nil {
		t.Fatal("absent carrier became known empty")
	}
	if err := InitializeNativePhysicalOrder(&s); err == nil {
		t.Fatal("double initialization accepted")
	}
	after, _ := CanonicalStateJSON(s)
	if bytes.Equal(before, after) {
		t.Fatal("fresh physical authority not canonical")
	}
}
func TestNativePhysicalOrderSourceStableDeleteAndLeaveReenterNotBirthSort(t *testing.T) {
	s := nativePhysicalOrderFixture(t)
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	tile, other := s.Tiles[0].ID, s.Tiles[1].ID
	for _, id := range []string{"z", "a", "m"} {
		appendPhysicalUnit(t, &s, id, "player-a", tile, 0)
	}
	u, _ := ownedUnit(&s, "player-a", "a")
	before := *u
	u.TileID = other
	if err := NativePhysicalUnitMutated(&s, before); err != nil {
		t.Fatal(err)
	}
	before = *u
	u.TileID = tile
	if err := NativePhysicalUnitMutated(&s, before); err != nil {
		t.Fatal(err)
	}
	a, e := SourceCellUnitRoster(s, tile)
	assertPhysicalIDs(t, a, e, "z", "m", "a")
	a, e = SourceActorUnitRoster(s, "player-a")
	assertPhysicalIDs(t, a, e, "z", "a", "m")
	if err := NativePhysicalUnitRemoving(&s, "z"); err != nil {
		t.Fatal(err)
	}
	units := s.Units[:0]
	for _, u := range s.Units {
		if u.ID != "z" {
			units = append(units, u)
		}
	}
	s.Units = units
	a, e = SourceActorUnitRoster(s, "player-a")
	assertPhysicalIDs(t, a, e, "a", "m")
	a, e = SourceCellUnitRoster(s, tile)
	assertPhysicalIDs(t, a, e, "m", "a")
	a[0] = "alias"
	a, e = SourceCellUnitRoster(s, tile)
	assertPhysicalIDs(t, a, e, "m", "a")
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	a, e = SourceActorUnitRoster(restored, "player-a")
	assertPhysicalIDs(t, a, e, "a", "m")
	a, e = SourceCellUnitRoster(restored, tile)
	assertPhysicalIDs(t, a, e, "m", "a")
	// Identical ID set in a different actual order is a different evidence identity.
	restored.NativePhysicalOrder.Cells[0].UnitIDs = []string{"a", "m"}
	changed, err := CanonicalStateJSON(restored)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(raw, changed) {
		t.Fatal("semantic cell order lexically normalized")
	}
}
func TestNativePhysicalOrderCargoAndOwnerTransferAreActualDistinctMemberships(t *testing.T) {
	s := nativePhysicalOrderFixture(t)
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	tile := s.Tiles[0].ID
	appendPhysicalUnit(t, &s, "z", "player-a", tile, 0)
	appendPhysicalUnit(t, &s, "carrier", "player-a", tile, 3)
	appendPhysicalUnit(t, &s, "a", "player-a", tile, 0)
	a, e := SourceCargoUnitRoster(s, "carrier")
	assertPhysicalIDs(t, a, e)
	u, _ := ownedUnit(&s, "player-a", "a")
	before := *u
	u.TransportID = "carrier"
	u.TileID = ""
	if err := NativePhysicalUnitMutated(&s, before); err != nil {
		t.Fatal(err)
	}
	a, e = SourceCellUnitRoster(s, tile)
	assertPhysicalIDs(t, a, e, "z", "carrier")
	a, e = SourceCargoUnitRoster(s, "carrier")
	assertPhysicalIDs(t, a, e, "a")
	a, e = SourceActorUnitRoster(s, "player-a")
	assertPhysicalIDs(t, a, e, "z", "carrier", "a")
	before = *u
	u.TransportID = ""
	u.TileID = tile
	if err := NativePhysicalUnitMutated(&s, before); err != nil {
		t.Fatal(err)
	}
	a, e = SourceCellUnitRoster(s, tile)
	assertPhysicalIDs(t, a, e, "z", "carrier", "a")
	a, e = SourceCargoUnitRoster(s, "carrier")
	assertPhysicalIDs(t, a, e)
	before = *u
	u.OwnerID = "player-b"
	if err := NativePhysicalUnitMutated(&s, before); err != nil {
		t.Fatal(err)
	}
	a, e = SourceActorUnitRoster(s, "player-a")
	assertPhysicalIDs(t, a, e, "z", "carrier")
	a, e = SourceActorUnitRoster(s, "player-b")
	assertPhysicalIDs(t, a, e, "a")
	a, e = SourceCellUnitRoster(s, tile)
	assertPhysicalIDs(t, a, e, "z", "carrier", "a")
	dto, err := OwnNativePhysicalOrder(s, "player-a")
	if err != nil || dto == nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(dto)
	if bytes.Contains(raw, []byte(`"a"`)) || bytes.Contains(raw, []byte("player-b")) {
		t.Fatal("owner DTO disclosed foreign cell membership")
	}
	dto.UnitIDs[0] = "alias"
	a, e = SourceActorUnitRoster(s, "player-a")
	assertPhysicalIDs(t, a, e, "z", "carrier")
}

func TestNativePhysicalOrderActualHumanAIGroupingMovementAndCargoDeathCallbacks(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		s := nativePhysicalOrderFixture(t)
		for n := range s.Players {
			if s.Players[n].ID == "player-a" {
				s.Players[n].Controller = controller
			}
		}
		if err := InitializeNativePhysicalOrder(&s); err != nil {
			t.Fatal(err)
		}
		tile, other := s.Tiles[0].ID, s.Tiles[1].ID
		appendPhysicalUnit(t, &s, "z", "player-a", tile, 0)
		appendPhysicalUnit(t, &s, "a", "player-a", tile, 0)
		appendPhysicalUnit(t, &s, "waiting", "player-a", other, 0)
		apply := func(id, kind, payload string) {
			t.Helper()
			next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: id, ActorPlayerID: "player-a", Type: kind, Payload: []byte(payload)}, s.Rules, fixtureSources())
			if err != nil {
				t.Fatal(kind, err)
			}
			s = next
		}
		apply("group", CommandArmyCreate, `{"army_id":"source-army","unit_ids":["z","a"]}`)
		if !reflect.DeepEqual(s.Armies[0].UnitIDs, []string{"z", "a"}) {
			t.Fatal("physical source cohort became lexical")
		}
		payload, _ := json.Marshal(moveUnitPayload{UnitID: "z", Path: []string{other}})
		apply("move", CommandMoveUnit, string(payload))
		a, e := SourceCellUnitRoster(s, other)
		assertPhysicalIDs(t, a, e, "waiting", "z", "a")
		a, e = SourceActorUnitRoster(s, "player-a")
		assertPhysicalIDs(t, a, e, "z", "a", "waiting")
	}
	s := nativePhysicalOrderFixture(t)
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	tile := s.Tiles[0].ID
	appendPhysicalUnit(t, &s, "carrier", "player-a", tile, 4)
	appendPhysicalUnit(t, &s, "z", "player-a", tile, 0)
	appendPhysicalUnit(t, &s, "a", "player-a", tile, 0)
	carrier, _ := ownedUnit(&s, "player-a", "carrier")
	carrier.CargoDomains = []string{DomainLand}
	for n, id := range []string{"z", "a"} {
		payload, _ := json.Marshal(embarkPayload{UnitID: id, TransportID: "carrier"})
		next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: fmt.Sprintf("load-%d", n), ActorPlayerID: "player-a", Type: CommandEmbark, Payload: payload}, s.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		s = next
	}
	a, e := SourceCargoUnitRoster(s, "carrier")
	assertPhysicalIDs(t, a, e, "z", "a")
	a, e = SourceCellUnitRoster(s, tile)
	assertPhysicalIDs(t, a, e, "carrier")
	removeUnitAndCargo(&s, "carrier")
	if err := ValidateState(s); err != nil {
		t.Fatal(err)
	}
	a, e = SourceActorUnitRoster(s, "player-a")
	assertPhysicalIDs(t, a, e)
	a, e = SourceCellUnitRoster(s, tile)
	assertPhysicalIDs(t, a, e)
	if _, err := SourceCargoUnitRoster(s, "carrier"); err == nil {
		t.Fatal("dead carrier unknown became live empty")
	}
}

func TestNativePhysicalOrderRequiredWireOwnershipAndTransientFailureAdmission(t *testing.T) {
	s := nativePhysicalOrderFixture(t)
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	appendPhysicalUnit(t, &s, "z", "player-a", s.Tiles[0].ID, 0)
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{{`"native_physical_order":{`, `"native_physical_order":null,"native_physical_order":{`}, {`"actors":[`, `"actors":null,"actors":[`}, {`"unit_ids":["z"]`, `"unit_ids":null`}, {`"player_id":"player-a","unit_ids":["z"]`, `"player_id":"player-b","unit_ids":["z"]`}, {`"native_physical_order":{`, `"native_physical_order":{"caller_complete":true,`}} {
		bad := bytes.Replace(raw, []byte(change[0]), []byte(change[1]), 1)
		if bytes.Equal(raw, bad) {
			t.Fatal("wire fixture not changed")
		}
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("invalid wire/owner roster admitted", change)
		}
	}
	clone := cloneStateForNormalization(s)
	clone.NativePhysicalOrder.Actors[0].UnitIDs[0] = "alias"
	ids, e := SourceActorUnitRoster(s, "player-a")
	assertPhysicalIDs(t, ids, e, "z")
	failure := fmt.Errorf("physical callback invariant failed")
	noteNativePhysicalMutation(&s, failure)
	if err := ValidateState(s); err != failure {
		t.Fatal("void callback silently dropped failure", err)
	}
	if _, err := cloneOwnedState(s); err != failure {
		t.Fatal("execution clone dropped invalid-frame taint", err)
	}
	if _, err := CanonicalStateJSON(s); err != failure {
		t.Fatal("invalid callback frame persisted", err)
	}
}

func TestNativePhysicalOrderSelectedNilIsConstructionUnknownNotExecutionCertificate(t *testing.T) {
	s := nativePhysicalOrderFixture(t)
	if err := ValidateState(s); err != nil {
		t.Fatal("participant constructor validation must admit optional UNKNOWN", err)
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil || restored.NativePhysicalOrder != nil {
		t.Fatal("unknown physical authority defaulted during decoding", err)
	}
	if _, err := PrepareSourcePhysicalRosters(restored); err != ErrNativePhysicalOrderUnknown {
		t.Fatal("source getter certified missing startup", err)
	}
	if err := NativePhysicalUnitAppended(&restored, "missing"); err != ErrNativePhysicalOrderUnknown {
		t.Fatal("selected missing authority used legacy append fallback", err)
	}
	_, events, _, err := Apply(restored, Command{SchemaVersion: CommandSchemaV1, ID: "not-started", ActorPlayerID: "player-a", Type: CommandNoop, Payload: []byte(`{}`)}, restored.Rules, fixtureSources())
	if err != ErrNativePhysicalOrderUnknown || events != nil {
		t.Fatal("incomplete constructor emitted ordinary event", err)
	}
}

func TestNativePhysicalOrderProductionAndActualLateActorBirthCallbacks(t *testing.T) {
	s := nativePhysicalOrderFixture(t)
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	rt, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(rt.Units) == 0 {
		t.Fatal("missing actual production fixture definitions")
	}
	city := City{ID: "actual-production-city", OwnerID: "player-a", TileID: s.Tiles[0].ID, Population: 5}
	item := ProductionItem{EntryID: "actual-entry", ID: rt.Units[0].ID, Kind: "unit"}
	if err := completeUnitProduction(&s, &city, item, rt); err != nil {
		t.Fatal(err)
	}
	if len(s.Units) != 1 {
		t.Fatal("actual completion failed to append ordinary unit")
	}
	ids, e := SourceActorUnitRoster(s, "player-a")
	assertPhysicalIDs(t, ids, e, s.Units[0].ID)
	s.Phase.Turn = 4
	s.Revision = 7
	s.EventSequence = 9
	player := s.Players[0]
	player.ID = "late"
	player.NationID = "late-nation"
	index := 3
	player.NativeIndex = &index
	s.Players = append(s.Players, player)
	s.Nations = append(s.Nations, Nation{ID: "late-nation", CivilizationID: "CIV"})
	if err := RegisterNativePhysicalActorBirth(&s, "late"); err == nil {
		t.Fatal("native index alone fabricated real participant birth")
	}
	if err := initializeNativeBornIdentity(&s, "late", rules.NativeGenderMale, rt); err != nil {
		t.Fatal(err)
	}
	if err := RegisterNativePhysicalActorBirth(&s, "late"); err != nil {
		t.Fatal(err)
	}
	ids, e = SourceActorUnitRoster(s, "late")
	assertPhysicalIDs(t, ids, e)
	appendPhysicalUnit(t, &s, "new-late-unit", "late", s.Tiles[1].ID, 0)
	ids, e = SourceActorUnitRoster(s, "late")
	assertPhysicalIDs(t, ids, e, "new-late-unit")
	if err := RegisterNativePhysicalActorBirth(&s, "late"); err == nil {
		t.Fatal("late birth double-counted")
	}
}
