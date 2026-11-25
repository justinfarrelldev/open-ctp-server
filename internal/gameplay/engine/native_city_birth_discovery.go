package engine

import (
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Numeric no-discovery proof only. The caller must independently bind the
// actual fresh city constructor; this function never creates callback/body
// permission or replaces any previous unit/city/contact history.
func nativeCityBirthHasNoForeignDiscovery(state State, owner, tileID string, r *rules.RuntimeRules) bool {
	if owner == "" || r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || r.NativePlayerContactsVersion != rules.NativePlayerContactsVersion || r.NativeUnitVision == nil || rules.ValidateNativeUnitVision(r.NativeUnitVision) != nil || math.Trunc(r.NativeUnitVision.MaxRadius) != r.NativeUnitVision.MaxRadius {
		return false
	}
	if state.Topology == nil || state.Topology.Validate() != nil || state.Topology.Width > 32767 || state.Topology.Height > 32767 || len(state.Wonders) != 0 || len(state.Overlays) != 0 || !nativeSourcePlayerScriptsExclude(r, "contact") || !nativeSourcePlayerScriptsExclude(r, "sighted") {
		return false
	}
	// A complete, source-index/SHA-bound catalogue supplies the actual global
	// search radius. A partial list or detached current geometry cannot repair it.
	if len(r.Units) != len(r.NativeUnitVision.Units) {
		return false
	}
	for _, d := range r.Units {
		v, known := r.NativeUnitVision.Unit(d.ID)
		if !known || d.NativeBegin == nil || d.NativeBegin.Version != rules.NativeUnitBeginVersion || d.NativeBegin.UnitID != d.ID || d.NativeBegin.SourceSHA256 != r.NativeUnitVision.SourceSHA256 || d.NativeBegin.SourceIndex != v.SourceIndex {
			return false
		}
	}
	origin, known := tileByID(state, tileID)
	if !known {
		return false
	}
	valid := func(t Tile) bool {
		return t.X >= 0 && t.Y >= 0 && t.X < state.Topology.Width && t.Y < state.Topology.Height
	}
	if !valid(origin) {
		return false
	}
	separated := func(id, kind string) bool {
		if _, known := r.Unit(kind); !known {
			return false
		}
		target, known := tileByID(state, id)
		return known && valid(target) && nativeInitialVisionDefinitelySeparated(*state.Topology, origin.X, origin.Y, target.X, target.Y, r.NativeUnitVision.MaxRadius)
	}
	// Source DoVision skips every unit-tree pair beyond the global radius BEFORE
	// either directional mask, wake-up, contact script or ContactMade branch
	// (UnitData.cpp2839-2847). Do not claim positive wrapped discovery or greetings.
	for _, u := range state.Units {
		if u.OwnerID == owner {
			continue
		}
		if u.TransportID != "" || u.InSpace || u.Asleep || !separated(u.TileID, u.TypeID) {
			return false
		}
	}
	for _, c := range state.Cities {
		if c.OwnerID != owner && !separated(c.TileID, c.TypeID) {
			return false
		}
	}
	return true
}
