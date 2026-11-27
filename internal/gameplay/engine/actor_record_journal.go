package engine

import (
	"reflect"
	"slices"
)

// actorRecordSet narrows declared collection writes to explicit record indices.
// Missing entries retain whole-collection write ownership. Only a producer
// that knows its complete mutation set may supply an entry; events and decoded
// work never authorize a write set.
type actorRecordSet map[actorBranches][]int

const actorRecordBranches = actorNations | actorCities | actorArmies | actorUnits | actorOverlays

// savepointRecords owns every writable collection header and record.
// The detached codec images in base are the transaction's read journal, never
// a publication or a mutable rollback root. Each entered callback gets its own
// writable graph; discarding that graph rolls back without undoing siblings.
func (w *LockedActorWriter) savepointRecords(state State, writes actorBranches, records actorRecordSet) (State, error) {
	next, _, err := w.recordSavepoint(state, writes, records, nil)
	return next, err
}

func (w *LockedActorWriter) recordSavepoint(state State, writes actorBranches, records actorRecordSet, lease *actorTileReadLease) (State, *actorTileReadLease, error) {
	next, lease, err := w.copyRecordSavepoint(state, writes, records, lease)
	if err != nil {
		// Splitting fields must not change the original marshal/decode chronology.
		next, err = copyOwnedStateFields(state)
		return next, nil, err
	}
	return next, lease, nil
}

func (w *LockedActorWriter) copyRecordSavepoint(state State, writes actorBranches, records actorRecordSet, lease *actorTileReadLease) (State, *actorTileReadLease, error) {
	rest := state
	r := reflect.ValueOf(&rest).Elem()
	for _, f := range actorBranchFields {
		if f.bit&(actorRecordBranches|actorTiles) != 0 {
			r.Field(f.index).SetZero()
		}
	}
	next, err := w.savepointFields(rest, writes|actorRecordBranches|actorTiles)
	if err != nil {
		return State{}, nil, err
	}
	indices, narrow := records[actorTiles]
	next.Tiles, lease, err = w.tiles.fork(state.Tiles, indices, writes&actorTiles != 0 && !narrow, lease)
	if err != nil {
		return State{}, nil, err
	}
	live, base, out := reflect.ValueOf(state), reflect.ValueOf(&w.base).Elem(), reflect.ValueOf(&next).Elem()
	for _, f := range actorBranchFields {
		if f.bit&actorRecordBranches == 0 {
			continue
		}
		input := live.Field(f.index)
		indices, narrow := records[f.bit]
		if writes&f.bit == 0 {
			indices = nil
		}
		all := writes&f.bit != 0 && !narrow
		// Whole writes use the collection codec, including its nil/empty image.
		if all {
			copied, err := copyJSONValue(input)
			if err != nil {
				return State{}, nil, err
			}
			out.Field(f.index).Set(copied)
			continue
		}
		if w.fixed&f.bit == 0 {
			image, err := copyJSONValue(input)
			if err != nil {
				return State{}, nil, err
			}
			base.Field(f.index).Set(image)
			w.fixed |= f.bit
		}
		image := base.Field(f.index)
		read := actorReadHeader(input, image)
		if len(indices) == 0 && sameActorBranch(f.bit, read, image) {
			out.Field(f.index).Set(read)
			continue
		}
		if f.bit == actorArmies || len(indices) == 0 && (input.Len() != image.Len() || input.IsNil() != image.IsNil()) {
			// The Army decoder owns its collection shape, including capacity.
			// Rebuild a changed-length read at the collection boundary as well.
			copied, err := copyJSONValue(input)
			if err != nil {
				return State{}, nil, err
			}
			if len(indices) == 0 {
				// A fixed live collection can be lent; the independently decoded
				// graph becomes our comparison image, never a callback result.
				read := actorReadHeader(input, copied)
				if sameActorBranch(f.bit, read, copied) {
					image.Set(copied)
					copied = read
				}
			}
			out.Field(f.index).Set(copied)
			continue
		}
		if input.IsNil() {
			out.Field(f.index).SetZero()
			continue
		}
		collection := reflect.MakeSlice(input.Type(), input.Len(), input.Len())
		for i := 0; i < input.Len(); i++ {
			item := input.Index(i)
			readOnly := !slices.Contains(indices, i)
			if readOnly && i < image.Len() && sameActorStorage(item, image.Index(i)) {
				collection.Index(i).Set(item)
				continue
			}
			copied, err := copyJSONValue(item)
			if err != nil {
				return State{}, nil, err
			}
			if readOnly && i < image.Len() && sameActorStorage(item, copied) {
				// Keep the copy we just paid for. A subsequent read of the
				// same value should not miss on the old comparison record.
				image.Index(i).Set(copied)
				copied = item
			}
			collection.Index(i).Set(copied)
		}
		out.Field(f.index).Set(collection)
	}
	return next, lease, nil
}
