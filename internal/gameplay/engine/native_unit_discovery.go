package engine

import (
	"math"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// Execute initial DoVision, not a query/load-time reconstruction. All previous
// units must retain their actual constructor/discovery history. This closed
// branch has no cities/installations/wonders, sleeping armies or gameplay yet.
// Source0 contact cannot enter Player::ContactMade's nonbarbarian greetings.
// RECT is the server's declared geometry projection, not raw skew storage.
// Positive wrapped discovery is bounded to pole-separated, equivalent foreign
// groups; ambiguous encounter order and unsupported visible roles decline.
func initializeNativeForeignUnitDiscovery(s *State, born *Unit, r *rules.RuntimeRules) bool {
	selected, visible, roleKnown := nativeBirthGreetingRole(*s, r)
	return calculateNativeForeignUnitDiscovery(s, born, r, selected, visible, roleKnown)
}

// Pure initial discovery calculation over an owned observation graph. No event
// dispatch, callbacks, current-census repair or execution authority is involved.
func calculateNativeForeignUnitDiscovery(s *State, born *Unit, r *rules.RuntimeRules, selected, visible string, roleKnown bool) bool {
	if s.Revision != 0 || s.EventSequence != 0 || s.Phase.Turn != 1 || s.NativeSourceTurn == nil || s.NativeSourceTurn.Generation != 1 || s.NativeSourceTurn.Stage != NativeSourceStagePlayerBegin {
		return false
	}
	if len(s.Cities) != 0 || len(s.Wonders) != 0 || len(s.Overlays) != 0 || s.Topology == nil || s.Topology.Validate() != nil || s.Topology.Width <= 0 || s.Topology.Height <= 0 || s.Topology.Width > 32767 || s.Topology.Height > 32767 {
		return false
	}
	if r.NativePlayerContactsVersion != rules.NativePlayerContactsVersion || r.NativeUnitVision == nil || rules.ValidateNativeUnitVision(r.NativeUnitVision) != nil {
		return false
	}
	// Do not reproduce unitutil's fractional maximum-radius truncation in a
	// wider branch. This producer currently joins an integral catalogue maximum.
	if math.Trunc(r.NativeUnitVision.MaxRadius) != r.NativeUnitVision.MaxRadius || !nativeSourcePlayerScriptsExclude(r, "contact") || !nativeSourcePlayerScriptsExclude(r, "sighted") {
		return false
	}
	type subject struct {
		unit     *Unit
		player   Player
		rule     rules.NativeUnitVisionRule
		vision   *NativeUnitVision
		contacts *NativeParticipantCursor
	}
	var subjects []subject
	fresh := -1
	foreign := false
	for i := range s.Units {
		u := &s.Units[i]
		if u.TransportID != "" || u.InSpace || u.TileID == "" || u.Asleep {
			return false
		}
		p, known := playerByIDValue(*s, u.OwnerID)
		if !known || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= rules.OriginalMaxPlayers {
			return false
		}
		d, known := r.Unit(u.TypeID)
		v, observed := r.NativeUnitVision.Unit(u.TypeID)
		if !known || !observed || v.CityOrTrader || d.NativeBegin == nil || d.NativeBegin.SourceSHA256 != r.NativeUnitVision.SourceSHA256 || d.NativeBegin.SourceIndex != v.SourceIndex {
			return false
		}
		n := nationForID(s, nationForPlayer(*s, u.OwnerID))
		if n == nil || n.NativeParticipant == nil || n.NativeParticipant.ContactedPlayers == nil {
			return false
		}
		vision := cloneNativeUnitVision(u.NativeVision)
		if u == born {
			fresh = i
			bit := uint32(1) << uint(*p.NativeIndex)
			vision = &NativeUnitVision{Version: nativeUnitVisionVersion, Direct: bit, Temporary: bit, Ever: 1 | bit, Radar: bit}
		} else if vision == nil || vision.Version != nativeUnitVisionVersion {
			return false
		}
		foreign = foreign || u.OwnerID != born.OwnerID
		subjects = append(subjects, subject{u, p, v, vision, cloneNativeParticipantCursor(n.NativeParticipant)})
	}
	if fresh < 0 || !foreign {
		return false
	}
	me := &subjects[fresh]
	origin, known := tileByID(*s, born.TileID)
	if !known {
		return false
	}
	trial := *s
	trial.NativeDiplomacy = cloneNativeDiplomacyState(s.NativeDiplomacy)
	contacts := make(map[string]uint32)
	for _, subject := range subjects {
		contacts[subject.unit.OwnerID] = *subject.contacts.ContactedPlayers
	}
	discovered := make(map[string]bool)
	contactingOwner := ""
	maxSquared := int64((r.NativeUnitVision.MaxRadius + .5) * (r.NativeUnitVision.MaxRadius + .5))
	for i := range subjects {
		him := &subjects[i]
		if him.unit.OwnerID == born.OwnerID {
			continue
		}
		target, known := tileByID(*s, him.unit.TileID)
		if !known {
			return false
		}
		// Bound coordinates before subtraction/squaring. No integer wrap may
		// manufacture visibility for an unsupported/corrupt position.
		if origin.X < 0 || origin.Y < 0 || target.X < 0 || target.Y < 0 || origin.X >= s.Topology.Width || target.X >= s.Topology.Width || origin.Y >= s.Topology.Height || target.Y >= s.Topology.Height {
			return false
		}
		dx, dy := s.Topology.Delta(origin.X, origin.Y, target.X, target.Y)
		distance := int64(dx)*int64(dx) + int64(dy)*int64(dy)
		if s.Topology.Shape != topology.Flat && nativeInitialVisionDefinitelySeparated(*s.Topology, origin.X, origin.Y, target.X, target.Y, r.NativeUnitVision.MaxRadius) {
			continue
		}
		if s.Topology.Shape == topology.Earth && (float64(origin.Y+target.Y) <= r.NativeUnitVision.MaxRadius+.5 || float64(2*(s.Topology.Height-1)-origin.Y-target.Y) <= r.NativeUnitVision.MaxRadius+.5) {
			return false
		}
		if distance > maxSquared {
			continue
		}
		normal := *me.player.NativeIndex != 0 && *him.player.NativeIndex != 0
		group := []string{}
		if normal {
			if !roleKnown || s.NativePhysicalOrder == nil {
				return false
			}
			for _, owner := range s.NativePhysicalOrder.Actors {
				if containsString(owner.UnitIDs, born.ID) {
					return false
				}
			}
			if contactingOwner != "" && contactingOwner != him.unit.OwnerID {
				return false
			}
			contactingOwner = him.unit.OwnerID
			viewerBit := uint32(1) << uint(*me.player.NativeIndex)
			for _, peer := range subjects {
				if peer.unit.OwnerID != him.unit.OwnerID {
					continue
				}
				if peer.unit.TileID != him.unit.TileID || peer.rule != him.rule || peer.unit.NativeVision.Direct&viewerBit != him.unit.NativeVision.Direct&viewerBit || peer.unit.NativeVision.Temporary&viewerBit != him.unit.NativeVision.Temporary&viewerBit {
					return false
				}
				group = append(group, peer.unit.ID)
			}
			sort.Strings(group)
		}

		myBit, hisBit := uint32(1)<<uint(*me.player.NativeIndex), uint32(1)<<uint(*him.player.NativeIndex)
		bornView := discoverySubject(myBit, me.rule, me.rule.Radius, *me.vision)
		peerView := discoverySubject(hisBit, him.rule, him.rule.Radius, *him.vision)
		runHim, runMe := applyNativeDiscoveryPair(&bornView, &peerView, distance)
		*me.vision, *him.vision = bornView.vision, peerView.vision
		// Contact/sighted scripts were pinned absent before any transition.
		// ContactMade is ordered born-owner first, then counterpart-owner.
		if runMe {
			if normal {
				if !stageNativeBirthContact(&trial, contacts, me.unit.OwnerID, him.unit.OwnerID, born, him.unit, group, "born-owner", selected, visible) {
					return false
				}
			} else {
				contacts[me.unit.OwnerID] |= hisBit
			}
		}
		if runHim {
			if normal {
				if !stageNativeBirthContact(&trial, contacts, him.unit.OwnerID, me.unit.OwnerID, born, him.unit, group, "counterpart-owner", selected, visible) {
					return false
				}
			} else {
				contacts[him.unit.OwnerID] |= myBit
			}
		}
		if runMe || runHim {
			discovered[him.unit.OwnerID] = true
		}

	}
	s.NativeDiplomacy = trial.NativeDiplomacy
	// Publish only after every pair has a closed branch; never a partial prefix.
	for _, subject := range subjects {
		subject.unit.NativeVision = subject.vision
		n := nationForID(s, nationForPlayer(*s, subject.unit.OwnerID))
		n.NativeParticipant = subject.contacts
		bits := contacts[subject.unit.OwnerID]
		n.NativeParticipant.ContactedPlayers = &bits
	}
	// Ordinary projections must see the contact that really occurred, rather
	// than disagreeing with the source predicate and dropping observed threat.
	// This public mirror is NOT authority for native HasContactWith, which still
	// requires the directional source bits (or the actual embassy predicate).
	for _, subject := range subjects {
		if !discovered[subject.unit.OwnerID] {
			continue
		}
		myBit, hisBit := uint32(1)<<uint(*me.player.NativeIndex), uint32(1)<<uint(*subject.player.NativeIndex)
		if contacts[born.OwnerID]&hisBit != 0 && contacts[subject.unit.OwnerID]&myBit != 0 {
			ensureRelation(s, born.OwnerID, subject.unit.OwnerID).Contact = true
		}
	}
	return true
}

// Negative-only bound at the real initial DoVision call, never a history
// repair. The public grid's shortest wrapped displacement bounds detection.
// For earth additionally allow ANY horizontal pole shortcut when both points
// could reach the same pole within the radius. This conservative envelope must
// refuse potential visibility; it never produces positive wrapped discovery.
func nativeInitialVisionDefinitelySeparated(g topology.Grid, ax, ay, bx, by int, maximum float64) bool {
	dx, dy := g.Delta(ax, ay, bx, by)
	radius := maximum + .5
	if float64(int64(dx)*int64(dx)+int64(dy)*int64(dy)) <= radius*radius {
		return false
	}
	if g.Shape == topology.Earth && (float64(ay+by) <= radius || float64(2*(g.Height-1)-ay-by) <= radius) {
		return false
	}
	return true
}
