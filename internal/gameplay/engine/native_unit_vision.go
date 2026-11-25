package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeUnitVisionVersion = "ctp2-source-unit-vision-v1"

// Actual UnitData visibility fields and VisibilityDurationArray's two slots.
// Nil is unknown, not an empty historical ring. Kept engine-private, never an
// observation grant or AI-facing physical census.
type NativeUnitVision struct {
	Version   string    `json:"version"`
	Direct    uint32    `json:"direct"`
	Temporary uint32    `json:"temporary"`
	Ever      uint32    `json:"ever"`
	Radar     uint32    `json:"radar"`
	Duration  [2]uint32 `json:"duration"`
	Indices   uint32    `json:"indices"`
}

func (v *NativeUnitVision) UnmarshalJSON(raw []byte) error {
	var fields struct {
		Version   string   `json:"version"`
		Direct    uint32   `json:"direct"`
		Temporary uint32   `json:"temporary"`
		Ever      uint32   `json:"ever"`
		Radar     uint32   `json:"radar"`
		Duration  []uint32 `json:"duration"`
		Indices   uint32   `json:"indices"`
	}
	if err := decodeNativeEconomyCache(raw, &fields); err != nil {
		return err
	}
	if fields.Version != nativeUnitVisionVersion || len(fields.Duration) != 2 {
		return fmt.Errorf("invalid native unit vision history")
	}
	*v = NativeUnitVision{Version: fields.Version, Direct: fields.Direct, Temporary: fields.Temporary, Ever: fields.Ever, Radar: fields.Radar, Duration: [2]uint32{fields.Duration[0], fields.Duration[1]}, Indices: fields.Indices}
	return nil
}
func cloneNativeUnitVision(v *NativeUnitVision) *NativeUnitVision {
	if v == nil {
		return nil
	}
	out := *v
	return &out
}

// UnitData::BeginTurnVision1872. Fix AI083: index selects the slot, THEN mask
// the requested viewer's bit. Neither another viewer's bits nor the whole slot
// may be ORed into temporary visibility. No renderer/DirectPlay role invented.
func (v *NativeUnitVision) begin(viewer uint, electronicallyDetected bool) {
	bit := uint32(1) << viewer
	if v.Direct&bit != 0 {
		v.Temporary |= bit
	} else {
		v.Temporary &^= bit
		slot := (v.Indices >> viewer) & 1
		v.Duration[slot] &^= bit
		v.Indices ^= bit
		slot ^= 1
		v.Temporary |= v.Duration[slot] & bit
		// Electronic detection is renewed each viewer turn, not permanent LOS.
		if electronicallyDetected {
			v.Temporary |= bit
		}
	}
	v.Radar &^= bit
}

// A funded birth can use the owner-only DoVision result even with foreign
// players present, provided the search cannot reach their units or cities and
// only its own processing towers and no active satellite can affect sight.
func nativeSourceFundedUnitVisionClosed(s State, actor, tileID string, r *rules.RuntimeRules) bool {
	if r == nil || tileID == "" || anyActiveWonderEffect(s, EffectGlobalRadar) || !nativeSourceCityWorldImprovementsSupported(s, r) {
		return false
	}
	ownTowers := map[string]bool{}
	for _, o := range s.Overlays {
		if completedNativeGaiaTower(o, r) && o.OwnerID == actor {
			ownTowers[o.TileID] = true
		}
	}
	for _, tile := range s.Tiles {
		if tile.NativeEnvironment != nil && tile.NativeEnvironment.Categories != nil && tile.NativeEnvironment.Categories.Installation && !ownTowers[tile.ID] {
			return false
		}
	}
	hasForeign := false
	for _, unit := range s.Units {
		hasForeign = hasForeign || unit.OwnerID != actor && physicalOnMap(unit)
	}
	for _, city := range s.Cities {
		hasForeign = hasForeign || city.OwnerID != actor
	}
	if !hasForeign {
		return true
	}
	grid, catalog := s.Topology, r.NativeUnitVision
	if grid == nil || grid.Validate() != nil || grid.Width > math.MaxInt16 || grid.Height > math.MaxInt16 || catalog == nil || rules.ValidateNativeUnitVision(catalog) != nil || math.Trunc(catalog.MaxRadius) != catalog.MaxRadius {
		return false
	}
	valid := func(tile Tile) bool { return tile.X >= 0 && tile.Y >= 0 && tile.X < grid.Width && tile.Y < grid.Height }
	origin, known := tileByID(s, tileID)
	if !known || !valid(origin) {
		return false
	}
	separated := func(id string, radius float64) bool {
		tile, known := tileByID(s, id)
		return known && valid(tile) && nativeInitialVisionDefinitelySeparated(*grid, origin.X, origin.Y, tile.X, tile.Y, radius)
	}
	for _, unit := range s.Units {
		if unit.OwnerID == actor || !physicalOnMap(unit) {
			continue
		}
		if _, known := catalog.Unit(unit.TypeID); !known || !separated(unit.TileID, catalog.MaxRadius) {
			return false
		}
	}
	for _, city := range s.Cities {
		if city.OwnerID != actor && !separated(city.TileID, catalog.MaxRadius) {
			return false
		}
	}
	return true
}

// Fast path for isolated births and the original setup path. The funded
// constructor dispatches active local discovery before reaching this branch.
func initializeNativeUnitVisionAtBirth(s *State, u *Unit, r *rules.RuntimeRules, execution ...*nativeSourceResolutionSession) {
	if r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return
	}
	u.NativeVision = nil
	closed := len(execution) == 1 && nativeSourceUnitCtorBound(s, u, execution[0]) && physicalOnMap(*u) && nativeSourceFundedUnitVisionClosed(*s, u.OwnerID, u.TileID, r)
	if !closed {
		if initializeNativeForeignUnitDiscovery(s, u, r) {
			return
		}
		closed = s.Revision == 0 && s.EventSequence == 0 && s.Phase.Turn == 1 && s.NativeSourceTurn != nil && s.NativeSourceTurn.Generation == 1 && s.NativeSourceTurn.Stage == NativeSourceStagePlayerBegin && len(s.Wonders) == 0 && len(s.Overlays) == 0 && physicalOnMap(*u)
		for i := range s.Units {
			if s.Units[i].OwnerID != u.OwnerID {
				closed = false
				s.Units[i].NativeVision = nil
			}
		}
		for _, c := range s.Cities {
			if c.OwnerID != u.OwnerID {
				closed = false
			}
		}
	}
	if !closed {
		invalidateNativeVisibilityHistories(s)
		invalidateNativeContactsForUnjoinedVision(s, u.OwnerID)
		return
	}
	p, known := playerByIDValue(*s, u.OwnerID)
	if !known || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= 32 {
		return
	}
	bit := uint32(1) << uint(*p.NativeIndex)
	u.NativeVision = &NativeUnitVision{Version: nativeUnitVisionVersion, Direct: bit, Temporary: bit, Ever: 1 | bit, Radar: bit}
}

// Preserve ordinary Unit decoding and the typed container-shape proof. Only
// the optional source child gains strict parent admission, in the shared raw
// guard projection (not a second custom decode of every legacy unit).
func validateNativeUnitVisionStateJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("native vision requires state object")
	}
	arrays, aliased, found := 0, false, false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return err
		}
		if !strings.EqualFold(key.(string), "units") {
			continue
		}
		arrays++
		aliased = aliased || key != "units"
		var units []json.RawMessage
		if err = json.Unmarshal(value, &units); err != nil {
			return err
		}
		for _, rawUnit := range units {
			u := json.NewDecoder(bytes.NewReader(rawUnit))
			token, err := u.Token()
			if err != nil {
				return err
			}
			if token != json.Delim('{') {
				continue
			}
			seen := false
			for u.More() {
				key, err := u.Token()
				if err != nil {
					return err
				}
				var child json.RawMessage
				if err = u.Decode(&child); err != nil {
					return err
				}
				name := key.(string)
				if !strings.EqualFold(name, "native_vision") {
					continue
				}
				if seen || name != "native_vision" || bytes.Equal(bytes.TrimSpace(child), []byte("null")) {
					return fmt.Errorf("ambiguous/null native unit vision")
				}
				var v NativeUnitVision
				if err = json.Unmarshal(child, &v); err != nil {
					return err
				}
				seen, found = true, true
			}
		}
	}
	if found && (arrays != 1 || aliased) {
		return fmt.Errorf("ambiguous native unit vision envelope")
	}
	return nil
}
