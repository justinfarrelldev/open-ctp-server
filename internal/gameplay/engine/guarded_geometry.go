package engine

// separateGuardCheckpoints already copied the work/pass envelopes. Guard the
// position and exact encoded geometry separately, without marshaling 9,800
// scalar rows again. The immutable JSON string preserves wire equivalence for
// invalid UTF-8, unlike comparing the original coordinate strings.
type guardedGeometry struct {
	slot, pass int
	wire       string
}

func separateGuardGeometry(s State) (out []guardedGeometry) {
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Scheduler == nil {
		return nil
	}
	for i, slot := range s.NativeSourceTurn.Scheduler.Slots {
		if slot.Work == nil {
			continue
		}
		take := func(pass int, h *NativeSourceHumanSort) {
			if g := separatePassGeometry(h); g != nil {
				out = append(out, guardedGeometry{i, pass, g.json})
			}
		}
		take(-1, slot.Work.HumanSort)
		for j, h := range slot.Work.HumanSortHistory {
			take(j, h)
		}
	}
	return out
}

// Only for a detached pass envelope. Preserve null and empty geometries;
// replace a populated immutable array with [] in a private provenance copy.
func separatePassGeometry(h *NativeSourceHumanSort) *sortGeometryData {
	if h == nil || h.Provenance == nil || h.Provenance.Geometry.len() == 0 {
		return nil
	}
	p := *h.Provenance
	g := p.Geometry.data
	p.Geometry = emptySortGeometry
	h.Provenance = &p
	return g
}
