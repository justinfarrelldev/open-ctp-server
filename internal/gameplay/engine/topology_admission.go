package engine

import (
	"errors"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// grid is already validated. Sparse maps need not fill the entire rectangle.
func validateTileCoordinates(grid topology.Grid, tiles []Tile) error {
	var bits []uint64
	var sparse map[[2]int]bool
	// Never multiply dimensions or allocate by area until the supplied rows
	// bound that area. Sparse imports may have arbitrarily large dimensions.
	if grid.Width <= len(tiles)/grid.Height {
		bits = make([]uint64, 1+(grid.Width*grid.Height-1)/64)
	} else {
		sparse = make(map[[2]int]bool, len(tiles))
	}
	for i := range tiles {
		x, y := tiles[i].X, tiles[i].Y
		if x < 0 || x >= grid.Width || y < 0 || y >= grid.Height {
			return errors.New("tile outside pinned topology")
		}
		if bits != nil {
			index := y*grid.Width + x
			word, mask := &bits[index/64], uint64(1)<<uint(index%64)
			if *word&mask != 0 {
				return errors.New("duplicate tile coordinates")
			}
			*word |= mask
			continue
		}
		point := [2]int{x, y}
		if sparse[point] {
			return errors.New("duplicate tile coordinates")
		}
		sparse[point] = true
	}
	return nil
}
