package engine

import (
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func invalidateNativeVisibilityHistories(s *State) {
	for i := range s.Units {
		s.Units[i].NativeVision = nil
	}
	for i := range s.Cities {
		if s.Cities[i].NativeEconomy != nil && s.Cities[i].NativeEconomy.Vision != nil {
			s.Cities[i].NativeEconomy = cloneNativeCityEconomy(s.Cities[i].NativeEconomy)
			s.Cities[i].NativeEconomy.Vision = nil
		}
	}
}

// A late birth needs the private, actually accepted physical body, not a
// current city census, caller flag, load, or a rewind to revision0.
func nativePhysicalCityBirthBound(s *State, city *City, r *rules.RuntimeRules, sources *Sources) bool {
	if s == nil || city == nil || r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || sources == nil || sources.nativeSourceSession == nil || city.Population != 0 {
		return false
	}
	if nativeSourceCityCtorBound(s, city.OwnerID, city.ID, r, sources) {
		return true
	}
	origin := sources.nativeSourceSession
	if origin.processing || origin.purpose != nativeParticipantExecute || origin.actor != city.OwnerID || origin.command == nil || origin.command.Type != CommandFoundCity || origin.command.ActorPlayerID != city.OwnerID || origin.runtime == nil || origin.runtime.ContentHash != r.ContentHash || s.NativeSourceTurn == nil || s.NativeSourceTurn.Stage != NativeSourceStagePhysicalResolution || s.NativeSourceTurn.Events == nil || s.NativeSourceTurn.Events.SelectedActor != city.OwnerID || s.NativeSourceTurn.Events.Current != nil || s.NativeSourceTurn.Events.Pause == NativeSourcePauseAwaitOutcome {
		return false
	}
	var payload FoundCityPayload
	return json.Unmarshal(origin.command.Payload, &payload) == nil && payload.CityID == city.ID
}

func initializeNativeCityVisionAtBirth(s *State, city *City, r *rules.RuntimeRules, birthSources ...*Sources) {
	if r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || city.NativeEconomy == nil {
		return
	}
	city.NativeEconomy.Vision = nil
	freshConstructor := s.Revision == 0 && s.EventSequence == 0 && s.Phase.Turn == 1 && s.NativeSourceTurn != nil && s.NativeSourceTurn.Generation == 1 && s.NativeSourceTurn.Stage == NativeSourceStagePlayerBegin
	if len(birthSources) == 1 && nativePhysicalCityBirthBound(s, city, r, birthSources[0]) {
		freshConstructor = true
	}
	closed := freshConstructor && len(s.Wonders) == 0 && len(s.Overlays) == 0 && city.TileID != ""
	for _, u := range s.Units {
		if u.OwnerID != city.OwnerID {
			closed = false
		}
	}
	for _, c := range s.Cities {
		if c.ID != city.ID && c.OwnerID != city.OwnerID {
			closed = false
		}
	}
	// At the actual new-city constructor only, a conservative global-radius
	// separation proof can establish that no foreign DoVision/contact branch
	// runs. Preserve EVERY older mask/contact history, including UNKNOWN;
	// never reconstruct them from current positions or a later query.
	if !closed && freshConstructor && nativeCityBirthHasNoForeignDiscovery(*s, city.OwnerID, city.TileID, r) {
		closed = true
	}
	definition, known := r.Unit(city.TypeID)
	if !known || definition.OriginalClass == nil {
		closed = false
	}
	p, known := playerByIDValue(*s, city.OwnerID)
	if !known || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= rules.OriginalMaxPlayers {
		return
	}
	bit := uint32(1) << uint(*p.NativeIndex)
	// Place calls SetVisible, which does not set radar. City DoVision skips
	// the noncity direct/radar reset; radar therefore stays at Create's zero.
	initial := NativeUnitVision{Version: nativeUnitVisionVersion, Direct: bit, Temporary: bit, Ever: 1 | bit}
	if closed {
		city.NativeEconomy.Vision = &initial
		return
	}
	if freshConstructor && discoverNativePlacedCity(s, city, r, bit, initial) {
		return
	}
	invalidateNativeVisibilityHistories(s)
	invalidateNativeContactsForUnjoinedVision(s, city.OwnerID)
}
