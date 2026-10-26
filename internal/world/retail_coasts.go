package world

func retailNeighbors(profile mapProfile, index int, cardinal bool) []int {
	result := make([]int, 0, 8)
	x, y := index%profile.width, index/profile.width
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			if dx == 0 && dy == 0 || cardinal && dx != 0 && dy != 0 {
				continue
			}
			nx, ny := x+dx, y+dy
			if profile.wrapX {
				nx = (nx + profile.width) % profile.width
			}
			if profile.wrapY {
				ny = (ny + profile.height) % profile.height
			}
			if nx < 0 || ny < 0 || nx >= profile.width || ny >= profile.height {
				continue
			}
			result = append(result, ny*profile.width+nx)
		}
	}
	return result
}

// Source: wldgen.cpp::RemoveIsolatedWater and the three coastal passes. Eight
// neighbors define beaches/deep water; isolated-water removal uses four edges.
func retailCoasts(tiles []WorldTile, profile mapProfile, next func(int) int) {
	for x := 0; x < profile.width; x++ {
		for y := 0; y < profile.height; y++ {
			i := y*profile.width + x
			if isLandTerrain(tiles[i].Terrain) {
				continue
			}
			neighbors := retailNeighbors(profile, i, true)
			water := false
			for _, n := range neighbors {
				water = water || !isLandTerrain(tiles[n].Terrain)
			}
			if !water && len(neighbors) > 0 {
				tiles[i].Terrain = tiles[neighbors[next(len(neighbors))]].Terrain
			}
		}
	}
	distance := make([]int, len(tiles))
	queue := make([]int, 0, len(tiles))
	for i, tile := range tiles {
		distance[i] = -1
		if isLandTerrain(tile.Terrain) {
			distance[i] = 0
			queue = append(queue, i)
		}
	}
	for head := 0; head < len(queue); head++ {
		i := queue[head]
		for _, n := range retailNeighbors(profile, i, false) {
			if distance[n] < 0 {
				distance[n] = distance[i] + 1
				queue = append(queue, n)
			}
		}
	}
	for i := range tiles {
		switch {
		case distance[i] == 0:
			continue
		case distance[i] == 1:
			tiles[i].Terrain = "water_beach"
		case distance[i] == 2:
			continue
		case distance[i] == 3:
			tiles[i].Terrain = "shelf"
		default:
			tiles[i].Terrain = "ocean"
		}
	}
}
