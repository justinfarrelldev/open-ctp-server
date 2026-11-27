package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/actorbatch"

// ReadDecisionOwned returns an exclusive raw read, never a validation receipt.
// Only the writer that supplied the local publication can donate its callback
// codec slab. Public, restored and previously escaped branches stay cold.
func (w *LockedActorWriter) ReadDecisionOwned(owner actorbatch.Owner, s *BatchStateSnapshot) (State, error) {
	if !owner.IsLocked() {
		return s.ReadOwned()
	}
	return w.readDecisionOwned(s)
}

func (w *LockedActorWriter) readDecisionOwned(s *BatchStateSnapshot) (State, error) {
	if w == nil {
		return s.ReadOwned()
	}
	frontier := w.decisionFrontier
	w.decisionFrontier = nil
	if s != nil && frontier == s {
		if tiles := w.tiles.takeDecisionTiles(s.state.Tiles); tiles != nil {
			rest := s.state
			rest.Tiles = nil
			next, err := s.decodedFields.read(rest)
			if err != nil {
				// Only the complete State can determine the original codec error.
				return s.ReadOwned()
			}
			next.Tiles = tiles
			return next, nil
		}
	}
	return s.ReadOwned()
}

// Replace the journal's comparison image, not any live callback or accepted
// world. The old packed baseline has no writable aliases; its records can now
// be refreshed from the actual successor. Reject a non-fixed packing: a
// journal image must never certify spare inventory storage as codec output.
func (j *actorTileJournal) takeDecisionTiles(rows []Tile) []Tile {
	b := j.base
	if j.escaped || b == nil || b.frontierOwned || len(rows) == 0 || len(rows) != len(b.rows) || cap(rows) != len(rows) || !canCloneTileBatch(rows) {
		return nil
	}
	for _, t := range rows {
		if p := t.NativeCellObjects; p != nil && cap(p.Objects) != len(p.Objects) {
			return nil
		}
	}
	owned := b.rows
	b.rows, b.frontierOwned, j.changed = rows, true, nil
	for i := 0; i < len(rows); {
		if sameGuardTile(owned[i], rows[i]) {
			i++
			continue
		}
		first := i
		i++
		for i < len(rows) && !sameGuardTile(owned[i], rows[i]) {
			i++
		}
		copy(owned[first:i], cloneTileBatch(rows[first:i]))
	}
	return owned
}
