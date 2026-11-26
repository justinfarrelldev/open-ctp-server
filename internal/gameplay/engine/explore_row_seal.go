package engine

import (
	"sync/atomic"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// A slot number selects a bounded replacement window, not a game identity.
// Only numeric priority replay crosses sweeps. No callback, goal, rule record,
// actor, fog observation or caller-owned storage is kept.
var schedulerExploreRows [rules.OriginalMaxPlayers]exploreRowWindow

type exploreRowWindow struct {
	recent atomic.Pointer[exploreRowSeal]
}
type explorePriorityRow struct {
	x, y     int
	priority int64
}
type exploreRowOperands struct {
	width, height, homeX, homeY int
	wrapX, wrapY                bool
	weights                     retail.PriorityWeights
}
type exploreRowSeal struct {
	operands exploreRowOperands
	rows     []explorePriorityRow
}

// Called at the scheduler's Explore branch. The first row runs the ordinary
// validator, including live clock, map-to-writer chronology and current rule
// inputs. Only pure rows with those exact same dependencies can share it.
// A different variant/callback ends the run BEFORE that row's ordered checks.
func (w *exploreRowWindow) validate(rows []NativeSourceGoal, prep *nativeExploreStaticPreparation, refs *nativeSchedulerReferenceValidator) (n, reused int, err error) {
	first := &rows[0]
	if err := validateNativeSourceExploreDecisionWithRefs(*first, prep, refs); err != nil {
		return 0, 0, err
	}
	e := first.Evaluation
	if !prep.sharesExploreProducers(refs.state.Rules.ContentHash, refs.runtime) || e.Hut != nil || e.CityDecision != nil || e.SettlementDecision != nil {
		return 1, 0, nil
	}
	grid := refs.state.Topology
	p := e.Explore
	operands := exploreRowOperands{grid.Width, grid.Height, p.HomeX, p.HomeY, grid.WrapX(), grid.WrapY(), prep.producer.weights}
	previous := w.recent.Load()
	if previous != nil && previous.operands != operands {
		previous = nil
	}
	const maxRows = 1024
	for n = 1; n < min(len(rows), maxRows); n++ {
		g := &rows[n]
		if !sameExploreRunInputs(first, g) {
			break
		}
		d := g.Evaluation.Explore
		row := explorePriorityRow{g.X, g.Y, d.Priority}
		if previous != nil && n < len(previous.rows) && previous.rows[n] == row {
			reused++
			continue
		}
		if err := validateExplorePriorityRow(grid, g, d, operands.weights); err != nil {
			return 0, reused, err
		}
	}
	if n >= 32 && reused != n-1 {
		owned := make([]explorePriorityRow, n)
		for i := range owned {
			g := &rows[i]
			owned[i] = explorePriorityRow{g.X, g.Y, g.Evaluation.Explore.Priority}
		}
		w.recent.Store(&exploreRowSeal{operands, owned})
	}
	return n, reused, nil
}

// The scheduler checks several other decision variants before Explore. Do
// not consume mixed rows, even when this part of their decision looks equal.
func sameExploreRunInputs(first, next *NativeSourceGoal) bool {
	e, other := first.Evaluation, next.Evaluation
	if other == nil || other.Explore == nil || next.TypeID != first.TypeID {
		return false
	}
	if other.CityDecision != nil || other.SettlementDecision != nil || other.Hut != nil || other.City != nil || other.PriorityBounds != nil || other.Settlement != nil || other.RawPriority != nil || other.Needed != nil {
		return false
	}
	if other.Unavailable != e.Unavailable || other.Callback != e.Callback {
		return false
	}
	p, d := e.Explore, other.Explore
	return d.Version == p.Version && d.Estimated == p.Estimated && d.HomeX == p.HomeX && d.HomeY == p.HomeY && d.NeededWitness == p.NeededWitness && d.MapCallback == p.MapCallback && equalRetainedSortStrategy(d.Strategy, p.Strategy)
}

func validateExplorePriorityRow(grid *topology.Grid, g *NativeSourceGoal, d *NativeSourceExploreDecision, w retail.PriorityWeights) error {
	if err := validateExploreGeometry(grid, g.X, g.Y, d, true); err != nil {
		return err
	}
	priority, err := explorePriority(grid, g.X, g.Y, d, w)
	if err != nil {
		return err
	}
	if priority != d.Priority {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
