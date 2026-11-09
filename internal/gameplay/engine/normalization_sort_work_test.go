package engine

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"reflect"
	"testing"
)

// Deliberately normalization-only, not a claim that this zero-owner world is an
// admitted game. Source/actor/work/history validation is outside this operation.
func singletonNormalizationLists() State {
	return State{AIControl: &AIControlState{Players: []AIPlayerWork{{}}}, Overlays: make([]TileOverlay, 1), Tiles: make([]Tile, 1), Units: make([]Unit, 1), Cities: make([]City, 1), Armies: make([]Army, 1), MovementOrders: make([]MovementOrder, 1), Nations: []Nation{{CityReports: make([]CityReport, 1)}}, Wonders: make([]Wonder, 1), Diplomacy: make([]DiplomaticRelation, 1), TradeRoutes: make([]TradeRoute, 1), Proposals: make([]DiplomaticProposal, 1), Players: make([]Player, 1), Fog: make([]FogObservation, 1), RNG: make([]RNGDomainState, 1), Deadlines: make([]Deadline, 1), Policy: TurnPolicyState{Queue: make([]TurnPolicyCommand, 1), Wars: make([]TurnPolicyWar, 1)}}
}
func TestNormalizationSingletonCollectionsDoNotPrepareReflectiveSorts(t *testing.T) {
	state := singletonNormalizationLists()
	if err := normalizeState(&state); err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(100, func() {
		if err := normalizeState(&state); err != nil {
			panic(err)
		}
	})
	if allocs != 0 {
		t.Fatalf("singleton-only sort normalization prepared redundant reflective work: %v allocations, want0", allocs)
	}
}
func variedNormalizationState(seed int64) State {
	r := rand.New(rand.NewSource(seed))
	s := singletonNormalizationLists()
	populate := func(v reflect.Value) {
		for n := 0; n < v.Len(); n++ {
			row := v.Index(n)
			for f := 0; f < row.NumField(); f++ {
				field := row.Field(f)
				if field.Kind() == reflect.String {
					field.SetString(fmt.Sprintf("%02d", r.Intn(7)))
				}
			}
		}
	}
	value := reflect.ValueOf(&s).Elem()
	for _, name := range []string{"Overlays", "Tiles", "Units", "Cities", "Armies", "MovementOrders", "Nations", "Wonders", "Diplomacy", "TradeRoutes", "Proposals", "Players", "Fog", "RNG", "Deadlines"} {
		v := value.FieldByName(name)
		if r.Intn(5) == 0 {
			v.SetZero()
			continue
		}
		v.Set(reflect.MakeSlice(v.Type(), r.Intn(35), r.Intn(1)+35))
		populate(v)
	}
	for _, v := range []reflect.Value{reflect.ValueOf(&s.AIControl.Players).Elem(), reflect.ValueOf(&s.Policy.Queue).Elem(), reflect.ValueOf(&s.Policy.Wars).Elem()} {
		v.Set(reflect.MakeSlice(v.Type(), r.Intn(35), 35))
		populate(v)
	}
	for n := range s.Nations {
		s.Nations[n].CityReports = []CityReport{{CityID: "z", Effects: []Effect{{ID: "b"}, {ID: "a"}}}, {CityID: "a", Buildings: []string{"z", "a"}}}
	}
	for n := range s.Armies {
		s.Armies[n].UnitIDs = []string{"z", "a"}
		if n%2 == 0 {
			s.Armies[n].MemberOrderVersion = "source-order"
		}
	}
	for n := range s.Units {
		s.Units[n].Effects = []Effect{{ID: "b"}, {ID: "a"}, {ID: "b", Value: 2}}
		s.Units[n].CargoDomains = []string{"z", "a"}
	}
	s.Policy.EarlyEnds = []string{"z", "a"}
	s.Policy.Components = [][]string{{"z", "a"}, {"b"}}
	return s
}
func compareNormalizationSorts(t *testing.T, got, want State) {
	t.Helper()
	a, b := normalizeState(&got), normalizeStateBeforeTrivialSortGuards(&want)
	if fmt.Sprint(a) != fmt.Sprint(b) || !reflect.DeepEqual(got, want) {
		t.Fatal("normalization changed state/error", a, b)
	}
	x, e1 := json.Marshal(got)
	y, e2 := json.Marshal(want)
	if fmt.Sprint(e1) != fmt.Sprint(e2) || string(x) != string(y) {
		t.Fatal("normalization changed canonical representation", e1, e2)
	}
}
func FuzzNormalizationSortGuardsMatchOriginal(f *testing.F) {
	f.Add(int64(0))
	f.Add(int64(53))
	f.Fuzz(func(t *testing.T, seed int64) {
		compareNormalizationSorts(t, variedNormalizationState(seed), variedNormalizationState(seed))
	})
}
func shapedNormalizationLists(dense bool) State {
	s := singletonNormalizationLists()
	s.Tiles = make([]Tile, 9800)
	for n := range s.Tiles {
		s.Tiles[n] = Tile{ID: fmt.Sprintf("%05d", 9800-n), X: n % 100, Y: n / 100, Terrain: TerrainPlains}
	}
	if dense {
		s.Units = make([]Unit, 512)
		s.Cities = make([]City, 128)
		for n := range s.Units {
			s.Units[n] = Unit{ID: fmt.Sprintf("%04d", 512-n), Effects: []Effect{{ID: "b"}, {ID: "a"}}}
		}
		for n := range s.Cities {
			s.Cities[n] = City{ID: fmt.Sprintf("%03d", 128-n), Buildings: []Building{{ID: "b", Effects: []Effect{{ID: "z"}, {ID: "a"}}}}}
		}
	}
	return s
}
func TestNormalizationSparseDense9800FourModeRepresentationsUnchanged(t *testing.T) {
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		for _, dense := range []bool{false, true} {
			t.Run(fmt.Sprint(mode, "-dense-", dense), func(t *testing.T) {
				a, b := shapedNormalizationLists(dense), shapedNormalizationLists(dense)
				a.Phase.Mode = mode
				b.Phase.Mode = mode
				compareNormalizationSorts(t, a, b)
			})
		}
	}
	for _, raw := range []string{`{"native_controller":null}`, `{"native_controller":{}}`} {
		a, b := singletonNormalizationLists(), singletonNormalizationLists()
		a.Rules.Definitions = json.RawMessage(raw)
		b.Rules.Definitions = json.RawMessage(raw)
		compareNormalizationSorts(t, a, b)
	}
}
func BenchmarkNormalizationSortShapes(b *testing.B) {
	for _, dense := range []bool{false, true} {
		for _, old := range []bool{true, false} {
			b.Run(fmt.Sprint("dense-", dense, "-original-", old), func(b *testing.B) {
				s := shapedNormalizationLists(dense)
				if err := normalizeState(&s); err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				b.ResetTimer()
				for n := 0; n < b.N; n++ {
					var err error
					if old {
						err = normalizeStateBeforeTrivialSortGuards(&s)
					} else {
						err = normalizeState(&s)
					}
					if err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func TestNormalizationTrivialSortGuardsMatchFrozenOriginal(t *testing.T) {
	for seed := int64(0); seed < 350; seed++ {
		got, want := variedNormalizationState(seed), variedNormalizationState(seed)
		a, b := normalizeState(&got), normalizeStateBeforeTrivialSortGuards(&want)
		if fmt.Sprint(a) != fmt.Sprint(b) || !reflect.DeepEqual(got, want) {
			t.Fatal("normalization changed ordering/omission/source arrays", seed, a, b)
		}
		x, e1 := json.Marshal(got)
		y, e2 := json.Marshal(want)
		if fmt.Sprint(e1) != fmt.Sprint(e2) || string(x) != string(y) {
			t.Fatal("canonical JSON/error changed", seed, e1, e2)
		}
	}
}
func BenchmarkNormalizationSingletonSortPreparation(b *testing.B) {
	for _, old := range []bool{true, false} {
		name := "current"
		if old {
			name = "frozen-original"
		}
		b.Run(name, func(b *testing.B) {
			s := singletonNormalizationLists()
			b.ReportAllocs()
			b.ResetTimer()
			for n := 0; n < b.N; n++ {
				var err error
				if old {
					err = normalizeStateBeforeTrivialSortGuards(&s)
				} else {
					err = normalizeState(&s)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
