package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// World::InsertUnit invokes DoVision before Player::InsertUnitReference. All
// mask, wake and contact writes are on the owned StartNewYear trial. Slot zero
// cannot enter the normal-empires' greeting branch of Player::ContactMade.
func (s *nativeSourceResolutionSession) runNativeAnnualBarbarianVision(unit *Unit) error {
	if !nativeSourceAnnualBarbarianCtorBound(s.state, unit, s) {
		return ErrNativeSourceFrameUnavailable
	}
	return s.applyMapBirthDiscovery(unit, false)
}

// Mutates only the private birth trial. Funded city births use server geometry
// and ordinary directional contact, without dispatching desktop greetings.
func (s *nativeSourceResolutionSession) applyMapBirthDiscovery(unit *Unit, funded bool) error {
	state, r := s.state, s.runtime
	grid, catalog := state.Topology, r.NativeUnitVision
	unavailable := fmt.Errorf("map birth vision: %w", ErrNativeSourceTurnCallbacksUnavailable)
	if catalog == nil || len(catalog.Units) != len(r.Units) || rules.ValidateNativeUnitVision(catalog) != nil || grid == nil || grid.Validate() != nil || grid.Width > math.MaxInt16 || grid.Height > math.MaxInt16 {
		return unavailable
	}
	if !funded && (r.NativePlayerContactsVersion != rules.NativePlayerContactsVersion || math.Trunc(catalog.MaxRadius) != catalog.MaxRadius || len(state.Wonders) != 0 || len(state.Overlays) != 0 || state.NativeSourceTurn.Wormhole == nil || validateNativeSourceWormhole(*state, r) != nil || !nativeSourcePlayerScriptsExclude(r, "contact") || !nativeSourcePlayerScriptsExclude(r, "sighted")) {
		return unavailable
	}
	visionRules := make(map[string]rules.NativeUnitVisionRule, len(catalog.Units))
	for _, v := range catalog.Units {
		visionRules[v.ID] = v
	}
	for _, d := range r.Units {
		v, known := visionRules[d.ID]
		if !known || d.NativeBegin == nil || d.NativeBegin.SourceSHA256 != catalog.SourceSHA256 || d.NativeBegin.SourceIndex != v.SourceIndex {
			return unavailable
		}
	}
	tiles := make(map[string]*Tile, len(state.Tiles))
	for i := range state.Tiles {
		tile := &state.Tiles[i]
		if !funded && tile.NativeEnvironment != nil && tile.NativeEnvironment.Categories != nil && tile.NativeEnvironment.Categories.Installation {
			return unavailable
		}
		tiles[tile.ID] = tile
	}
	validTile := func(t *Tile) bool { return t.X >= 0 && t.Y >= 0 && t.X < grid.Width && t.Y < grid.Height }
	origin, known := tiles[unit.TileID]
	owner, ownerKnown := playerByIDValue(*state, unit.OwnerID)
	unitRule, ruleKnown := visionRules[unit.TypeID]
	if !known || !validTile(origin) || !ownerKnown || owner.NativeIndex == nil || *owner.NativeIndex < 0 || *owner.NativeIndex >= rules.OriginalMaxPlayers || (!funded && *owner.NativeIndex != 0) || !ruleKnown || unitRule.CityOrTrader || unit.NativeVision != nil {
		return unavailable
	}
	ownerBit := uint32(1) << uint(*owner.NativeIndex)
	initial := NativeUnitVision{Version: nativeUnitVisionVersion, Direct: ownerBit, Temporary: ownerBit, Ever: 1 | ownerBit, Radar: ownerBit}
	born := discoverySubject(ownerBit, unitRule, unitRule.Radius, initial)
	maxRadius := catalog.MaxRadius + .5
	wakeByViewer := map[uint32]string{}
	wakeArmies := map[string]bool{}
	apply := func(actor, kind, tileID, sleepingArmy string, vision *NativeUnitVision, city *City) error {
		if err := s.pollContext(); err != nil {
			return err
		}
		tile, known := tiles[tileID]
		if !known || !validTile(tile) {
			return unavailable
		}
		if nativeInitialVisionDefinitelySeparated(*grid, origin.X, origin.Y, tile.X, tile.Y, catalog.MaxRadius) {
			return nil // Preserve even unknown history when there is no possible pair.
		}
		if !funded && grid.Shape == topology.Earth && (float64(origin.Y+tile.Y) <= maxRadius || float64(2*(grid.Height-1)-origin.Y-tile.Y) <= maxRadius) {
			return unavailable // Positive pole shortcuts need the source tree order/geometry.
		}
		dx, dy := grid.Delta(origin.X, origin.Y, tile.X, tile.Y)
		distance := int64(dx)*int64(dx) + int64(dy)*int64(dy)
		if distance > int64(maxRadius*maxRadius) {
			return nil
		}
		p, known := playerByIDValue(*state, actor)
		v, ruleKnown := visionRules[kind]
		if !known || p.NativeIndex == nil || *p.NativeIndex < 0 || (!funded && *p.NativeIndex == 0) || *p.NativeIndex >= rules.OriginalMaxPlayers || !ruleKnown || v.CityOrTrader != (city != nil) || vision == nil || vision.Version != nativeUnitVisionVersion {
			return unavailable
		}
		bit := uint32(1) << uint(*p.NativeIndex)
		radius := v.Radius
		if city != nil {
			if city.NativeEconomy == nil || city.NativeEconomy.Size == nil || !city.NativeEconomy.Size.VisionAdded || validateNativeCitySize(*city, r) != nil {
				return unavailable
			}
			radius = city.NativeEconomy.Size.VisionRadius
		}
		// DoVision can wake only the first detector per foreign owner. Refuse
		// absent quadtree order when plausible first detectors could wake different armies.
		if distance <= int64((radius+.5)*(radius+.5)) && v.CanSee&unitRule.VisionClass != 0 {
			if previous, seen := wakeByViewer[bit]; !funded && seen && previous != sleepingArmy {
				return unavailable
			}
			wakeByViewer[bit] = sleepingArmy
		}
		peer := discoverySubject(bit, v, radius, *vision)
		seenByPeer, seesPeer := applyNativeDiscoveryPair(&born, &peer, distance)
		if seenByPeer && sleepingArmy != "" {
			wakeArmies[sleepingArmy] = true
		}
		if seesPeer || seenByPeer {
			me := nationForID(state, owner.NationID)
			them := nationForID(state, p.NationID)
			if me == nil || them == nil || me.NativeParticipant == nil || them.NativeParticipant == nil || me.NativeParticipant.ContactedPlayers == nil || them.NativeParticipant.ContactedPlayers == nil {
				return unavailable
			}
			if seesPeer {
				*me.NativeParticipant.ContactedPlayers |= bit
			}
			if seenByPeer {
				*them.NativeParticipant.ContactedPlayers |= ownerBit
			}
			if *me.NativeParticipant.ContactedPlayers&bit != 0 && *them.NativeParticipant.ContactedPlayers&ownerBit != 0 {
				ensureRelation(state, owner.ID, actor).Contact = true
			}
		}
		*vision = peer.vision
		return nil
	}
	for i := range state.Units {
		peer := &state.Units[i]
		if peer.OwnerID == owner.ID || !physicalOnMap(*peer) {
			continue
		}
		sleepingArmy := ""
		if peer.Asleep {
			if peer.ArmyID == "" {
				return unavailable
			}
			sleepingArmy = peer.ArmyID
		}
		if err := apply(peer.OwnerID, peer.TypeID, peer.TileID, sleepingArmy, peer.NativeVision, nil); err != nil {
			return err
		}
	}
	for i := range state.Cities {
		city := &state.Cities[i]
		if city.OwnerID == owner.ID {
			continue
		}
		var vision *NativeUnitVision
		if city.NativeEconomy != nil {
			vision = city.NativeEconomy.Vision
		}
		if err := apply(city.OwnerID, city.TypeID, city.TileID, "", vision, city); err != nil {
			return err
		}
	}
	for id := range wakeArmies {
		army, known := armyByID(state, id)
		if !known {
			return unavailable
		}
		for _, member := range army.UnitIDs {
			u, known := unitByID(*state, member)
			if !known || u.ArmyID != id || u.OwnerID != army.OwnerID {
				return unavailable
			}
			u.Asleep = false
		}
	}
	if funded {
		// Radar and installations disclose eligible map units, not every stealth class.
		for _, p := range state.Players {
			if p.ID == unit.OwnerID {
				continue
			}
			seen := unitRule.VisionClass&1 != 0 && !hasEffect(unit.Effects, EffectInvisibleForGlobeSat) && HasActiveWonderEffect(*state, p.ID, EffectGlobalRadar)
			seen = seen || installationDetectsUnit(*state, p.ID, *origin, unitRule.VisionClass)
			if seen {
				if p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= 32 {
					return unavailable
				}
				bit := uint32(1) << uint(*p.NativeIndex)
				born.vision.Temporary |= bit
				born.vision.Ever |= bit
			}
		}
	}
	unit.NativeVision = &born.vision
	return nil
}

func installationDetectsUnit(state State, actor string, origin Tile, class uint32) bool {
	for _, o := range state.Overlays {
		if o.OwnerID != actor || o.Kind != "improvement" || o.Remaining != 0 {
			continue
		}
		radius := max(o.VisionRange, o.RadarRange)
		if o.ListeningPost {
			radius = max(radius, 2)
		}
		tile, ok := tileByID(state, o.TileID)
		if radius <= 0 || !ok || state.TileDistance(origin, tile) > radius {
			continue
		}
		if class&1 != 0 || class&2 != 0 && containsString(o.CanSee, "Underwater") || class&4 != 0 && containsString(o.CanSee, "Stealth") {
			return true
		}
	}
	return false
}
