package retail

import "context"

// SortAllocation exposes source pruning, stable match sorting and retained
// commitment rollback without running Match_Resources or creating execution
// tasks. Inputs are immutable; cached strength changes only in a later commit.
func SortAllocation(ctx context.Context, input AllocationInput) (Allocation, error) {
	work, _, err := prepareAllocation(ctx, input)
	if err != nil {
		return Allocation{}, err
	}
	return work.result, nil
}
