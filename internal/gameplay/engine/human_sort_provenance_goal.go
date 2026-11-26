package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"

// Cross-link original evaluation inputs to the actual retained Map and own
// historical bounds. Neither a recomputed utility nor a copied callback alone
// establishes this producer relationship.
func nativeSourceHumanSortGoalMap(p *NativeSourceHumanSortProvenance, g NativeSourceGoal) error {
	return (*humanSortBoundsRead)(nil).validateGoalMap(p, g)
}

// A historical Map center is determined solely by the complete saved bounds.
// Never infer it from the current city positions or empire bounds.
type humanSortBoundsRead struct {
	ready  bool
	bounds NativeSourceEmpireBoundsSlot
	x, y   int
}

func (read *humanSortBoundsRead) validateGoalMap(p *NativeSourceHumanSortProvenance, g NativeSourceGoal) error {
	e := g.Evaluation
	if e.Explore != nil {
		if !p.Bounds.Known {
			return ErrNativeSourceFrameUnavailable
		}
		var x, y int
		if read != nil && read.ready && p.Bounds == read.bounds {
			x, y = read.x, read.y
		} else {
			area, err := retail.RestoreEmpireBounds(p.Bounds.Bounds)
			if err != nil {
				return err
			}
			var known bool
			x, y, known = area.Center()
			if !known {
				return ErrNativeSourceFrameUnavailable
			}
			if read != nil {
				*read = humanSortBoundsRead{true, p.Bounds, x, y}
			}
		}
		if x != e.Explore.HomeX || y != e.Explore.HomeY {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	var f NativeSourcePriorityFacts
	var estimated bool
	if e.Settlement != nil {
		f = e.Settlement.Facts
		estimated = e.Settlement.Estimated
	} else if e.City != nil {
		f = e.City.Facts
		estimated = e.City.Estimated
	} else {
		return ErrNativeSourceFrameUnavailable
	}
	for _, cell := range p.Map.Cells {
		if cell.X != g.X || cell.Y != g.Y {
			continue
		}
		v, m := cell.Values, p.Map.Maxima
		// Retain the observer estimate for a populated settlement footprint.
		// Cities are the recorded current own/visible centers, not live state.
		wantEstimated := p.Map.Incomplete || v.Estimated || m.Estimated || (e.Settlement != nil && len(p.Cities) > 0)
		if v.ValueIncomplete || m.ValueIncomplete || int64(f.Threat) != v.Threat || int64(f.MaxThreat) != m.Threat || f.EnemyValue != float64(v.EnemyValue) || f.MaxEnemyValue != float64(m.EnemyValue) || f.AlliedValue != float64(v.AlliedValue) || f.MaxAlliedValue != float64(m.AlliedValue) || f.Power != float64(v.Power) || f.MaxPower != float64(m.Power) || estimated != wantEstimated {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	return ErrNativeSourceFrameUnavailable
}
