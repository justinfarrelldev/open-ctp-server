package engine

import (
	"fmt"
	"math"
)

// One checked scalar ring selector shared by source economic callbacks and
// ordinary native economic reads. at is a private immutable table accessor, not a borrowed callback.
func sourceTerrainCollectionRings(total, population, count int, at func(int) (workers, radius, squared int)) (nativeTerrainCollectionRings, error) {
	if total < 0 || total > population || total > math.MaxInt32 || count <= 0 {
		return nativeTerrainCollectionRings{}, fmt.Errorf("invalid native terrain-working population")
	}
	full, partial := -1, 0
	for n := 0; n < count; n++ {
		workers, _, _ := at(n)
		if total >= workers {
			full, partial = n, n+1
		}
	}
	_, radius, _ := at(min(partial, count-1))
	result := nativeTerrainCollectionRings{radius: radius}
	fullWorkers := 0
	if full >= 0 {
		fullWorkers, _, result.fullRadius = at(full)
	}
	if partial < count {
		partialWorkers, _, squared := at(partial)
		result.partialRadius = squared
		if num := total - fullWorkers; num > 0 {
			span := partialWorkers - fullWorkers
			if span <= 0 {
				return nativeTerrainCollectionRings{}, fmt.Errorf("native partial radius has zero worker span")
			}
			result.ratio = float64(num) / float64(span)
		}
	}
	return result, nil
}
