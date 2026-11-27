package engine

import "slices"

// before belongs to the previous validation image, not to the live world.
// Changed positions still pass through their State field's collection codec.
// Only use this for independent account rows, never for writer copies: the
// validator compares values, not the backing capacity visible to a writer.
type validationAccountRows[T Nation | City] struct {
	before  []T
	changed []int
}

// If all rows match, the caller can carry the entire field. A mixed field is
// reduced to changed source rows in order; if lengths or nilness differ, keep
// the original field. No account identities are inferred from IDs or offsets.
func projectValidationAccountRows[T Nation | City](field *[]T, before []T) (validationAccountRows[T], bool) {
	var patch validationAccountRows[T]
	live := *field
	if len(live) != len(before) || (live == nil) != (before == nil) {
		return patch, false
	}
	for i := range live {
		if !sameSlotValue(&live[i], &before[i]) {
			patch.changed = append(patch.changed, i)
		}
	}
	if len(patch.changed) == 0 {
		return patch, true
	}
	if len(patch.changed) == len(live) {
		return validationAccountRows[T]{}, false
	}
	rows := make([]T, len(patch.changed))
	for j, i := range patch.changed {
		rows[j] = live[i]
	}
	*field = rows
	patch.before = before
	return patch, false
}

func (p validationAccountRows[T]) restore(field *[]T) {
	if p.before == nil {
		return
	}
	out := slices.Clone(p.before)
	for j, i := range p.changed {
		out[i] = (*field)[j]
	}
	*field = out
}
