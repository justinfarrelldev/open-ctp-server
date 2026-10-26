package world

import "testing"

func TestRetailCoastalBandsAndMoistureWaterResources(t *testing.T) {
	profile := mapProfile{width: 12, height: 12, explicitTopology: true}
	tiles := make([]WorldTile, 144)
	for i := range tiles {
		tiles[i] = WorldTile{X: i % 12, Y: i / 12, Terrain: "water_kelp"}
	}
	tiles[6*12+6].Terrain = "plains"
	retailCoasts(tiles, profile, func(n int) int { return 0 })
	for distance, want := range map[int]string{1: "water_beach", 2: "water_kelp", 3: "shelf", 4: "ocean"} {
		if got := tiles[6*12+6+distance].Terrain; got != want {
			t.Fatalf("coast distance %d=%s want %s", distance, got, want)
		}
	}
	for _, terrain := range []string{"water_beach", "water_shallow", "water_kelp", "water_reef"} {
		if isLandTerrain(terrain) {
			t.Fatalf("water classified as spawn land: %s", terrain)
		}
	}
}
