package engine

import (
	"bytes"
	"encoding/json"
	"slices"
)

// The caller first path-copies Work, HumanSort and HumanSortHistory via
// separateGuardCheckpoints. Only the provenance envelope is still borrowed.
// Keep nil/empty and record position in the skeleton: each nonempty sequence
// contributes a witness keyed to its slot and chronological record.
type guardedGeometry struct {
	slot, pass int
	points     []nativeHumanSortPoint
}

func separateGuardGeometry(s State, own bool) (out []guardedGeometry) {
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Scheduler == nil {
		return nil
	}
	for i, slot := range s.NativeSourceTurn.Scheduler.Slots {
		if slot.Work == nil {
			continue
		}
		take := func(pass int, h *NativeSourceHumanSort) {
			if h == nil || h.Provenance == nil || len(h.Provenance.Geometry) == 0 {
				return
			}
			p := *h.Provenance
			points := p.Geometry
			p.Geometry = points[:0]
			h.Provenance = &p
			if own {
				if n := len(out); n != 0 && slices.Equal(out[n-1].points, points) {
					points = out[n-1].points
				} else {
					points = slices.Clone(points)
				}
			}
			out = append(out, guardedGeometry{i, pass, points})
		}
		take(-1, slot.Work.HumanSort)
		for j, h := range slot.Work.HumanSortHistory {
			take(j, h)
		}
	}
	return out
}
func sameGuardGeometry(a, b guardedGeometry) bool {
	if a.slot != b.slot || a.pass != b.pass || len(a.points) != len(b.points) {
		return false
	}
	for i, p := range a.points {
		q := b.points[i]
		if p == q {
			continue
		}
		if p.X != q.X || p.Y != q.Y {
			return false
		} // Different invalid UTF-8 bytes can encode identically.
		x, _ := json.Marshal(p.ID)
		y, _ := json.Marshal(q.ID)
		if !bytes.Equal(x, y) {
			return false
		}
	}
	return true
}
