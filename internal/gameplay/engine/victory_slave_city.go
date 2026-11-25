package engine

import (
	"context"
	"errors"
	"math"
)

// Raw source coordinates, NOT the server's RECT/trade projection. A canonical
// adapter must establish this mapping and actual roster provenance before use.
type slaveCityPoint struct{ x, y int32 }
type slaveCityGeometry struct {
	width, height int32
	wrapX, wrapY  bool
}

// candidates are the actual forward m_all_cities order. military counts raw
// positive-GetAttack cell members, not a guessed friendly garrison or Offense.
type slaveCityCandidate struct {
	id               string
	position         slaveCityPoint
	military, slaves int32
}

var errSourceSlaveCityUnavailable = errors.New("source slave-city selection unavailable")

func (g slaveCityGeometry) screen(point slaveCityPoint) (int64, int64, error) {
	if g.width <= 0 || g.height <= 0 || g.width > math.MaxInt16 || g.height > math.MaxInt16 || int64(g.width)*int64(g.height) > 1<<20 || point.x < 0 || point.y < 0 || point.x >= g.width || point.y >= g.height {
		return 0, 0, errSourceSlaveCityUnavailable
	}
	x, y := 2*int64(point.x)+int64(point.y), int64(point.y)
	// Preserve ScreenPoint's ONE width subtraction, never substitute RECT deltas
	// or silently invent repeated modulo wrapping for unsupported raw geometry.
	if x >= 2*int64(g.width) {
		x -= 2 * int64(g.width)
	}
	if x < 0 || x >= 2*int64(g.width) {
		return 0, 0, errSourceSlaveCityUnavailable
	}
	return x, y, nil
}
func (g slaveCityGeometry) validatePoint(point slaveCityPoint) error {
	_, _, err := g.screen(point)
	return err
}
func (g slaveCityGeometry) distance(from, to slaveCityPoint, squared bool) (int32, error) {
	fx, fy, err := g.screen(from)
	if err != nil {
		return 0, err
	}
	tx, ty, err := g.screen(to)
	if err != nil {
		return 0, err
	}
	dx, dy := tx-fx, ty-fy
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if g.wrapX && 2*dx > 2*int64(g.width) {
		dx = 2*int64(g.width) - dx
	}
	if g.wrapY && 2*dy > int64(g.height) {
		dy = int64(g.height) - dy
	}
	value := dx + dy
	if squared {
		// The released expression uses signed32 products and addition BEFORE /2.
		// Reject overflow instead of manufacturing a wrapped negative nearest city.
		value = dx*dx + dy*dy
		if value > math.MaxInt32 {
			return 0, errSourceSlaveCityUnavailable
		}
	}
	return int32(value / 2), nil
}

// This kernel consumes declared complete raw facts only; it does not establish
// actor/world/source authority or infer missing canonical roster/geometry facts.
func sourceVictorySlaveCity(ctx context.Context, g slaveCityGeometry, origin slaveCityPoint, slavesPerMilitary int32, candidates []slaveCityCandidate) (string, error) {
	return sourceSlaveCityUsingMetric(ctx, g, origin, slavesPerMilitary, candidates)
}

// Both metrics are closed scalar values. The raw MapPoint implementation above
// and the explicitly projected RECT adapter share ordering/capacity semantics,
// never an implicit conversion between their coordinate systems.
type slaveCityMetric interface {
	validatePoint(slaveCityPoint) error
	distance(slaveCityPoint, slaveCityPoint, bool) (int32, error)
}

func sourceSlaveCityUsingMetric(ctx context.Context, g slaveCityMetric, origin slaveCityPoint, slavesPerMilitary int32, candidates []slaveCityCandidate) (string, error) {
	if ctx == nil || slavesPerMilitary < 0 || len(candidates) > 1<<20 {
		return "", errSourceSlaveCityUnavailable
	}
	// No borrowed callback may alter a later candidate during the source scan.
	candidates = append([]slaveCityCandidate(nil), candidates...)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := g.validatePoint(origin); err != nil {
		return "", err
	}
	ids := make(map[string]bool, len(candidates))
	positions := make(map[slaveCityPoint]bool, len(candidates))
	for _, city := range candidates {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if city.id == "" || ids[city.id] || positions[city.position] || city.military < 0 || city.slaves < 0 || int64(city.military)*int64(slavesPerMilitary) > math.MaxInt32 {
			return "", errSourceSlaveCityUnavailable
		}
		if err := g.validatePoint(city.position); err != nil {
			return "", err
		}
		ids[city.id] = true
		positions[city.position] = true
	}
	winner := ""
	best := int32(math.MaxInt32)
	for n := len(candidates) - 1; n >= 0; n-- {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		city := candidates[n]
		if int64(city.military)*int64(slavesPerMilitary) <= int64(city.slaves) {
			continue
		}
		distance, err := g.distance(origin, city.position, false)
		if err != nil {
			return "", err
		}
		if distance < best {
			winner, best = city.id, distance
		}
	}
	if winner == "" {
		// GetNearestCity's explicit current-city shortcut and FORWARD roster tie.
		for _, city := range candidates {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if city.position == origin {
				winner = city.id
				break
			}
		}
		best = math.MaxInt32
		if winner == "" {
			for _, city := range candidates {
				if err := ctx.Err(); err != nil {
					return "", err
				}
				distance, err := g.distance(origin, city.position, true)
				if err != nil {
					return "", err
				}
				if winner == "" || distance < best {
					winner, best = city.id, distance
				}
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return winner, nil
}
