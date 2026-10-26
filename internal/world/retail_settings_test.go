package world

import (
	"encoding/json"
	"testing"
)

func TestRetailMapSliderMappingMatchesCustomMapScreen(t *testing.T) {
	for v := 0; v <= 10; v++ {
		settings, err := ParseRetailMapSettings([]string{fmtOption("map-wet-dry", v), fmtOption("map-warm-cold", v), fmtOption("map-ocean-land", v), fmtOption("map-island-continent", v), fmtOption("map-homogeneous-diverse", v), fmtOption("map-trade-goods", v)})
		if err != nil {
			t.Fatal(err)
		}
		p := settings.Parameters()
		if p.Forest != (15*v+40*(10-v))/10 || p.Desert != 5*v/10 || p.Grass != 30 || p.Plains != (50*v+20*(10-v))/10 {
			t.Fatalf("wet/dry %d = %+v", v, p)
		}
		if p.White != (30*v+5*(10-v))/10 || p.Brown != (5*v+30*(10-v))/10 || p.TemperatureRange != (120*v+75*(10-v))/10 {
			t.Fatalf("warm/cold %d = %+v", v, p)
		}
		if p.LandPercent != 10+9*v || p.Richness != 25+5*v {
			t.Fatalf("land/goods %d = %+v", v, p)
		}
	}
	for _, bad := range [][]string{{"map-warm-cold:11"}, {"map-trade-goods:-1"}, {"map-ocean-land:1.5"}, {"map-wet-dry:1", "map-wet-dry:2"}, {"map-typo:5"}} {
		if _, err := ParseRetailMapSettings(bad); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
}

func fmtOption(key string, v int) string { b, _ := json.Marshal(v); return key + ":" + string(b) }

func TestRetailMapDimensionsAndControlsAreVersioned(t *testing.T) {
	for size, want := range map[string][2]int{"duel": {20, 40}, "small": {26, 52}, "medium": {48, 96}, "large": {64, 128}, "huge": {70, 140}} {
		input := retailSettingsInput()
		input.HostParams.MapSize = size
		snapshot, _, err := GenerateWorld(input)
		if err != nil {
			t.Fatalf("%s: %v", size, err)
		}
		maxX, maxY := 0, 0
		for _, tile := range snapshot.Tiles {
			maxX = max(maxX, tile.X+1)
			maxY = max(maxY, tile.Y+1)
		}
		if maxX != want[0] || maxY != want[1] {
			t.Fatalf("%s dimensions=%dx%d", size, maxX, maxY)
		}
	}
	input := retailSettingsInput()
	input.HostParams.RulesJSON = `["map-ocean-land:0"]`
	a, _, err := GenerateWorld(input)
	if err != nil {
		t.Fatal(err)
	}
	input.HostParams.RulesJSON = `["map-ocean-land:10"]`
	b, _, err := GenerateWorld(input)
	if err != nil {
		t.Fatal(err)
	}
	count := func(tiles []WorldTile) int {
		n := 0
		for _, tile := range tiles {
			if isLandTerrain(tile.Terrain) {
				n++
			}
		}
		return n
	}
	if count(a.Tiles)*3 >= count(b.Tiles) {
		t.Fatal("ocean/land does not control terrain coverage")
	}
	again, _, err := GenerateWorld(input)
	if err != nil {
		t.Fatal(err)
	}
	first, _ := json.Marshal(b)
	second, _ := json.Marshal(again)
	if string(first) != string(second) {
		t.Fatal("retail settings generation is not deterministic")
	}
}

func retailSettingsInput() GenerationInput {
	seed := int64(777)
	wet := 50
	return GenerationInput{GameID: 1, GeneratorVersion: RetailSettingsGeneratorVersion, PlayerOrder: []int64{1, 2}, HostParams: GenerationHostParams{Style: "sequential", RulesJSON: "[]", ExclusionsJSON: "{}", StartingSettlers: 1, StartingGold: 100, Seed: &seed, Wetness: &wet, MapSize: "small", Climate: "temperate", MapShape: "earth"}}
}
