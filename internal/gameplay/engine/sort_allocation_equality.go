package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"reflect"
	"slices"
)

// These three row types contain only scalars. DeepEqual distinguishes nil
// from empty, and treats identical slice storage as equal even for NaNs.
func equalFlatSortRows[T retail.AllocationGoal | retail.AllocationBid | retail.AllocationStrength](a, b []T) bool {
	return (a == nil) == (b == nil) && len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0] || slices.Equal(a, b))
}

func equalSortAllocationInput(a, b retail.AllocationInput) bool {
	if !equalFlatSortRows(a.Goals, b.Goals) || !equalFlatSortRows(a.Bids, b.Bids) || !equalFlatSortRows(a.FreshStrengths, b.FreshStrengths) {
		return false
	}
	a.Goals, b.Goals = nil, nil
	a.Bids, b.Bids = nil, nil
	a.FreshStrengths, b.FreshStrengths = nil, nil
	return reflect.DeepEqual(a, b)
}
