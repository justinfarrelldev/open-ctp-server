package engine

import (
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// City and unit visibility writes are simulation effects. This adapter is
// reached only by the actual birth constructor; it is never an AI observation
// reader or a way to reconstruct missing visibility history. It supports
// established directional contacts with no custom contact/sighted scripts.
func discoverNativePlacedCity(s *State, city *City, r *rules.RuntimeRules, ownerBit uint32, initial NativeUnitVision) bool {
	catalog := r.NativeUnitVision
	grid := s.Topology
	if r.NativePlayerContactsVersion != rules.NativePlayerContactsVersion || catalog == nil || rules.ValidateNativeUnitVision(catalog) != nil || math.Trunc(catalog.MaxRadius) != catalog.MaxRadius || len(catalog.Units) != len(r.Units) || grid == nil || grid.Validate() != nil || grid.Width > math.MaxInt16 || grid.Height > math.MaxInt16 || len(s.Wonders) != 0 || len(s.Overlays) != 0 || !nativeSourcePlayerScriptsExclude(r, "contact") || !nativeSourcePlayerScriptsExclude(r, "sighted") {
		return false
	}
	if len(r.NativeEconomy.Sizes) == 0 || city.Population != 0 {
		return false
	}
	validTile := func(t Tile) bool { return t.X >= 0 && t.Y >= 0 && t.X < grid.Width && t.Y < grid.Height }
	origin, ok := tileByID(*s, city.TileID)
	if !ok || !validTile(origin) {
		return false
	}
	visionRule := func(id string) (rules.NativeUnitVisionRule, bool) {
		v, known := catalog.Unit(id)
		d, defined := r.Unit(id)
		return v, known && defined && d.NativeBegin != nil && d.NativeBegin.Version == rules.NativeUnitBeginVersion && d.NativeBegin.SourceIndex == v.SourceIndex && d.NativeBegin.SourceSHA256 == catalog.SourceSHA256
	}
	// Verify that the global search radius belongs to the same complete DB.
	for _, d := range r.Units {
		if _, ok := visionRule(d.ID); !ok {
			return false
		}
	}
	cityRule, ok := visionRule(city.TypeID)
	if !ok || !cityRule.CityOrTrader {
		return false
	}
	born := discoverySubject(ownerBit, cityRule, r.NativeEconomy.Sizes[0].VisionRadius, initial)
	maxSquared := int64((catalog.MaxRadius + .5) * (catalog.MaxRadius + .5))
	contacts := func(owner string, bit uint32) bool {
		n := nationForID(s, nationForPlayer(*s, owner))
		return n != nil && n.NativeParticipant != nil && n.NativeParticipant.ContactedPlayers != nil && *n.NativeParticipant.ContactedPlayers&bit != 0
	}
	unitWrites := make(map[int]NativeUnitVision)
	cityWrites := make(map[int]NativeUnitVision)
	wakeByViewer := make(map[uint32]string)
	wakeMembers := make(map[string]bool)
	apply := func(owner, kind, tileID, asleepArmy string, vision *NativeUnitVision, size *NativeCitySizeState) (NativeUnitVision, bool) {
		tile, ok := tileByID(*s, tileID)
		if !ok || !validTile(tile) {
			return NativeUnitVision{}, false
		}
		if nativeInitialVisionDefinitelySeparated(*grid, origin.X, origin.Y, tile.X, tile.Y, catalog.MaxRadius) {
			return NativeUnitVision{}, true // No effect; retain even an unknown mask.
		}
		if grid.Shape == topology.Earth && (float64(origin.Y+tile.Y) <= catalog.MaxRadius+.5 || float64(2*(grid.Height-1)-origin.Y-tile.Y) <= catalog.MaxRadius+.5) {
			return NativeUnitVision{}, false
		}
		dx, dy := grid.Delta(origin.X, origin.Y, tile.X, tile.Y)
		distance := int64(dx)*int64(dx) + int64(dy)*int64(dy)
		if distance > maxSquared {
			return NativeUnitVision{}, true
		}
		p, known := playerByIDValue(*s, owner)
		v, ok := visionRule(kind)
		if !known || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= rules.OriginalMaxPlayers || !ok || vision == nil || vision.Version != nativeUnitVisionVersion || v.CityOrTrader != (size != nil) {
			return NativeUnitVision{}, false
		}
		bit := uint32(1) << uint(*p.NativeIndex)
		radius := v.Radius
		if size != nil {
			radius = size.VisionRadius
		}
		peer := discoverySubject(bit, v, radius, *vision)
		// The city-side owner bit is the only order-dependent gate. Check
		// every possible first detector for the same wake effect; otherwise
		// the missing source unit-tree encounter order could alter gameplay.
		if distance <= int64((radius+.5)*(radius+.5)) && v.CanSee&cityRule.VisionClass != 0 {
			if previous, seen := wakeByViewer[bit]; seen && previous != asleepArmy {
				return NativeUnitVision{}, false
			}
			wakeByViewer[bit] = asleepArmy
		}
		seenByPeer, seesPeer := applyNativeDiscoveryPair(&born, &peer, distance)
		// ContactMade first checks the directional bit. The known-contact
		// branch performs no greeting or durable contact write.
		if (seenByPeer && !contacts(owner, ownerBit)) || (seesPeer && !contacts(city.OwnerID, bit)) {
			return NativeUnitVision{}, false
		}
		return peer.vision, true
	}
	for i, u := range s.Units {
		if u.OwnerID == city.OwnerID || u.TransportID != "" || u.InSpace {
			continue
		}
		asleepArmy := ""
		if u.Asleep {
			if u.ArmyID == "" {
				return false
			}
			asleepArmy = u.ArmyID
		}
		v, ok := apply(u.OwnerID, u.TypeID, u.TileID, asleepArmy, u.NativeVision, nil)
		if !ok {
			return false
		}
		if v.Version != "" {
			unitWrites[i] = v
		}
	}
	for i, c := range s.Cities {
		if c.OwnerID == city.OwnerID {
			continue
		}
		if c.NativeEconomy == nil || c.NativeEconomy.Size == nil || !c.NativeEconomy.Size.VisionAdded || validateNativeCitySize(c, r) != nil {
			return false
		}
		v, ok := apply(c.OwnerID, c.TypeID, c.TileID, "", c.NativeEconomy.Vision, c.NativeEconomy.Size)
		if !ok {
			return false
		}
		if v.Version != "" {
			cityWrites[i] = v
		}
	}
	for _, id := range wakeByViewer {
		if id == "" {
			continue
		}
		army, ok := armyByID(s, id)
		if !ok {
			return false
		}
		for _, member := range army.UnitIDs {
			u, ok := unitByID(*s, member)
			if !ok || u.ArmyID != id || u.OwnerID != army.OwnerID {
				return false
			}
			wakeMembers[member] = true
		}
	}
	// All effects were staged against the same physical event. Only now
	// publish both directions and clear the source sleep flags.
	for i, v := range unitWrites {
		s.Units[i].NativeVision = &v
	}
	for i, v := range cityWrites {
		s.Cities[i].NativeEconomy = cloneNativeCityEconomy(s.Cities[i].NativeEconomy)
		s.Cities[i].NativeEconomy.Vision = &v
	}
	for i := range s.Units {
		if wakeMembers[s.Units[i].ID] {
			s.Units[i].Asleep = false
		}
	}
	city.NativeEconomy.Vision = &born.vision
	return true
}
