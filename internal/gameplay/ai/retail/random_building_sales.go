package retail

import (
	"context"
	"fmt"
	"math/bits"
	"strings"
)

// Resource ceiling only, not a source probability, target cap or creation rule.
const maxRandomBuildingSaleEntries = 1 << 20

type BuildingSaleMask struct {
	CityID    string
	Effective uint64
}
type RandomBuildingSale struct {
	CityID        string
	BuildingIndex int
}

// SelectRandomBuildingSales ports source0's fixed chance. AI118 excludes the
// original extra30 outcome: Next100 in0..99 succeeds ONLY below30. One original
// draw per EFFECTIVE bit, even for granted/obsolete buildings, in source city/
// bit order. These numeric selections grant no sale body. Caller must isolate
// RNG/IDs/effects in an owned trial before invoking this callback.
func SelectRandomBuildingSales(ctx context.Context, cities []BuildingSaleMask, next func(int) (int, error)) ([]RandomBuildingSale, error) {
	if ctx == nil {
		return nil, fmt.Errorf("random building sales require context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(cities) > maxRandomBuildingSaleEntries {
		return nil, fmt.Errorf("random sale city cohort exceeds bound")
	}
	seen := map[string]bool{}
	for _, city := range cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if strings.TrimSpace(city.CityID) == "" || seen[city.CityID] {
			return nil, fmt.Errorf("invalid/duplicate random sale city")
		}
		seen[city.CityID] = true
	}
	sales := []RandomBuildingSale{}
	for _, city := range cities {
		// Visit only effective bits, retaining original ascending bit order.
		for remaining := city.Effective; remaining != 0; remaining &= remaining - 1 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			bit := bits.TrailingZeros64(remaining)
			if next == nil {
				return nil, fmt.Errorf("random sale source RNG unavailable")
			}
			roll, err := next(100)
			if err != nil {
				return nil, err
			}
			if roll < 0 || roll >= 100 {
				return nil, fmt.Errorf("invalid source random sale roll")
			}
			if roll < 30 {
				if len(sales) == maxRandomBuildingSaleEntries {
					return nil, fmt.Errorf("random sale queue exceeds bound")
				}
				sales = append(sales, RandomBuildingSale{CityID: city.CityID, BuildingIndex: bit})
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return sales, nil
}
