package engine

// Only the prefix before the first missing own tile is observable. The old
// walk returned immediately on a matching coordinate, even if a later fog row
// was malformed. A foreign row neither grants sight nor invalidates a query.
type exploreFogPrefix struct {
	positions map[[2]int]bool
	missing   bool
}

func newExploreFogPrefix(state State, actor string) *exploreFogPrefix {
	p := &exploreFogPrefix{positions: make(map[[2]int]bool)}
	type location struct {
		xy    [2]int
		found bool
	}
	wanted := make(map[string]location)
	for i := range state.Fog {
		r := &state.Fog[i]
		if r.PlayerID == actor {
			wanted[r.TileID] = location{}
		}
	}
	remaining := len(wanted)
	for i := range state.Tiles {
		if remaining == 0 {
			break
		}
		t := &state.Tiles[i]
		if v, ok := wanted[t.ID]; ok && !v.found {
			wanted[t.ID] = location{[2]int{t.X, t.Y}, true}
			remaining--
		}
	}
	for i := range state.Fog {
		r := &state.Fog[i]
		if r.PlayerID != actor {
			continue
		}
		v := wanted[r.TileID]
		if !v.found {
			p.missing = true
			break
		}
		p.positions[v.xy] = true
	}
	return p
}
func (p *exploreFogPrefix) explored(x, y int) (bool, error) {
	if p.positions[[2]int{x, y}] {
		return true, nil
	}
	if p.missing {
		return false, ErrNativeSourceFrameUnavailable
	}
	return false, nil
}
