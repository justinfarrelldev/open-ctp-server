package engine

import (
	"reflect"
	"slices"
)

// Compare historical rows in producer order. Only the common explore branch
// needs a typed walk. A differing reference anywhere else is compared by the
// original oracle, not treated as either a miss or an equivalent goal.
func equalHistoricalGoals(a, b []NativeSourceGoal) bool {
	if len(a) != len(b) || (a == nil) != (b == nil) {
		return false
	}
	if len(a) == 0 || &a[0] == &b[0] {
		return true
	}
	for i := range a {
		if !equalHistoricalGoal(a[i], b[i]) {
			return false
		}
	}
	return true
}
func equalHistoricalGoal(a, b NativeSourceGoal) bool {
	x, y := a.Evaluation, b.Evaluation
	a.Evaluation, b.Evaluation = nil, nil
	if a != b && !reflect.DeepEqual(a, b) {
		return false
	}
	if x == y {
		return true
	}
	if x == nil || y == nil {
		return false
	}
	u, v := *x, *y
	u.Explore, v.Explore = nil, nil
	if u != v && !reflect.DeepEqual(u, v) {
		return false
	}
	return equalHistoricalExplore(x.Explore, y.Explore)
}
func equalHistoricalExplore(a, b *NativeSourceExploreDecision) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	x, y := a.Strategy, b.Strategy
	return a.Version == b.Version && a.MapCallback == b.MapCallback && a.HomeX == b.HomeX && a.HomeY == b.HomeY && a.Priority == b.Priority && a.NeededWitness == b.NeededWitness && a.Estimated == b.Estimated && x.Version == y.Version && x.Base == y.Base && x.CatalogHash == y.CatalogHash && (x.Overlays == nil) == (y.Overlays == nil) && slices.Equal(x.Overlays, y.Overlays)
}
