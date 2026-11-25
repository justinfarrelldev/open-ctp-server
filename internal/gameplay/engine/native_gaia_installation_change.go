package engine

import "sort"

// Filter actual physical instances and refresh each affected owner once. The
// source caches and overlay list publish together; borrowed backing arrays and
// the original world are untouched if any owner history is unavailable.
func removePhysicalOverlays(s *State, remove func(TileOverlay) bool) error {
	if s == nil || remove == nil {
		return ErrNativeSourceFrameUnavailable
	}
	kept := make([]TileOverlay, 0, len(s.Overlays))
	removed := []TileOverlay{}
	for _, overlay := range s.Overlays {
		if remove(overlay) {
			removed = append(removed, overlay)
		} else {
			kept = append(kept, overlay)
		}
	}
	if len(removed) == 0 {
		return nil
	}
	r, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	trial := *s
	if err := unlinkRemovedNativeTerrainWork(&trial, r, removed); err != nil {
		return err
	}
	trial.Overlays = kept
	trial.Nations = append([]Nation(nil), s.Nations...)
	if nativeGaiaProfileEnabled(r) {
		owners := map[string]bool{}
		for _, overlay := range removed {
			if overlay.Kind == "improvement" && overlay.Remaining <= 0 && overlay.ImprovementID == r.NativeWorldUnion.GaiaTowers.ImprovementID {
				owners[overlay.OwnerID] = true
			}
		}
		ordered := make([]string, 0, len(owners))
		for owner := range owners {
			ordered = append(ordered, owner)
		}
		sort.Strings(ordered)
		for _, owner := range ordered {
			if err := refreshNativeGaiaInstallationOwner(&trial, owner, true); err != nil {
				return err
			}
		}
	}
	s.Tiles = trial.Tiles
	s.Overlays = kept
	for i := range s.Nations {
		s.Nations[i].NativeEconomy = trial.Nations[i].NativeEconomy
	}
	return nil
}

func recordNativeGaiaInstallationChange(s *State, overlay TileOverlay, removal bool) error {
	if s == nil {
		return ErrNativeSourceFrameUnavailable
	}
	r, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	if !nativeGaiaProfileEnabled(r) {
		return nil
	}
	if overlay.Kind != "improvement" || overlay.Remaining > 0 || overlay.ImprovementID != r.NativeWorldUnion.GaiaTowers.ImprovementID {
		return nil
	}
	return refreshNativeGaiaInstallationOwner(s, overlay.OwnerID, removal)
}

// Called AFTER the actual physical installation list/lifetime change. Rebuild
// the source's coverage cache from owned installation instances; never infer
// satellite launch history or repair missing old controller state.
func refreshNativeGaiaInstallationOwner(s *State, owner string, removal bool) error {
	if s == nil {
		return ErrNativeSourceFrameUnavailable
	}
	r, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	if !nativeGaiaProfileEnabled(r) {
		return nil
	}
	n := nationForID(s, nationForPlayer(*s, owner))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.Gaia == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	next := cloneNativeNationEconomy(n.NativeEconomy)
	if err := recomputeNativeGaiaCoverage(*s, owner, next.Gaia, r); err != nil {
		return err
	}
	trial := *s
	trial.Nations = append([]Nation(nil), s.Nations...)
	nationForID(&trial, n.ID).NativeEconomy = next
	if removal {
		ready, err := nativeGaiaCanStartCountdown(trial, owner, r)
		if err != nil {
			return err
		}
		if !ready {
			next.Gaia.CompletedTurn = -1
		}
	}
	n.NativeEconomy = next
	return nil
}
