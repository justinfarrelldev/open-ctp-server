package engine

import (
	"context"
	"reflect"
	"slices"
)

// actorTileJournal holds one detached immutable codec base and sparse immutable
// record images. Neither is installed into a State. State retains its public
// contiguous []Tile API: writes require an O(N) shallow root copy, but only
// declared records acquire a new deep graph. Unknown/map-wide writes materialize.
type actorTileJournal struct {
	base        []Tile
	changed     map[int]Tile
	initialized bool
	escaped     bool
}

// A lease is passed only along the private synchronous session that declared
// its tile branch read-only. It is not recovered from pointer identity, State,
// revision or serialized data. Unknown copies and borrowed ingress revoke it.
type actorTileReadLease struct {
	owner *actorTileJournal
	tiles []Tile
}

func (s *nativeSourceResolutionSession) revokeTileReadLease() {
	if s != nil {
		s.tileReadLease = nil
		s.tileReadRoot = nil
	}
}
func (s *nativeSourceResolutionSession) observeTileReadScope() {
	if s == nil {
		return
	}
	borrowed := s.ctx != context.Background()
	if borrowed {
		s.sources.disableTileSharing()
	}
	if borrowed || s.tileReadRoot != nil && s.tileReadRoot != s.state {
		s.tileReadBlocked = true
		s.revokeTileReadLease()
	}
}
func (s *nativeSourceResolutionSession) bindTileReadLease(lease *actorTileReadLease) {
	if lease == nil || s.tileReadBlocked {
		s.revokeTileReadLease()
		return
	}
	s.tileReadLease, s.tileReadRoot = lease, s.state
}

// Unrestricted code can retain the live graph without changing any values.
// No subsequent codec equality check can restore this writer's ownership.
func (sources Sources) disableTileSharing() {
	if w := sources.actorWriter; w != nil {
		w.tiles.escaped = true
	}
}

func (l *actorTileReadLease) matches(owner *actorTileJournal, tiles []Tile) bool {
	return l != nil && l.owner == owner && !owner.escaped && len(l.tiles) == len(tiles) && cap(l.tiles) == cap(tiles) && (l.tiles == nil) == (tiles == nil) && (len(tiles) == 0 || &l.tiles[0] == &tiles[0])
}
func (j *actorTileJournal) fork(live []Tile, writes []int, all bool, lease *actorTileReadLease) ([]Tile, *actorTileReadLease, error) {
	if !all && len(writes) == 0 && lease.matches(j, live) {
		return live, lease, nil
	}
	if j.escaped || all || !canCloneTileBatch(live) {
		next, err := copyActorTiles(live)
		return next, nil, err
	}
	next, err := j.sparseSavepoint(live, writes)
	if err != nil || len(writes) > 0 {
		return next, nil, err
	}
	return next, &actorTileReadLease{owner: j, tiles: next}, nil
}

func copyActorTiles(tiles []Tile) ([]Tile, error) {
	value, err := copyJSONValue(reflect.ValueOf(tiles))
	if err != nil {
		return nil, err
	}
	return value.Interface().([]Tile), nil
}

func (j *actorTileJournal) sparseSavepoint(live []Tile, writes []int) ([]Tile, error) {
	// Mixed generic/packed batches have different observable nested capacities.
	// Only batches admitted by the exact packed codec can split into records.
	if !j.initialized || len(j.base) != len(live) {
		base, err := copyActorTiles(live)
		if err != nil {
			return nil, err
		}
		j.base, j.changed, j.initialized = base, nil, true
	}
	if live == nil {
		return nil, nil
	}
	next := live[:len(live):len(live)]
	copiedRoot := false
	for i, item := range live {
		image := j.base[i]
		if changed, ok := j.changed[i]; ok {
			image = changed
		}
		write := slices.Contains(writes, i)
		if !write && sameActorStorage(reflect.ValueOf(item), reflect.ValueOf(image)) {
			continue
		}
		// []Tile has a packed codec transform. A one-record slice preserves its
		// exact nested nil/empty/capacity image; copying Tile alone need not do so.
		record, err := copyActorTiles([]Tile{item})
		if err != nil {
			return nil, err
		}
		if !write && sameActorStorage(reflect.ValueOf(item), reflect.ValueOf(record[0])) {
			if j.changed == nil {
				j.changed = make(map[int]Tile)
			}
			j.changed[i] = record[0]
			continue
		}
		if !copiedRoot {
			next = make([]Tile, len(live))
			copy(next, live)
			copiedRoot = true
		}
		next[i] = record[0]
	}
	return next, nil
}

// Copy all other fields through the ordinary codec. This is the shared world
// ownership seam for declared tile-read-only callbacks and transient trials.
// Failure repeats the original copier to preserve its exact error chronology.
func (s *nativeSourceResolutionSession) copyTileReadFields(state State) (State, error) {
	return s.copyTileFields(state, nil, copyOwnedStateFields)
}

func (s *nativeSourceResolutionSession) copyTileFields(state State, writes []int, fields func(State) (State, error)) (State, error) {
	if !s.canUseActorSavepoint() {
		s.revokeTileReadLease()
		return copyOwnedStateFields(state)
	}
	rest := state
	rest.Tiles = nil
	next, err := fields(rest)
	if err == nil {
		var lease *actorTileReadLease
		next.Tiles, lease, err = s.sources.actorWriter.tiles.fork(state.Tiles, writes, false, s.tileReadLease)
		s.bindTileReadLease(lease)
	}
	if err != nil {
		s.revokeTileReadLease()
		return copyOwnedStateFields(state)
	}
	return next, nil
}

func (s *nativeSourceResolutionSession) cloneTileReadTrial() (*nativeSourceResolutionSession, error) {
	if !s.canUseActorSavepoint() {
		return s.cloneTrial()
	}
	if err := s.check(); err != nil {
		return nil, err
	}
	next, err := s.copyTileReadFields(*s.state)
	if err != nil {
		return nil, err
	}
	next.NativeSourcePreflight = s.state.NativeSourcePreflight
	copyAIObservationTrace(&next, *s.state)
	return s.trialWithState(next), nil
}
