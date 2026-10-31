package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// UnitData.m_hp is double. A live half hitpoint must never floor to dead or
// derive source authority from the compatibility mirror.
func TestNativeUnitHealthSingleExactCurrentAndDerivedMirror(t *testing.T) {
	unit := Unit{Health: 10, MaxHealth: 15}
	if _, err := CurrentUnitHealth(unit); !errors.Is(err, ErrNativeUnitHealthUnavailable) {
		t.Fatal("old nil HP inferred from legacy mirror", err)
	}
	unit.NativeHealth = &NativeUnitHealth{Version: NativeUnitHealthVersion, Current: 10}
	for _, hp := range []float64{.5, 1.5, 11.5, 0} {
		if err := SetNativeUnitHealth(&unit, hp); err != nil {
			t.Fatal(err)
		}
		got, err := CurrentUnitHealth(unit)
		if err != nil || got != hp || unit.Health != int(math.Ceil(hp)) {
			t.Fatal(unit, got, err)
		}
		if (unitCurrentHealth(unit) > 0) != (hp > 0) {
			t.Fatal("derived integer mirror became native death authority", unit)
		}
	}
	beforeMirror, beforeCurrent := unit.Health, unit.NativeHealth.Current
	for _, hp := range []float64{-1, math.NaN(), math.Inf(1), math.MaxFloat64} {
		if err := SetNativeUnitHealth(&unit, hp); err == nil || unit.Health != beforeMirror || unit.NativeHealth.Current != beforeCurrent {
			t.Fatal("invalid health published", unit, err)
		}
	}
	raw, err := json.Marshal(unit.NativeHealth)
	if err != nil {
		t.Fatal(err)
	}
	var got NativeUnitHealth
	if err := json.Unmarshal(raw, &got); err != nil || got.Current != 0 {
		t.Fatal(got, err)
	}
	for _, raw := range []string{`null`, `{}`, `{"version":"ctp2-source-unit-health-v1","current":null}`, `{"version":"ctp2-source-unit-health-v1","current":1,"current":2}`, `{"version":"ctp2-source-unit-health-v1","current":1,"maximum":10}`} {
		if err := json.Unmarshal([]byte(raw), &got); err == nil {
			t.Fatal("unclosed canonical HP", raw)
		}
	}
}

func nativeExactHealthState(t *testing.T, configure ...func(*State, *rules.RuntimeRules)) (State, *rules.RuntimeRules) {
	t.Helper()
	var runtime *rules.RuntimeRules
	state, _ := nativePhysicalWorldState(t, func(state *State, rt *rules.RuntimeRules) {
		root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
		raw, err := os.ReadFile(filepath.Join(root, "ctp2_data/default/gamedata/Units.txt"))
		if err != nil {
			t.Fatal(err)
		}
		traits, err := rules.CompileNativeUnitHealth(raw)
		if err != nil {
			t.Fatal(err)
		}
		byID := map[string]rules.RuntimeNativeUnitHealth{}
		for _, p := range traits {
			byID[p.UnitID] = p
		}
		for n := range rt.Units {
			p, known := byID[rt.Units[n].ID]
			if !known {
				t.Fatal("fixture unit absent raw source", rt.Units[n].ID)
			}
			rt.Units[n].NativeHealth = &p
		}
		rt.NativeUnitHealthVersion = rules.NativeUnitHealthVersion
		for _, apply := range configure {
			apply(state, rt)
		}
		runtime = rt
	})
	return state, runtime
}
func appendNativeHealthUnit(t *testing.T, s *State, id, owner, tile string) {
	t.Helper()
	s.Units = append(s.Units, Unit{ID: id, TypeID: "UNIT_WARRIOR", OwnerID: owner, TileID: tile, Domain: DomainLand, Health: 999, MaxHealth: 999, Movement: 100, MaxMovement: 100, Strength: 1, Armor: 1, Attack: 100, Defense: 1, Firepower: 1, VisibilityRange: 10})
	if err := NativePhysicalUnitAppended(s, id); err != nil {
		t.Fatal(err)
	}
}
func TestNativeUnitHealthActualBirthRestartCloneAndNoSnapshotBackfill(t *testing.T) {
	state, _ := nativeExactHealthState(t)
	appendNativeHealthUnit(t, &state, "source-unit", "player-a", state.Tiles[0].ID)
	u := &state.Units[0]
	if got, err := CurrentUnitHealth(*u); err != nil || got != 10 || u.Health != 10 || u.MaxHealth != 10 {
		t.Fatal("birth borrowed caller health instead of actual source", u, err)
	}
	if err := SetNativeUnitHealth(u, .5); err != nil {
		t.Fatal(err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	clone, err := canonicalClone(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetNativeUnitHealth(&clone.Units[0], 1.5); err != nil {
		t.Fatal(err)
	}
	if loaded.Units[0].NativeHealth.Current != .5 || state.Units[0].NativeHealth.Current != .5 {
		t.Fatal("exact HP aliases canonical/restart objects")
	}
	loaded.Units[0].NativeHealth = nil
	if _, err := CanonicalStateJSON(loaded); !errors.Is(err, ErrNativeUnitHealthUnavailable) {
		t.Fatal("selected old nil HP treated as integer history", err)
	}
	for _, change := range [][2]string{{`"native_health":{`, `"native_health":null,"native_health":{`}, {`"current":0.5`, `"current":0.5,"current":1.5`}, {`"current":0.5`, `"current":null`}, {`"units":[`, `"units":[],"units":[`}} {
		bad := bytes.Replace(raw, []byte(change[0]), []byte(change[1]), 1)
		if bytes.Equal(bad, raw) {
			t.Fatal("test did not alter canonical HP")
		}
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("ambiguous exact HP admitted", change)
		}
	}
}

func TestNativeUnitHealthActualStrikeUsesExactCurrentNotCompatibilityMirror(t *testing.T) {
	state, runtime := nativeExactHealthState(t)
	appendNativeHealthUnit(t, &state, "attacker", "player-a", state.Tiles[0].ID)
	appendNativeHealthUnit(t, &state, "target", "player-b", state.Tiles[1].ID)
	target := &state.Units[1]
	target.Defense = 0
	if err := MarkNativeUnitProfessional(context.Background(), &state, target.ID); err != nil {
		t.Fatal(err)
	}
	if err := SetNativeUnitHealth(target, 1.5); err != nil {
		t.Fatal(err)
	}
	combatStrikeWithRuntime(&state, fixtureSources(), []*Unit{&state.Units[0]}, []*Unit{target}, false, &CombatResult{}, runtime)
	if got, err := CurrentUnitHealth(*target); err != nil || got != .5 || target.Health != 1 || len(livingCombatUnits([]*Unit{target})) != 1 {
		t.Fatal("ordinary strike lost exact half HP", got, target, err)
	}
	combatStrikeWithRuntime(&state, fixtureSources(), []*Unit{&state.Units[0]}, []*Unit{target}, false, &CombatResult{}, runtime)
	if got, err := CurrentUnitHealth(*target); err != nil || got != 0 || target.Health != 0 || len(livingCombatUnits([]*Unit{target})) != 0 {
		t.Fatal("ordinary source death consumed integer mirror", got, target, err)
	}
}

func TestNativeUnitHealthSharedUpgradePreservesFractionalRatio(t *testing.T) {
	unit := Unit{ID: "old", Health: 2, MaxHealth: 10, NativeHealth: &NativeUnitHealth{Version: NativeUnitHealthVersion, Current: 1.5}}
	if err := applyUnitDefinition(&unit, rules.RuntimeUnitDefinition{ID: "new", Health: 15}, 15); err != nil {
		t.Fatal(err)
	}
	if got, err := CurrentUnitHealth(unit); err != nil || got != 2.25 || unit.Health != 3 || unit.MaxHealth != 15 {
		t.Fatal("upgrade used integer mirror ratio", unit, got, err)
	}
}
func TestNativeUnitHealthOwnerTransferRetainsExactCurrentAndUpdatesDerivedMaximum(t *testing.T) {
	state, _ := nativeExactHealthState(t)
	nation := nationForID(&state, nationForPlayer(state, "player-a"))
	nation.Effects = []Effect{{ID: "actual-hp-bonus", Kind: EffectIncreaseHP, Value: 5}}
	appendNativeHealthUnit(t, &state, "gift", "player-a", state.Tiles[0].ID)
	before := state.Units[0]
	if before.NativeHealth.Current != 15 {
		t.Fatal(before)
	}
	state.Units[0].OwnerID = "player-b"
	if err := NativePhysicalUnitMutated(&state, before); err != nil {
		t.Fatal(err)
	}
	if state.Units[0].NativeHealth.Current != 15 || state.Units[0].MaxHealth != 10 {
		t.Fatal("owner change invented HP loss or retained old max", state.Units[0])
	}
	if _, err := CanonicalStateJSON(state); err != nil {
		t.Fatal(err)
	}
}

func TestNativeUnitHealthCannotAdvanceThroughLegacyTurnCallbacks(t *testing.T) {
	state, _ := nativeExactHealthState(t)
	appendNativeHealthUnit(t, &state, "own", "player-a", state.Tiles[0].ID)
	_, _, _, err := ApplyContext(context.Background(), state, Command{SchemaVersion: CommandSchemaV1, ID: "no-legacy-cycle", ActorPlayerID: "player-a", Type: CommandPass}, state.Rules, fixtureSources())
	if !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) {
		t.Fatal("exact HP opted into unimplemented integer annual/actor callbacks", err)
	}
}

func TestNativeUnitHealthDamageConsumesActualRetainedReadinessNotDesiredOrCentis(t *testing.T) {
	state, rt := nativeExactHealthState(t, func(_ *State, rt *rules.RuntimeRules) {
		p := &rules.RuntimeNativeReadiness{Version: rules.NativeReadinessVersion, GovernmentSourceHash: strings.Repeat("a", 64)}
		for n, g := range rt.Governments {
			p.Governments = append(p.Governments, rules.NativeReadinessGovernment{ID: g.ID, SourceIndex: n, PeaceHP: .5, AlertHP: .8, WarHP: 1, TurnsToNewReadiness: 20, PeaceHPDeclared: true, AlertHPDeclared: true, WarHPDeclared: true, TurnsDeclared: true})
		}
		rt.NativeReadiness = p
	})
	if err := InitializeNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if err := SetNativeReadinessLevel(&state, "player-a", "peace", false); err != nil {
		t.Fatal(err)
	}
	if err := BeginNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	if err := SetNativeReadinessLevel(&state, "player-a", "alert", false); err != nil {
		t.Fatal(err)
	}
	state.Phase.Turn = 2
	if err := BeginNativeReadiness(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	appendNativeHealthUnit(t, &state, "target", "player-a", state.Tiles[0].ID)
	if err := SetNativeUnitHealth(&state.Units[0], 5); err != nil {
		t.Fatal(err)
	}
	if err := applyNativeUnitDamage(state, &state.Units[0], 1, rt); err != nil {
		t.Fatal("actual retained source readiness unavailable", err)
	}
	want := 5 - 1.0/.515
	if math.Abs(state.Units[0].NativeHealth.Current-want) > 1e-14 || state.Units[0].Health != 4 {
		t.Fatal("damage borrowed desired .8/roundedcentis/default1", state.Units[0], want)
	}
	before := state.Units[0].NativeHealth.Current
	state.Nations[0].NativeEconomy.Readiness.HPModifier = 0
	if err := applyNativeUnitDamage(state, &state.Units[0], 1, rt); err == nil || state.Units[0].NativeHealth.Current != before {
		t.Fatal("known zero divisor defaulted or mutated HP", err)
	}
}
