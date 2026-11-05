package visibility

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func retainedOrderObservationFixture(t testing.TB, dense bool) engine.State {
	t.Helper()
	s := requestWorkWorld()
	runtime := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 100, Health: 10}, Units: []rules.RuntimeUnitDefinition{{ID: "walker", Domain: engine.DomainLand, Movement: 100, Health: 10}}, Production: []rules.RuntimeProduction{{ID: "walker", Kind: engine.ProductionUnit}}, Movement: rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainLand}}}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules = engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}
	spent := false
	radius := 2
	if dense {
		radius = 200
	}
	s.Units = []engine.Unit{{ID: "walker", TypeID: "walker", OwnerID: "a", TileID: "0,0", Domain: engine.DomainLand, Movement: 0, MaxMovement: 100, FirstMove: &spent, Health: 10, MaxHealth: 10, VisibilityRange: radius}}
	canonical, e := engine.CanonicalStateJSON(s)
	if e != nil {
		t.Fatal(e)
	}
	s, e = engine.DecodeCanonicalStateJSON(canonical)
	if e != nil {
		t.Fatal(e)
	}
	s, err = Update(s)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func applyRetainedOrderObservation(t testing.TB, before engine.State, kind string) engine.State {
	t.Helper()
	payload := []byte(`{"unit_id":"walker","target_x":4,"target_y":0}`)
	if kind == engine.CommandCancelMovementOrder {
		payload = []byte(`{"unit_id":"walker"}`)
	}
	next, _, _, err := engine.Apply(before, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: kind, ActorPlayerID: "a", Type: kind, Payload: payload}, before.Rules, engine.Sources{Clock: topologyClock{}, IDs: &topologyIDs{}, RNG: topologyRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	return next
}
func BenchmarkRetainedOrderObservation9800(b *testing.B) {
	for _, dense := range []bool{false, true} {
		name := map[bool]string{false: "sparse", true: "dense"}[dense]
		before := retainedOrderObservationFixture(b, dense)
		after := applyRetainedOrderObservation(b, before, engine.CommandSetMovementOrder)
		for _, scoped := range []bool{false, true} {
			label := map[bool]string{false: "full", true: "scoped"}[scoped]
			b.Run(name+"/"+label, func(b *testing.B) {
				b.ReportAllocs()
				for n := 0; n < b.N; n++ {
					var err error
					if scoped {
						_, err = UpdateAfterCommand(before, after, engine.CommandSetMovementOrder)
					} else {
						_, err = Update(after)
					}
					if err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// CPU request pipeline includes the required pre-fog boundary, real ordinary
// command, full fresh owner projection and canonical snapshot bytes. Not SQL,
// networking, native source/CAS, full AI turn or terminal-game acceptance.
func BenchmarkRetainedOrderRequest9800(b *testing.B) {
	seed := retainedOrderObservationFixture(b, false)
	for _, scoped := range []bool{false, true} {
		name := map[bool]string{false: "full", true: "scoped"}[scoped]
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				before, err := Update(seed)
				if err != nil {
					b.Fatal(err)
				}
				after := applyRetainedOrderObservation(b, before, engine.CommandSetMovementOrder)
				if scoped {
					after, err = UpdateAfterCommand(before, after, engine.CommandSetMovementOrder)
				} else {
					after, err = Update(after)
				}
				if err != nil {
					b.Fatal(err)
				}
				if _, err = Project(after, "a"); err != nil {
					b.Fatal(err)
				}
				if _, err = engine.CanonicalStateJSON(after); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
func TestRetainedOrderObservationBoundaryAvoidsWholeFogRebuild(t *testing.T) {
	before := retainedOrderObservationFixture(t, false)
	after := applyRetainedOrderObservation(t, before, engine.CommandSetMovementOrder)
	if len(after.MovementOrders) != 1 || !reflect.DeepEqual(before.Units, after.Units) {
		t.Fatal("fixture did not retain an exhausted ordinary order without physical changes")
	}
	want, err := Update(after)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UpdateAfterCommand(before, after, engine.CommandSetMovementOrder)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("retained intent changed full observation result", err)
	}
	full := testing.AllocsPerRun(3, func() {
		if _, err := Update(after); err != nil {
			panic(err)
		}
	})
	narrow := testing.AllocsPerRun(3, func() {
		if _, err := UpdateAfterCommand(before, after, engine.CommandSetMovementOrder); err != nil {
			panic(err)
		}
	})
	t.Logf("order boundary full=%.0f narrowed=%.0f allocations", full, narrow)
	if narrow >= full/2 {
		t.Fatal("retained intent still rebuilds unrelated world fog")
	}
}
func TestRetainedOrderObservationStillRejectsInvalidIntentAndChangedWorld(t *testing.T) {
	before := retainedOrderObservationFixture(t, false)
	seed := applyRetainedOrderObservation(t, before, engine.CommandSetMovementOrder)
	for name, change := range map[string]func(*engine.State){"position": func(s *engine.State) { s.Units[0].TileID = "1,0" }, "visibility": func(s *engine.State) { s.Units[0].VisibilityRange++ }, "phase": func(s *engine.State) { s.Phase.Turn++ }, "city": func(s *engine.State) { s.Cities[0].Name = "changed" }, "terrain": func(s *engine.State) { s.Tiles[0].Terrain = engine.TerrainForest }} {
		t.Run(name, func(t *testing.T) {
			raw, _ := engine.CanonicalStateJSON(seed)
			after, err := engine.DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			change(&after)
			if unchangedLocalObservationInputs(before, after, engine.CommandSetMovementOrder) {
				t.Fatal("retained intent label hid actual observation dependency")
			}
			want, we := Update(after)
			got, ge := UpdateAfterCommand(before, after, engine.CommandSetMovementOrder)
			if (we == nil) != (ge == nil) || we != nil && we.Error() != ge.Error() || we == nil && !reflect.DeepEqual(want, got) {
				t.Fatal("world-change fallback differs", we, ge)
			}
		})
	}
	bad := seed
	bad.MovementOrders = append([]engine.MovementOrder(nil), seed.MovementOrders...)
	bad.MovementOrders[0].UnitID = "missing-unit"
	_, we := Update(bad)
	_, ge := UpdateAfterCommand(before, bad, engine.CommandSetMovementOrder)
	if we == nil || ge == nil || we.Error() != ge.Error() {
		t.Fatal("invalid order admission bypassed", we, ge)
	}
}
func TestRetainedOrderObservationLeavesHiddenMemoryStaleAndInputsOwned(t *testing.T) {
	seed := retainedOrderObservationFixture(t, false)
	old := seed.Fog[0]
	for _, row := range seed.Fog {
		if row.PlayerID == "a" {
			old = row
			break
		}
	}
	old.TileID = "90,90"
	old.Terrain = engine.TerrainForest
	old.CityName = "old hidden city"
	seed.Fog = append(seed.Fog, old)
	before, err := Update(seed)
	if err != nil {
		t.Fatal(err)
	}
	beforeRaw, _ := engine.CanonicalStateJSON(before)
	after := applyRetainedOrderObservation(t, before, engine.CommandSetMovementOrder)
	afterRaw, _ := engine.CanonicalStateJSON(after)
	want, err := Update(after)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UpdateAfterCommand(before, after, engine.CommandSetMovementOrder)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("hidden memory full-update oracle changed", err)
	}
	found := false
	for _, row := range got.Fog {
		if row.PlayerID == "a" && row.TileID == "90,90" {
			found = true
			if row.Terrain != engine.TerrainForest || row.CityName != "old hidden city" {
				t.Fatal("future intent refreshed hidden present facts")
			}
		}
	}
	if !found {
		t.Fatal("stale row disappeared")
	}
	unchangedBefore, _ := engine.CanonicalStateJSON(before)
	unchangedAfter, _ := engine.CanonicalStateJSON(after)
	if string(beforeRaw) != string(unchangedBefore) || string(afterRaw) != string(unchangedAfter) {
		t.Fatal("observation reuse mutated caller snapshots")
	}
}
func TestRetainedOrderObservationSetCancelFullProjectionAndRestart(t *testing.T) {
	for _, dense := range []bool{false, true} {
		t.Run(map[bool]string{false: "sparse", true: "dense"}[dense], func(t *testing.T) {
			state := retainedOrderObservationFixture(t, dense)
			for _, kind := range []string{engine.CommandSetMovementOrder, engine.CommandCancelMovementOrder} {
				before := state
				after := applyRetainedOrderObservation(t, before, kind)
				want, err := Update(after)
				if err != nil {
					t.Fatal(err)
				}
				got, err := UpdateAfterCommand(before, after, kind)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatal("complete observation mismatch", kind, err)
				}
				for _, viewer := range []string{"a", "b", "c", "d"} {
					actual, e := Project(got, viewer)
					expected, we := Project(want, viewer)
					if e != nil || we != nil || !reflect.DeepEqual(actual, expected) {
						t.Fatal("full fresh perspective changed", viewer, e, we)
					}
				}
				raw, e := engine.CanonicalStateJSON(got)
				if e != nil {
					t.Fatal(e)
				}
				state, e = engine.DecodeCanonicalStateJSON(raw)
				if e != nil {
					t.Fatal(e)
				}
				p, e := Project(state, "a")
				if e != nil || len(p.MovementOrders) != len(state.MovementOrders) {
					t.Fatal("fresh projection lost order intent", e)
				}
				var roundtrip any
				if e = json.Unmarshal(raw, &roundtrip); e != nil {
					t.Fatal(e)
				}
			}
		})
	}
}
