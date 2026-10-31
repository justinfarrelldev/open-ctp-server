package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"strings"
	"testing"
)

// Source capability fixture: hunger15 and raw .1/.2/.3 coefficients preserve
// fractional1.5, not a claim that the selected Warrior has hunger15 (it has1).
func nativeMaterialState(t *testing.T, configure ...func(*rules.RuntimeRules)) (State, *rules.RuntimeRules) {
	t.Helper()
	state, runtime := nativeExactHealthState(t, func(state *State, rt *rules.RuntimeRules) {
		rt.NativeArmyRosterVersion = rules.NativeArmyRosterVersion
		rt.NativeTransitVersion = rules.NativeTransitVersion
		rt.NativePhysicalQueueVersion = rules.NativePhysicalQueueVersion
		material := &rules.RuntimeNativeReadinessMaterial{Version: rules.NativeReadinessMaterialVersion, GovernmentSourceHash: strings.Repeat("a", 64), Units: []rules.NativeReadinessMaterialUnit{}, Governments: []rules.NativeReadinessMaterialGovernment{}}
		for _, unit := range rt.Units {
			material.Units = append(material.Units, rules.NativeReadinessMaterialUnit{ID: unit.ID, SourceIndex: unit.SourceIndex - 1, ShieldHunger: 15})
			material.UnitSourceHash = unit.NativeHealth.SourceSHA256
		} // Preserve original DB ordinal, not canonical unit sort.
		for i := 0; i < len(material.Units); i++ {
			for j := i + 1; j < len(material.Units); j++ {
				if material.Units[j].SourceIndex < material.Units[i].SourceIndex {
					material.Units[i], material.Units[j] = material.Units[j], material.Units[i]
				}
			}
		}
		p := &rules.RuntimeNativeReadiness{Version: rules.NativeReadinessVersion, GovernmentSourceHash: material.GovernmentSourceHash, Material: material, Governments: []rules.NativeReadinessGovernment{}}
		for n, g := range rt.Governments {
			p.Governments = append(p.Governments, rules.NativeReadinessGovernment{ID: g.ID, SourceIndex: n, PeaceHP: .5, AlertHP: .8, WarHP: 1, TurnsToNewReadiness: 20, PeaceHPDeclared: true, AlertHPDeclared: true, WarHPDeclared: true, TurnsDeclared: true})
			material.Governments = append(material.Governments, rules.NativeReadinessMaterialGovernment{ID: g.ID, SourceIndex: n, Peace: .1, Alert: .2, War: .3, Support: 1})
		}
		rt.NativeReadiness = p
		for i := range state.Nations {
			if state.Nations[i].GovernmentID == "" {
				state.Nations[i].GovernmentID = state.Nations[0].GovernmentID
			}
		}
		for _, apply := range configure {
			apply(rt)
		}
	})
	if err := InitializeNativeArmyRoster(&state); err != nil {
		t.Fatal(err)
	}
	for _, actor := range state.Players {
		if err := InitializeNativeReadiness(&state, actor.ID); err != nil {
			t.Fatal(err)
		}
	}
	return state, runtime
}
func TestNativeReadinessMaterialGenuineBirthFractionalCostAndActualCurrentUnsupport(t *testing.T) {
	state, _ := nativeMaterialState(t)
	p := state.Nations[0].NativeEconomy.Readiness
	if p.Material == nil || p.Material.Cost != 0 || p.Material.IgnoreUnsupport || p.Material.PercentLastTurn != 0 {
		t.Fatal("not genuine ctor material", p)
	}
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	if math.Abs(p.Material.Cost-4.5) > 1e-12 {
		t.Fatal("birth did not support source raw unit", p.Material)
	}
	if err := SetNativeReadinessLevel(&state, "player-a", "peace", false); err != nil {
		t.Fatal(err)
	}
	if p.Material.Cost != 1.5 {
		t.Fatal("SetLevel actual army recalc lost fraction", p.Material)
	}
	if err := MarkNativeUnitProfessional(context.Background(), &state, "unit"); err != nil {
		t.Fatal(err)
	}
	if p.Material.Cost != 1.5 {
		t.Fatal("professional flag retroactively rewrote ledger")
	}
	if err := unsupportNativeReadinessUnit(&state, *mustUnit(t, state, "unit")); err != nil {
		t.Fatal(err)
	}
	if p.Material.Cost != 1.5 {
		t.Fatal("Unsupport used past birth cost, not CURRENT professional0", p.Material)
	}
}
func mustUnit(t *testing.T, state State, id string) *Unit {
	t.Helper()
	u, known := unitByID(state, id)
	if !known {
		t.Fatal("missing unit", id)
	}
	return u
}
func TestNativeReadinessMaterialMissingHistoryCannotRecomputeSnapshot(t *testing.T) {
	state, _ := nativeMaterialState(t)
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	state.Nations[0].NativeEconomy.Readiness.Material = nil
	before, _ := CanonicalStateJSON(state)
	if err := SetNativeReadinessLevel(&state, "player-a", "peace", false); err == nil {
		t.Fatal("missing ledger guessed from current roster")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("missing ledger changed HP/level")
	}
}

func TestNativeReadinessMaterialActualOwnerLossAndAcquisitionUseCurrentCost(t *testing.T) {
	state, runtime := nativeMaterialState(t)
	state.Cities = []City{{ID: "capital", OwnerID: "player-a", TileID: state.Tiles[0].ID, Population: 1}}
	if err := initializeNativeCityEconomy(&state, "capital", runtime); err != nil {
		t.Fatal(err)
	}
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	state.Units[0].Effects = append(state.Units[0].Effects, Effect{Kind: EffectCanBeGifted})
	if err := giftUnit(&state, "player-a", giftUnitPayload{UnitID: "unit", TargetPlayerID: "player-b"}); err != nil {
		t.Fatal(err)
	}
	if state.Nations[0].NativeEconomy.Readiness.Material.Cost != 0 || state.Nations[1].NativeEconomy.Readiness.Material.Cost != 4.5 {
		t.Fatal("real owner callback did not Unsupport/Support sole ledgers", state.Nations[0].NativeEconomy.Readiness.Material, state.Nations[1].NativeEconomy.Readiness.Material)
	}
}
func TestNativeReadinessMaterialSetLevelRecalcExcludesCargoUnlikeRealBirthLedger(t *testing.T) {
	state, _ := nativeMaterialState(t)
	state.Units = append(state.Units, Unit{ID: "carrier", TypeID: "UNIT_WARRIOR", OwnerID: "player-a", TileID: state.Tiles[0].ID, Domain: DomainLand, CargoCapacity: 1, CargoDomains: []string{DomainLand}})
	if err := NativePhysicalUnitAppended(&state, "carrier"); err != nil {
		t.Fatal(err)
	}
	appendNativeMaterialCargo(t, &state, "cargo", "carrier")
	if state.Nations[0].NativeEconomy.Readiness.Material.Cost != 9 {
		t.Fatal("cargo birth not supported")
	}
	if err := SetNativeReadinessLevel(&state, "player-a", "peace", false); err != nil {
		t.Fatal(err)
	}
	if state.Nations[0].NativeEconomy.Readiness.Material.Cost != 1.5 {
		t.Fatal("SetLevel recomputed cargo into source army-only ledger")
	}
}
func TestNativeReadinessMaterialActualProfessionalWrapperUnsupportsBeforeFlag(t *testing.T) {
	state, _ := nativeMaterialState(t)
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	if err := SetNativeUnitProfessional(context.Background(), &state, "unit"); err != nil {
		t.Fatal(err)
	}
	if state.Nations[0].NativeEconomy.Readiness.Material.Cost != 0 {
		t.Fatal("Unit::SetIsProfessional wrapper skipped actual prior-cost Unsupport")
	}
	if err := SetNativeUnitProfessional(context.Background(), &state, "unit"); err != nil {
		t.Fatal(err)
	}
	if state.Nations[0].NativeEconomy.Readiness.Material.Cost != 0 {
		t.Fatal("professional no-op debited twice")
	}
}
