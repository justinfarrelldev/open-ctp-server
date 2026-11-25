package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// The actual Settle death owns this narrow UndoVision result. The callback's
// private processing scope is independent of the retained mask proof below.
func nativeSourceFounderVisionRetirement(s *nativeSourceResolutionSession) (func() error, error) {
	if s == nil || !s.processing || s.state == nil || s.state.NativeSourceTurn == nil || s.state.NativeSourceTurn.Events == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	current := s.state.NativeSourceTurn.Events.Current
	if current == nil || current.Kind != NativeSourceEventKillFounder || current.Callback != NativeSourceCallbackKillFounder || current.Actor != s.actor {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if restore, err := nativeFounderVisionRetirementSnapshot(s.state, s.actor, current.SubjectID); err == nil {
		return restore, nil
	}
	dying, found := unitByID(*s.state, current.SubjectID)
	if !found || dying.OwnerID != s.actor {
		return nil, ErrNativeSourceFrameUnavailable
	}
	plan := prepareNativeUnitUndoVision(s.state, *dying, s.runtime)
	if plan == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	return func() error {
		if _, alive := unitByID(*s.state, current.SubjectID); alive {
			return ErrNativeSourceFrameUnavailable
		}
		plan.publish(s.state)
		return nil
	}, nil
}

// UnitData::UndoVision2994–3012 skips every foreign unit whose REAL/direct
// visibility lacks the dying owner's bit, before any distance/detector read.
// Known owner-only masks prove that guard, including foreign owners; no hidden
// census or geometry supplies missing masks. Keep the actual pre-death values,
// never synthesize them after the generic unjoined-death invalidator runs.
// Installation UndoVision remains excluded (CTP-VISION-002).
func nativeFounderVisionRetirementSnapshot(state *State, actor, founder string) (func() error, error) {
	if state == nil || len(state.Overlays) != 0 {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	dying, known := unitByID(*state, founder)
	if !known || dying.OwnerID != actor {
		return nil, ErrNativeSourceFrameUnavailable
	}
	type retained struct {
		owner  string
		vision *NativeUnitVision
	}
	units := map[string]retained{}
	cities := map[string]retained{}
	closed := func(owner string, v *NativeUnitVision) bool {
		p, known := playerByIDValue(*state, owner)
		if !known || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= rules.OriginalMaxPlayers {
			return false
		}
		bit := uint32(1) << uint(*p.NativeIndex)
		return v != nil && v.Version == nativeUnitVisionVersion && (v.Direct|v.Temporary|v.Radar)&^bit == 0 && v.Ever&^(bit|1) == 0
	}
	for _, u := range state.Units {
		if _, duplicate := units[u.ID]; duplicate || !closed(u.OwnerID, u.NativeVision) {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		units[u.ID] = retained{u.OwnerID, cloneNativeUnitVision(u.NativeVision)}
	}
	for _, c := range state.Cities {
		if _, duplicate := cities[c.ID]; duplicate || c.NativeEconomy == nil || !closed(c.OwnerID, c.NativeEconomy.Vision) {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		cities[c.ID] = retained{c.OwnerID, cloneNativeUnitVision(c.NativeEconomy.Vision)}
	}
	delete(units, founder)
	return func() error {
		if len(state.Units) != len(units) || len(state.Cities) != len(cities) {
			return ErrNativeSourceFrameUnavailable
		}
		// Validate the entire live result before publishing even a mask prefix.
		for _, u := range state.Units {
			v, known := units[u.ID]
			if !known || u.OwnerID != v.owner {
				return ErrNativeSourceFrameUnavailable
			}
		}
		for _, c := range state.Cities {
			v, known := cities[c.ID]
			if !known || c.OwnerID != v.owner || c.NativeEconomy == nil {
				return ErrNativeSourceFrameUnavailable
			}
		}
		for i := range state.Units {
			state.Units[i].NativeVision = units[state.Units[i].ID].vision
		}
		for i := range state.Cities {
			state.Cities[i].NativeEconomy.Vision = cities[state.Cities[i].ID].vision
		}
		return nil
	}, nil
}
