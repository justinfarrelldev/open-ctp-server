package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"math"
	"reflect"
)

// Local snapshots own both the ordinary typed slice and the record positions
// whose inputs had the same pure Explore value. These are copy receipts, not
// validation of a bid against a player's current map, unit or rules.
type batchGoalImage struct {
	rows  []NativeSourceGoal
	fixed []bool
}

type snapshotGoalCopies struct {
	byFirst        map[*NativeSourceGoal]int
	next, previous []*batchGoalImage
}

func newSnapshotGoalCopies(slots []NativeSourceSchedulerSlot, base *BatchStateSnapshot) *snapshotGoalCopies {
	g := &snapshotGoalCopies{byFirst: make(map[*NativeSourceGoal]int), next: make([]*batchGoalImage, len(slots))}
	if base != nil && len(base.goalImages) == len(slots) {
		g.previous = base.goalImages
	}
	for i, s := range slots {
		if len(s.Goals) > 0 {
			p := &s.Goals[0]
			if _, exists := g.byFirst[p]; exists {
				g.byFirst[p] = -1
			} else {
				g.byFirst[p] = i
			}
		}
	}
	return g
}

// The simple Explore copier reproduces scalar values and clones Overlays
// from its length. No spare element is an input; nil vs empty is. Compare
// signed float zero too (strategic equality alone intentionally doesn't).
func sameSimpleGoalInput(a, b NativeSourceGoal) bool {
	x, y := a.Evaluation, b.Evaluation
	a.Evaluation, b.Evaluation = nil, nil
	if a.SettlementValue != nil || a != b || x == nil || y == nil || x.Explore == nil || y.Explore == nil {
		return false
	}
	blank := NativeSourceGoalEvaluation{Callback: x.Callback, Unavailable: x.Unavailable}
	u, v := *x, *y
	u.Explore, v.Explore = nil, nil
	if u != blank || v != blank {
		return false
	}
	return equalHistoricalExplore(x.Explore, y.Explore) && strengthSigns(x.Explore.NeededWitness) == strengthSigns(y.Explore.NeededWitness)
}

// Ordinary equality above rejects unequal magnitudes and NaNs. Preserve
// the remaining difference visible to the serializer: the sign of zero.
func strengthSigns(s retail.Strength) uint8 {
	var mask uint8
	for i, x := range [...]float64{s.Attack, s.Defense, s.Ranged, s.Value, s.LandBombard, s.WaterBombard, s.AirBombard} {
		if math.Signbit(x) {
			mask |= 1 << i
		}
	}
	return mask
}

func (p *batchGoalImage) hit(i int, row NativeSourceGoal) bool {
	return i < len(p.rows) && p.fixed[i] && sameSimpleGoalInput(row, p.rows[i])
}

func (g *snapshotGoalCopies) copy(v reflect.Value) (reflect.Value, bool, error) {
	src := v.Interface().([]NativeSourceGoal)
	if len(src) == 0 {
		return reflect.Value{}, false, nil
	}
	i, ok := g.byFirst[&src[0]]
	if !ok || i < 0 {
		return reflect.Value{}, false, nil
	}
	var prior *batchGoalImage
	if g.previous != nil {
		prior = g.previous[i]
	}
	if prior == nil {
		copied, err := ownedSourceTurnCopier.CopyReflect(v)
		if err != nil {
			return reflect.Value{}, true, err
		}
		rows := copied.Interface().([]NativeSourceGoal)
		out := &batchGoalImage{rows: rows, fixed: make([]bool, len(rows))}
		for n := range rows {
			out.fixed[n] = sameSimpleGoalInput(src[n], rows[n])
		}
		g.next[i] = out
		return copied, true, nil
	}
	prefix := 0
	for prefix < len(src) && prior.hit(prefix, src[prefix]) {
		prefix++
	}
	if prefix == len(src) && len(src) == len(prior.rows) {
		g.next[i] = prior
		return reflect.ValueOf(prior.rows), true, nil
	}
	out := &batchGoalImage{rows: make([]NativeSourceGoal, len(src)), fixed: make([]bool, len(src))}
	copy(out.rows[:prefix], prior.rows[:prefix])
	copy(out.fixed[:prefix], prior.fixed[:prefix])
	start := prefix
	flush := func(end int) error {
		if end == start {
			return nil
		}
		val, err := ownedSourceTurnCopier.CopyReflect(reflect.ValueOf(src[start:end]))
		if err != nil {
			return err
		}
		copied := val.Interface().([]NativeSourceGoal)
		copy(out.rows[start:end], copied)
		for n := start; n < end; n++ {
			out.fixed[n] = sameSimpleGoalInput(src[n], out.rows[n])
		}
		return nil
	}
	for n := prefix; n < len(src); n++ {
		if !prior.hit(n, src[n]) {
			continue
		}
		if err := flush(n); err != nil {
			return reflect.Value{}, true, err
		}
		out.rows[n], out.fixed[n] = prior.rows[n], true
		start = n + 1
	}
	if err := flush(len(src)); err != nil {
		return reflect.Value{}, true, err
	}
	g.next[i] = out
	return reflect.ValueOf(out.rows), true, nil
}
