package engine

import "sort"

// Empty/singleton lists are already ordered. Keep the exact existing comparator
// and sort implementation for every nontrivial list, without boxing a trivial
// slice for reflection or preparing its swapper. This grants no admission or
// ownership: callers still perform all normalization and validation boundaries.
func sortNontrivialStateSlice[T any](values []T, less func(int, int) bool) {
	if len(values) > 1 {
		sort.Slice(values, less)
	}
}
