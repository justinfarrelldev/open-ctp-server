package engine

import (
	"fmt"
	"testing"
)

func BenchmarkCityNuclearProtectionPreparedLookup(b *testing.B) {
	for _, size := range []int{100, 2000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			state := fixtureState()
			for i := 0; i < size; i++ {
				state.Cities = append(state.Cities, City{ID: fmt.Sprint(i), OwnerID: "player-a"})
			}
			inspector, err := NewInspector(state)
			if err != nil {
				b.Fatal(err)
			}
			id := fmt.Sprint(size - 1)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if inspector.CityNuclearProtection(id, "player-a") == nil {
					b.Fatal("missing own city")
				}
			}
		})
	}
}

func TestCityNuclearProtectionFactIsOwnedAndSourceEffectiveBuildingAware(t *testing.T) {
	// Source CityData::SafeFromNukes -> buildingutil_GetProtectFromNukes over
	// effective buildings. Inspector facts are owner-only, not foreign intelligence.
	state := fixtureState()
	state.Nations = []Nation{{ID: "nation-a"}, {ID: "nation-b"}}
	state.Tiles = []Tile{{ID: "own-tile", X: 0, Terrain: TerrainPlains, Open: true}, {ID: "foreign-tile", X: 1, Terrain: TerrainPlains, Open: true}}
	state.Cities = []City{{ID: "own", OwnerID: "player-a", TileID: "own-tile", Population: 1, Buildings: []Building{{ID: "shield", ObsoletedBy: "ADVANCE_OLD", Effects: []Effect{{ID: "own-defense", Kind: EffectProtectFromNukes}}}}}, {ID: "foreign", OwnerID: "player-b", TileID: "foreign-tile", Population: 1, Buildings: []Building{{ID: "foreign-shield", Effects: []Effect{{ID: "foreign-defense", Kind: EffectProtectFromNukes}}}}}}
	if err := ValidateState(state); err != nil {
		t.Fatal(err)
	}
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if safe := inspector.CityNuclearProtection("own", "player-a"); safe == nil || !*safe {
		t.Fatal("owned effective building defense omitted")
	}
	if safe := inspector.CityNuclearProtection("foreign", "player-a"); safe != nil {
		t.Fatal("foreign private building defense exposed")
	}
	if safe := inspector.CityNuclearProtection("missing", "player-a"); safe != nil {
		t.Fatal("missing city protection fabricated")
	}
	state.Nations[0].Advances = []string{"ADVANCE_OLD"}
	inspector, err = NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if safe := inspector.CityNuclearProtection("own", "player-a"); safe == nil || *safe {
		t.Fatal("obsolete defense retained")
	}
}
