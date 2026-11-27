package engine

import "reflect"

// A locked actor transfers its exclusive ReadOwned result to this turn. The
// snapshot remains immutable. For a field at a codec fixed point we already
// have both images: the snapshot for validation and its detached read for writing.
// Journal only the other fields: execution needs their raw read values, and the
// writer must pass them through the ordinary State field codecs before use.
type lockedPlanningFork struct {
	root, writer State
	validated    *State
	delta        []int
}

func (s *BatchStateSnapshot) planningFork(read State) *lockedPlanningFork {
	f := &lockedPlanningFork{root: read, writer: read, validated: s.validated}
	root, snapshot := reflect.ValueOf(&f.root).Elem(), reflect.ValueOf(s.state)
	for _, field := range batchFields {
		i := field.index
		var fixed bool
		if field.name == "tiles" {
			fixed = sameActorBranch(actorTiles, root.Field(i), snapshot.Field(i))
		} else {
			fixed = sameActorStorage(root.Field(i), snapshot.Field(i))
		}
		if fixed {
			root.Field(i).Set(snapshot.Field(i))
		} else {
			f.delta = append(f.delta, i)
		}
	}
	return f
}

// The locked fork rebound every fixed field to the immutable snapshot. A
// changed field, including a raw capacity mismatch, keeps the original cold
// validation. Never transfer admission across normalization or to a command.
func (f *lockedPlanningFork) hasAdmittedInput() bool {
	return f.validated != nil && len(f.delta) == 0 && sameValidationWorld(f.root, *f.validated)
}

func (f *lockedPlanningFork) trial() (State, error) {
	if !f.hasAdmittedInput() {
		if err := ValidateState(f.root); err != nil {
			return State{}, err
		}
	}
	next := f.writer
	if len(f.delta) != 0 {
		var delta State
		in, out := reflect.ValueOf(f.root), reflect.ValueOf(&delta).Elem()
		for _, i := range f.delta {
			out.Field(i).Set(in.Field(i))
		}
		copied, err := copyOwnedStateFields(delta)
		if err != nil {
			// A sparse State is not the original codec error boundary.
			return copyAndNormalizeState(f.root)
		}
		in, out = reflect.ValueOf(copied), reflect.ValueOf(&next).Elem()
		for _, i := range f.delta {
			out.Field(i).Set(in.Field(i))
		}
	}
	if err := normalizeState(&next); err != nil {
		return State{}, err
	}
	return next, nil
}

// Reproduce the transferred raw read, not its normalized trial. Non-fixed
// fields in root already belong to this decision; only the fixed fields were
// replaced by predecessor storage when the planning writer took the read.
func (f *lockedPlanningFork) executionRoot(frontier *BatchStateSnapshot) (State, error) {
	detached, err := frontier.ReadOwned()
	if err != nil {
		return State{}, err
	}
	src, dst := reflect.ValueOf(f.root), reflect.ValueOf(&detached).Elem()
	for _, i := range f.delta {
		dst.Field(i).Set(src.Field(i))
	}
	return detached, nil
}
