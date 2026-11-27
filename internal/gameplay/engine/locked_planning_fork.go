package engine

import "reflect"

// A locked actor transfers its exclusive ReadOwned result to this turn. The
// snapshot remains immutable. For a field at a codec fixed point we already
// have both images: the snapshot for apply and its detached read for writing.
// Journal only the other fields: apply needs their raw read values, and the
// writer must pass them through the ordinary State field codecs before use.
type lockedPlanningFork struct {
	root, writer State
	delta        []int
}

func (s *BatchStateSnapshot) planningFork(read State) *lockedPlanningFork {
	f := &lockedPlanningFork{root: read, writer: read}
	root, snapshot := reflect.ValueOf(&f.root).Elem(), reflect.ValueOf(s.state)
	for _, field := range batchFields {
		i := field.index
		var fixed bool
		if field.name == "tiles" {
			fixed = sameActorBranch(actorTiles, root.Field(i), snapshot.Field(i))
		} else {
			fixed = samePhysicalValue(root.Field(i), snapshot.Field(i))
		}
		if fixed {
			root.Field(i).Set(snapshot.Field(i))
		} else {
			f.delta = append(f.delta, i)
		}
	}
	return f
}

func (f *lockedPlanningFork) trial() (State, error) {
	if err := ValidateState(f.root); err != nil {
		return State{}, err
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
