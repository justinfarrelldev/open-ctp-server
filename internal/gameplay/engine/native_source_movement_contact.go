package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// Negative-only DoVision closure at the actual movement producer. In particular
// a foreign CITY can observe the mover too; checking only ordinary units or the
// destination would miss source effects. No old history is inferred here.
func nativeSourceMovementContactSeparated(state State, owner, origin string, path []string, r *rules.RuntimeRules) bool {
	// An owned airfield has no foreign observer of its own. Check unit/city
	// separation against the pinned catalogue without treating the facility as
	// a foreign installation; reject every other overlay shape as before.
	if len(path) == 1 && len(state.Overlays) == 1 {
		o := state.Overlays[0]
		if o.Kind == "improvement" && o.Remaining == 0 && o.OwnerID == owner && o.TileID == path[0] {
			effect, applies, err := currentNativeImprovementEffect(r, o.ImprovementID, EffectiveTerrain(state, o.TileID))
			if err == nil && applies && effect.VisionRange == 0 && effect.RadarRange == 0 && len(effect.Flags) == 1 && effect.Flags[0] == "Airport" {
				state.Overlays = nil
			}
		}
	}
	if len(path) == 0 || !nativeCityBirthHasNoForeignDiscovery(state, owner, origin, r) {
		return false
	}
	for _, id := range path {
		if !nativeCityBirthHasNoForeignDiscovery(state, owner, id, r) {
			return false
		}
	}
	return true
}

type nativeMovementContactSubject struct {
	ID, Owner, Type, Tile, Army, Transport string
	InSpace, Asleep                        bool
	Vision                                 *NativeUnitVision
}

// Invocation-local data proof, never execution/body authority. Its state pointer,
// complete pre-mutation facts and single-use lifetime bind this one ordinary move.
// Generic physical mutations cannot obtain it from serialized callback metadata.
type nativeSourceMovementContact struct {
	state       *State
	before      Unit
	destination string
	facts       []byte
	mapAndTurn  guardedWorld
	used        bool
}

func movementContactRemainder(state State, moving, origin string) ([]byte, error) {
	// Physical membership still names the old cell until the scoped callback.
	state.Units = append([]Unit(nil), state.Units...)
	for i := range state.Units {
		if state.Units[i].ID == moving {
			state.Units[i].TileID = origin
		}
	}
	var subjects []nativeMovementContactSubject
	for _, u := range state.Units {
		tile, asleep := u.TileID, u.Asleep
		if u.ID == moving {
			tile = origin
			asleep = false
		} // MoveUnits::WakeUp precedes SetPos.
		subjects = append(subjects, nativeMovementContactSubject{u.ID, u.OwnerID, u.TypeID, tile, u.ArmyID, u.TransportID, u.InSpace, asleep, u.NativeVision})
	}
	for _, c := range state.Cities {
		var vision *NativeUnitVision
		if c.NativeEconomy != nil {
			vision = c.NativeEconomy.Vision
		}
		subjects = append(subjects, nativeMovementContactSubject{ID: c.ID, Owner: c.OwnerID, Type: c.TypeID, Tile: c.TileID, Vision: vision})
	}
	type directionalHistory struct {
		Bits       *uint32
		Round      *int32
		Invocation uint64
		Identity   string
	}
	contacts := map[string]directionalHistory{}
	rosters := map[string][][]string{}
	for _, p := range state.Players {
		n := nationForID(&state, p.NationID)
		if n == nil || n.NativeParticipant == nil {
			return nil, ErrNativeSourceFrameUnavailable
		}
		contacts[p.ID] = directionalHistory{n.NativeParticipant.ContactedPlayers, n.NativeParticipant.SourceRound, n.NativeParticipant.Invocation, n.NativeParticipant.NativeIdentityHash}
		units, err := SourceActorUnitRoster(state, p.ID)
		if err != nil {
			return nil, err
		}
		cities, err := SourceActorCityRoster(state, p.ID)
		if err != nil {
			return nil, err
		}
		rosters[p.ID] = [][]string{units, cities}
	}
	return json.Marshal(struct {
		Subjects           []nativeMovementContactSubject
		Contacts           map[string]directionalHistory
		Rosters            map[string][][]string
		Players            []Player
		Physical           *NativePhysicalOrderState
		Topology           *topology.Grid
		RulesHash          string
		Revision, Sequence int64
		Wonders            []Wonder
		Overlays           []TileOverlay
	}{Subjects: subjects, Contacts: contacts, Rosters: rosters, Players: state.Players,
		Physical: state.NativePhysicalOrder, Topology: state.Topology,
		RulesHash: state.Rules.ContentHash, Revision: state.Revision, Sequence: state.EventSequence,
		Wonders: state.Wonders, Overlays: state.Overlays})
}

// Guard only these two original wire fields with the same detached tile and
// scheduler representation used at callback boundaries. The other contact
// facts retain their own wire tags (including null vs empty wonders).
func movementContactMapAndTurn(s State) State {
	return State{Tiles: s.Tiles, NativeSourceTurn: s.NativeSourceTurn}
}

func prepareNativeSourceMovementContact(ctx context.Context, state *State, before Unit, path []string, r *rules.RuntimeRules) *nativeSourceMovementContact {
	land := before.Domain == DomainLand && before.MaxFuel == 0
	refuelEdge := before.Domain == DomainAir && before.MaxFuel > 0 && len(path) == 1 && hasEffect(before.Effects, EffectNoFuelThenCrash)
	if ctx.Err() != nil || state == nil || !physicalOnMap(before) || (!land && !refuelEdge) || before.CargoCapacity != 0 || !nativeSourceMovementContactSeparated(*state, before.OwnerID, before.TileID, path, r) {
		return nil
	}
	// SetPos may leave the map through a wormhole before InsertUnit/DoVision.
	// An absent retained world is required, not guessed from current placement.
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Wormhole == nil || validateNativeSourceWormhole(*state, r) != nil {
		return nil
	}
	actual, known := unitByID(*state, before.ID)
	if !known || !reflect.DeepEqual(*actual, before) {
		return nil
	}
	player, known := playerByIDValue(*state, before.OwnerID)
	if !known || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= rules.OriginalMaxPlayers {
		return nil
	}
	bit := uint32(1) << uint(*player.NativeIndex)
	for _, u := range state.Units {
		d, ok := r.Unit(u.TypeID)
		v, observed := r.NativeUnitVision.Unit(u.TypeID)
		if !ok || !observed || v.CityOrTrader || d.NativeBegin == nil || d.NativeBegin.SourceSHA256 != r.NativeUnitVision.SourceSHA256 || d.NativeBegin.SourceIndex != v.SourceIndex || !physicalOnMap(u) || u.CargoCapacity != 0 || u.NativeVision == nil || u.NativeVision.Version != nativeUnitVisionVersion {
			return nil
		}
		// UndoVision2994 first checks REAL/direct visibility, not circular range.
		// Its rectangular search can contain pairs outside the detection circle.
		if u.OwnerID != before.OwnerID && u.NativeVision.Direct&bit != 0 {
			return nil
		}
	}
	for _, c := range state.Cities {
		if c.NativeEconomy == nil || c.NativeEconomy.Vision == nil || c.NativeEconomy.Vision.Version != nativeUnitVisionVersion {
			return nil
		}
	}
	facts, err := movementContactRemainder(*state, before.ID, before.TileID)
	if err != nil {
		return nil
	}
	mapAndTurn, err := captureGuardedWorld(movementContactMapAndTurn(*state), nil)
	if err != nil || ctx.Err() != nil {
		return nil
	}
	before.NativeVision = cloneNativeUnitVision(before.NativeVision)
	return &nativeSourceMovementContact{state: state, before: before, destination: path[len(path)-1], facts: facts, mapAndTurn: mapAndTurn}
}

func (proof *nativeSourceMovementContact) consume(ctx context.Context, state *State, before Unit) bool {
	if proof == nil || proof.used {
		return false
	}
	proof.used = true
	if ctx.Err() != nil || state != proof.state || !reflect.DeepEqual(before, proof.before) {
		return false
	}
	after, known := unitByID(*state, before.ID)
	if !known || after.OwnerID != before.OwnerID || after.TypeID != before.TypeID || after.ArmyID != before.ArmyID || after.TransportID != before.TransportID || after.InSpace != before.InSpace || after.CargoCapacity != before.CargoCapacity || after.TileID != proof.destination {
		return false
	}
	// Only fields written by this ordinary move may differ. In particular
	// type/owner/transport/space/army/definition changes cannot reuse this proof.
	unchanged := *after
	unchanged.TileID, unchanged.Fortified, unchanged.Asleep = before.TileID, before.Fortified, before.Asleep
	unchanged.Movement, unchanged.NativeMovement = before.Movement, before.NativeMovement
	unchanged.FirstMove, unchanged.Fuel = before.FirstMove, before.Fuel
	if !reflect.DeepEqual(unchanged, before) {
		return false
	}
	facts, err := movementContactRemainder(*state, before.ID, before.TileID)
	if err != nil || !bytes.Equal(facts, proof.facts) {
		return false
	}
	same, err := proof.mapAndTurn.matches(movementContactMapAndTurn(*state), nil)
	if err != nil || !same || ctx.Err() != nil {
		return false
	}
	player, _ := playerByIDValue(*state, before.OwnerID)
	bit := uint32(1) << uint(*player.NativeIndex)
	vision := cloneNativeUnitVision(before.NativeVision)
	// UnitData::DoVision2819: no GlobeSat and no admitted foreign/installation
	// branch. History rings and Ever survive; only current direct/radar reset.
	vision.Direct, vision.Temporary, vision.Radar = bit, bit, bit
	vision.Ever |= bit
	after.NativeVision = vision
	return true
}

// Called synchronously by the actual board/unload/launch/reentry writers only.
// Retain existing masks across removal when UndoVision has no visible peer;
// on insertion, DoVision resets the subject to its owner before discovery.
// Unknown or positive foreign interactions use the normal invalidation path.
func nativePlacementVision(s *State, before Unit, after *Unit) bool {
	if before.NativeVision == nil || before.NativeVision.Version != nativeUnitVisionVersion || before.OwnerID != after.OwnerID || before.TypeID != after.TypeID || before.ArmyID != after.ArmyID || physicalOnMap(before) == physicalOnMap(*after) || len(s.Wonders) != 0 || len(s.Overlays) != 0 {
		return false
	}
	p, ok := playerByIDValue(*s, before.OwnerID)
	if !ok || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= rules.OriginalMaxPlayers {
		return false
	}
	bit := uint32(1) << uint(*p.NativeIndex)
	foreign := false
	for _, u := range s.Units {
		if u.OwnerID != before.OwnerID {
			foreign = true
			if u.NativeVision == nil || u.NativeVision.Version != nativeUnitVisionVersion || u.NativeVision.Direct&bit != 0 {
				return false
			}
		}
	}
	for _, c := range s.Cities {
		if c.OwnerID != before.OwnerID {
			foreign = true
		}
	}
	if foreign {
		r, err := runtimeRulesForState(*s)
		if err != nil {
			return false
		}
		tile := before.TileID
		if physicalOnMap(*after) {
			tile = after.TileID
		}
		if !nativeCityBirthHasNoForeignDiscovery(*s, before.OwnerID, tile, r) {
			return false
		}
	}
	if physicalOnMap(*after) {
		vision := cloneNativeUnitVision(before.NativeVision)
		vision.Direct, vision.Radar, vision.Temporary = bit, bit, bit
		vision.Ever |= bit
		after.NativeVision = vision
	}
	return true
}
