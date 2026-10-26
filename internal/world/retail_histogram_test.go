package world

import (
	"reflect"
	"testing"
)

func TestRetailHeightThresholdsPreserveSourceIntegerArithmetic(t *testing.T) {
	values := make([]int, 10000)
	for i := range values {
		values[i] = i%256 - 128
	}
	water, hill, mountain := retailHeightLevels(values, 37)
	// Direct translation of wldgen.cpp's count tests, including >= for water
	// and > for mountain/hill, and the mountain bin being counted again for hills.
	var hist [256]int
	for _, v := range values {
		hist[v+128]++
	}
	expectedWater, count := -128, 0
	for h := -128; h < 128; h++ {
		count += hist[h+128]
		if count >= len(values)*63/100 {
			expectedWater = h
			break
		}
	}
	expectedMountain, h, count := 100, 127, 0
	for ; h > expectedWater; h-- {
		count += hist[h+128]
		if count > (len(values)*37)*7/10000 {
			expectedMountain = h
			break
		}
	}
	expectedHill := 80
	for ; h > expectedWater; h-- {
		count += hist[h+128]
		if count > (len(values)*37)*20/10000 {
			expectedHill = h
			break
		}
	}
	if water != expectedWater || mountain != expectedMountain || hill != expectedHill {
		t.Fatalf("levels=%d,%d,%d want %d,%d,%d", water, hill, mountain, expectedWater, expectedHill, expectedMountain)
	}
}

func TestRetailGoodsControlDoesNotReseedTerrainSpawnsOrRuins(t *testing.T) {
	input := retailSettingsInput()
	input.HostParams.RulesJSON = `["map-trade-goods:0"]`
	sparse, _, err := GenerateWorld(input)
	if err != nil {
		t.Fatal(err)
	}
	input.HostParams.RulesJSON = `["map-trade-goods:10"]`
	dense, _, err := GenerateWorld(input)
	if err != nil {
		t.Fatal(err)
	}
	a, b := 0, 0
	for i := range sparse.Tiles {
		if sparse.Tiles[i].GoodID != "" {
			a++
		}
		if dense.Tiles[i].GoodID != "" {
			b++
		}
		sparse.Tiles[i].GoodID = ""
		dense.Tiles[i].GoodID = ""
	}
	if b <= a {
		t.Fatalf("goods counts sparse=%d dense=%d", a, b)
	}
	if !reflect.DeepEqual(sparse.Tiles, dense.Tiles) || !reflect.DeepEqual(sparse.Spawns, dense.Spawns) {
		t.Fatal("trade goods slider changed unrelated world stages")
	}
	for _, tc := range []struct{ rich, a, b int }{{2, 0, 0}, {3, 8, 4}, {20, 8, 4}, {21, 7, 3}, {35, 7, 3}, {36, 6, 3}, {45, 6, 3}, {46, 5, 2}, {65, 5, 2}, {66, 4, 2}, {80, 4, 2}, {81, 3, 2}, {90, 3, 2}, {91, 2, 1}} {
		a, b := retailGoodsSpacing(tc.rich)
		if a != tc.a || b != tc.b {
			t.Fatalf("richness %d spacing=%d,%d", tc.rich, a, b)
		}
	}
}
