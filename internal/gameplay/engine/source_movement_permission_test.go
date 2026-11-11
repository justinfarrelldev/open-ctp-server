package engine

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func sourceBoatMovementFixture(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	s := fixtureState()
	s.Cities = nil
	s.Armies = nil
	s.Units = []Unit{{ID: "coracle", OwnerID: "player-a", Health: 10, MaxHealth: 10}}
	s.Units[0].ArmyID = ""
	s.Units[0].TypeID = "CORACLE"
	s.Units[0].Domain = DomainSea
	s.Units[0].TileID = "a"
	s.Units[0].Movement = 1000
	s.Units[0].MaxMovement = 1000
	s.Tiles = []Tile{{ID: "a", X: 0, Terrain: "shallow"}, {ID: "b", X: 1, Terrain: "deep"}}
	r := &rules.RuntimeRules{Movement: rules.RuntimeMovement{Configured: true, OpenAccess: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: "shallow", Cost: 100, Domains: []string{DomainSea}}, {ID: "deep", Cost: 100, Domains: []string{DomainSea}}}}, NativeConnectivity: &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion, Terrains: []rules.NativeConnectivityTerrain{{ID: "shallow", Movement: rules.NativeMoveShallowWater}, {ID: "deep", Movement: rules.NativeMoveSea}}}, Units: []rules.RuntimeUnitDefinition{{ID: "CORACLE", Domain: DomainSea, Movement: 1000, Mobility: &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveShallowWater}}}}
	sort.Slice(r.Movement.Terrains, func(i, j int) bool { return r.Movement.Terrains[i].ID < r.Movement.Terrains[j].ID })
	return s, r
}
func TestSourceBoatOrdinaryPositiveMasksAndCityExceptions(t *testing.T) {
	for _, kind := range []string{"shallow", "longship", "own-city", "wonder", "destroyed", "obsolete", "foreign-wonder", "missing-mask"} {
		t.Run(kind, func(t *testing.T) {
			s, r := sourceBoatMovementFixture(t)
			want := true
			switch kind {
			case "shallow":
				s.Tiles[1].Terrain = "shallow"
			case "longship":
				r.Units[0].Mobility.Movement = rules.NativeMoveSea | rules.NativeMoveShallowWater
			case "own-city":
				s.Cities = []City{{ID: "harbor", OwnerID: "player-a", TileID: "b"}}
			case "wonder", "destroyed", "obsolete", "foreign-wonder":
				s.Nations = []Nation{{ID: "nation-a"}, {ID: "nation-b"}}
				s.Wonders = []Wonder{{ID: "boats", OwnerID: "player-a"}}
				r.Production = []rules.RuntimeProduction{{ID: "boats", Kind: ProductionWonder, ObsoleteBy: []string{"obsolete"}, Effects: []rules.RuntimeStarterEffect{{Kind: "all_boats_deep_water"}}}}
				if kind == "destroyed" {
					s.Wonders[0].Destroyed = true
					want = false
				}
				if kind == "obsolete" {
					s.Nations[0].Advances = []string{"obsolete"}
					want = false
				}
				if kind == "foreign-wonder" {
					s.Wonders[0].OwnerID = "player-b"
					want = false
				}
			case "missing-mask":
				r.Units[0].Mobility = nil
				want = false
			}
			allowed := canEnterMovementTile(s, r, "player-a", []*Unit{&s.Units[0]}, []string{DomainSea}, s.Tiles[1])
			if allowed != want {
				t.Fatal("mask/city/active-owner wonder permission wrong", kind, allowed, want)
			}
			if err := moveUnit(&s, "player-a", moveUnitPayload{UnitID: s.Units[0].ID, Path: []string{"b"}}, r); (err == nil) != want {
				t.Fatal("actual ordinary movement disagreed with permission", kind, err)
			}
		})
	}
}

func TestCoracleDeepWaterWonderObsolescenceUsesAllExistingPlayers(t *testing.T) {
	for _, native := range []bool{false, true} {
		profile := "legacy"
		if native {
			profile = "native"
		}
		for _, lifecycle := range []string{PlayerActive, PlayerLeft} {
			t.Run(profile+"/"+lifecycle, func(t *testing.T) {
				s, r := sourceBoatMovementFixture(t)
				s.Players[1].Lifecycle = lifecycle
				s.Nations = []Nation{{ID: "nation-a"}, {ID: "nation-b", Advances: []string{"obsolete"}}}
				s.Wonders = []Wonder{{ID: "boats", OwnerID: "player-a"}}
				r.Production = []rules.RuntimeProduction{{ID: "boats", Kind: ProductionWonder, ObsoleteBy: []string{"obsolete"}, Effects: []rules.RuntimeStarterEffect{{Kind: "all_boats_deep_water"}}}}
				if native {
					r.NativeEconomy = &rules.RuntimeNativeEconomy{Wonders: []rules.NativeEconomyAsset{{ID: "boats", ObsoleteBy: []string{"obsolete"}, RawFields: []byte(`[{"key":"AllBoatsDeepWater"}]`)}}}
				}
				allowed, err := sourceAllBoatsDeepWater(s, r, "player-a")
				if err != nil || allowed {
					t.Fatal("foreign advance failed to obsolete owner's deep-water wonder", allowed, err)
				}
				if canEnterMovementTile(s, r, "player-a", []*Unit{&s.Units[0]}, []string{DomainSea}, s.Tiles[1]) {
					t.Fatal("Coracle entered deep ocean through globally obsolete wonder")
				}
				s.Nations[1].Advances = []string{"unrelated"}
				if allowed, err := sourceAllBoatsDeepWater(s, r, "player-a"); err != nil || !allowed {
					t.Fatal("unrelated foreign technology disabled active wonder", allowed, err)
				}
				s.Nations = s.Nations[:1]
				if allowed, err := sourceAllBoatsDeepWater(s, r, "player-a"); err == nil || allowed {
					t.Fatal("missing actual foreign history became known nonobsolete", allowed, err)
				}
			})
		}
	}
}

func TestImportedCoracleAndLongshipShareOrdinaryAndRetainedPermissions(t *testing.T) {
	// Import the actual movement records directly; Coracle acceptance must not
	// depend on the unrelated combat-profile fixture or its probability flags.
	directory := filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "gamedata")
	if installation := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION"); installation != "" {
		directory = filepath.Join(installation, "ctp2_data", "default", "gamedata")
	}
	db, err := rules.LoadRetailRulesFromDirectory(directory)
	if err != nil {
		t.Fatal(err)
	}
	projected := rules.ProjectRetailRuntime(db)
	raw, hash, err := rules.CanonicalRuntimeDefinitions(projected)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := rules.CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	runtime := &compiled
	pin := RulesPin{Version: projected.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	terrains := map[rules.NativeMovementMask]string{}
	for _, terrain := range runtime.NativeConnectivity.Terrains {
		if terrain.Movement&rules.NativeMoveSea != 0 && terrain.Movement&rules.NativeMoveShallowWater == 0 {
			terrains[rules.NativeMoveSea] = terrain.ID
		}
		if terrain.Movement&rules.NativeMoveShallowWater != 0 {
			terrains[rules.NativeMoveShallowWater] = terrain.ID
		}
	}
	if terrains[rules.NativeMoveSea] == "" || terrains[rules.NativeMoveShallowWater] == "" {
		t.Fatal("installed source water masks absent")
	}
	for _, kind := range []string{"UNIT_CATAMARAN", "UNIT_LONGSHIP"} {
		t.Run(kind, func(t *testing.T) {
			definition, known := runtime.Unit(kind)
			if !known || definition.Mobility == nil {
				t.Fatal("installed boat missing", kind)
			}
			capacity := 1
			if kind == "UNIT_LONGSHIP" {
				capacity = 2
			}
			if definition.TransportCapacity != capacity {
				t.Fatal("stock carrier capacities collapsed", kind, definition.TransportCapacity)
			}
			s := combatState()
			s.Rules = pin
			s.Cities = nil
			s.Armies = nil
			s.Units = s.Units[:1]
			u := &s.Units[0]
			u.ID = "boat"
			u.ArmyID = ""
			u.TypeID = kind
			u.Domain = DomainSea
			u.TileID = "a"
			u.Movement = definition.Movement
			u.MaxMovement = definition.Movement
			u.VisibilityRange = 5
			u.Fortified = false
			u.Effects = nil
			s.Tiles = []Tile{{ID: "a", X: 0, Terrain: terrains[rules.NativeMoveShallowWater]}, {ID: "b", X: 1, Terrain: terrains[rules.NativeMoveSea]}}
			canDeep := kind == "UNIT_LONGSHIP"
			command := fixtureCommand()
			command.Type = CommandMoveUnit
			command.Payload = []byte(`{"unit_id":"boat","path":["b"]}`)
			next, _, _, err := Apply(s, command, s.Rules, fixtureSources())
			if (err == nil) != canDeep {
				t.Fatal("actual imported ordinary permission differs", kind, err)
			}
			if canDeep && next.Units[0].TileID != "b" {
				t.Fatal("admitted Longship did not move")
			}
			order := MovementOrder{CommandID: "journey", PlayerID: "player-a", UnitID: "boat", UnitIDs: []string{"boat"}, TileID: "a", TargetX: 1, TargetY: 0}
			if _, ok := nextMovementStep(s, order, runtime); ok != canDeep {
				t.Fatal("prepared route admitted different source permission", kind, ok)
			}
			s.MovementOrders = []MovementOrder{order}
			raw, err := CanonicalStateJSON(s)
			if err != nil {
				t.Fatal(err)
			}
			restored, err := DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			advanceMovementOrders(&s, runtime)
			advanceMovementOrders(&restored, runtime)
			if (s.Units[0].TileID == "b") != canDeep || canonicalStateHashForTest(t, s) != canonicalStateHashForTest(t, restored) {
				t.Fatal("retained/restarted journey differs from source permission", kind, s.Units[0].TileID)
			}
		})
	}
}

func TestCoracleOrdinaryMovementRejectsDeepSeaDespiteSeaDomain(t *testing.T) {
	s, r := sourceBoatMovementFixture(t)
	if canEnterMovementTile(s, r, "player-a", []*Unit{&s.Units[0]}, []string{DomainSea}, s.Tiles[1]) {
		t.Fatal("shallow-only Coracle borrowed collapsed Sea domain for deep ocean")
	}
	if err := moveUnit(&s, "player-a", moveUnitPayload{UnitID: s.Units[0].ID, Path: []string{"b"}}, r); err == nil {
		t.Fatal("shallow-only Coracle executed illegal deep-ocean move")
	}
}
