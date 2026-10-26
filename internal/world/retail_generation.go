package world

import "github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"

// Retail setup ports the original geometric/crater/plasma2 scalar algorithms,
// histogram thresholds and latitude transforms. RNG streams are server-owned;
// this does not promise binary seed compatibility with the Windows executable.
// A new version leaves old saves intact.
func generateRetailTiles(input GenerationInput, profile mapProfile, rng SplitMix64RNG, native *ctp2rng.State) ([]WorldTile, [][]int, SplitMix64RNG) {
	settings, _ := retailSettingsForInput(input)
	p := settings.Parameters()
	area := profile.width * profile.height
	// C3Rand copies g_rand once; all plugin passes then share that copy.
	plugin := *native
	rolls := func(domain string) func(int) int {
		if domain == "coastal-cleanup" {
			return native.Next
		}
		return plugin.Next
	}
	preset, _ := retailGeometricSettings(profile.width, profile.height, settings.IslandContinent)
	elevation := retailGeometric(profile.width, profile.height, preset, rolls("elevation"))
	retailCraters(elevation, profile.width, profile.height, rolls("craters"))
	moisture := retailPlasma2(profile.width, profile.height, p.Homogeneity, rolls("moisture"))
	temperature := retailPlasma2(profile.width, profile.height, 0.5, rolls("temperature"))
	water, hills, mountains := retailHeightLevels(elevation, p.LandPercent)
	landMoisture := make([]int, 0, area)
	for i, h := range elevation {
		if h > water {
			landMoisture = append(landMoisture, moisture[i])
		}
	}
	desert, plains, grass, forest := retailMoistureLevels(landMoisture, p)
	filterRetailTemperature(temperature, profile, p.TemperatureRange)
	white := histogramLevel(temperature, p.White, false)
	brown := histogramLevel(temperature, p.Brown, true)
	tiles := make([]WorldTile, area)
	continents := make([][]int, profile.height)
	for y := range continents {
		continents[y] = make([]int, profile.width)
	}
	for i, h := range elevation {
		terrain := "plains"
		switch {
		case h <= water:
			terrain = "water_shallow"
			if moisture[i] >= grass {
				terrain = "water_kelp"
			} else if moisture[i] < desert {
				terrain = "water_reef"
			}
		case h >= mountains:
			terrain = "mountain"
		case h >= hills:
			terrain = "hill"
		case moisture[i] >= forest:
			terrain = "swamp"
		case moisture[i] >= grass:
			terrain = "forest"
		case moisture[i] >= plains:
			terrain = "grassland"
		case moisture[i] >= desert:
			terrain = "plains"
		default:
			terrain = "desert"
		}
		if h > water {
			if temperature[i] <= white {
				switch terrain {
				case "plains", "desert":
					terrain = "glacier"
				case "swamp", "grassland":
					terrain = "tundra"
				case "hill":
					terrain = "white_hill"
				case "mountain":
					terrain = "white_mountain"
				}
			} else if temperature[i] >= brown {
				switch terrain {
				case "forest":
					terrain = "jungle"
				case "grassland":
					terrain = "plains"
				case "plains":
					terrain = "desert"
				case "hill":
					terrain = "brown_hill"
				case "mountain":
					terrain = "brown_mountain"
				}
			} else if terrain == "desert" {
				terrain = "plains"
			}
		}
		tiles[i] = WorldTile{X: i % profile.width, Y: i / profile.width, Terrain: terrain}
	}
	retailCoasts(tiles, profile, rolls("coastal-cleanup"))
	mergeContinents(tiles, continents, profile)
	return tiles, continents, rng.Split("post-terrain")
}

func retailHeightLevels(values []int, landPercent int) (water, hill, mountain int) {
	var histogram [256]int
	for _, v := range values {
		histogram[v+128]++
	}
	water, hill, mountain = 0, 80, 100
	count := 0
	for h := -128; h < 128; h++ {
		count += histogram[h+128]
		if count >= len(values)*(100-landPercent)/100 {
			water = h
			break
		}
	}
	h := 127
	count = 0
	for ; h > water; h-- {
		count += histogram[h+128]
		if count > (len(values)*landPercent)*7/10000 {
			mountain = h
			break
		}
	}
	for ; h > water; h-- {
		count += histogram[h+128]
		if count > (len(values)*landPercent)*20/10000 {
			hill = h
			break
		}
	}
	return
}

func retailMoistureLevels(values []int, p RetailMapParameters) (desert, plains, grass, forest int) {
	var histogram [256]int
	for _, v := range values {
		histogram[v+128]++
	}
	levels := [4]int{128, 128, 128, 128}
	h := -128
	for i, percent := range []int{p.Desert, p.Plains, p.Grass, p.Forest} {
		count := 0
		for ; h < 128; h++ {
			count += histogram[h+128]
			if count > len(values)*percent/100 {
				levels[i] = h
				break
			}
		}
	}
	return levels[0], levels[1], levels[2], levels[3]
}

func histogramLevel(values []int, percent int, descending bool) int {
	var histogram [256]int
	for _, v := range values {
		histogram[max(0, min(255, v+128))]++
	}
	count := 0
	for k := 0; k < 256; k++ {
		i := k
		if descending {
			i = 255 - k
		}
		count += histogram[i]
		if count > len(values)*percent/100 {
			return i - 128
		}
	}
	return 128
}

func filterRetailTemperature(values []int, profile mapProfile, span int) {
	quart, half := profile.height/4, profile.height/2
	for y := 0; y < half; y++ {
		adjustment := 0
		if y < quart {
			adjustment = -(quart - y) * span / max(1, quart)
		} else if y > quart {
			adjustment = (y - quart) * span / max(1, quart)
		}
		for x := 0; x < profile.width; x++ {
			for _, row := range []int{y, profile.height - y - 1} {
				i := row*profile.width + x
				values[i] = max(-127, min(127, values[i]+adjustment))
			}
		}
	}
}

// GenerateGoods uses the source's strict richness bands and sparse jittered
// grid, not independent per-tile Bernoulli rolls. Empty/ineligible blocks remain
// empty; slider changes do not alter terrain, spawns, rivers, or ruin rolls.
func generateRetailGoods(tiles []WorldTile, profile mapProfile, richness int, next func(int) int) {
	for i := range tiles {
		tiles[i].GoodID = ""
	}
	a, b := retailGoodsSpacing(richness)
	if a == 0 {
		return
	}
	place := func(x, y, w, h int) {
		dx, dy := next(w), next(h)
		i := (y+dy)*profile.width + x + dx
		tile := tiles[i]
		like := 0
		for _, n := range retailNeighbors(profile, i, false) {
			if tiles[n].Terrain == tile.Terrain {
				like++
			}
		}
		goods := originalResources[tile.Terrain]
		if like < 1 || len(goods) == 0 {
			return
		}
		choice := next(len(goods))
		tiles[i].GoodID = goods[choice]
	}
	step := a + b
	x := b
	for ; x+a < profile.width; x += step {
		y := b
		for ; y+a < profile.height; y += step {
			place(x, y, a, a)
		}
		if y < profile.height {
			place(x, y, a, profile.height-y)
		}
	}
	if x < profile.width {
		y := b
		for ; y+a < profile.height; y += step {
			place(x, y, profile.width-x, a)
		}
		if y < profile.height {
			place(x, y, profile.width-x, profile.height-y)
		}
	}
}

func retailGoodsSpacing(richness int) (a, b int) {
	switch {
	case richness > 90:
		return 2, 1
	case richness > 80:
		return 3, 2
	case richness > 65:
		return 4, 2
	case richness > 45:
		return 5, 2
	case richness > 35:
		return 6, 3
	case richness > 20:
		return 7, 3
	case richness > 2:
		return 8, 4
	default:
		return 0, 0
	}
}
