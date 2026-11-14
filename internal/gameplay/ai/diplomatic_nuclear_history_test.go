package ai

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Actual NukeCityUnit callback precedes blast/removal; only subsequent actual
// immutable outcome resolves the already-recorded pending source attempt.
func TestNativeDiplomaticNuclearConsumerRequiresOriginalPendingAndOnceOutcome(t *testing.T) {
	_, program, in := nativeDiplomacyFixture(t)
	own := in.Identity().PlayerID
	other := "other"
	for _, p := range in.Projection.Players {
		if p.ID != own {
			other = p.ID
			break
		}
	}
	ref := engine.NativeDiplomaticThreatReference{ID: "p:threat:destroy-city", ProposalID: "p", Generation: 1, FromPlayerID: own, ToPlayerID: other, Kind: "destroy-city", CreatedTurn: 1}
	attempt := engine.NativeDiplomaticNuclearAttempt{Version: engine.NativeDiplomaticNuclearIntentVersion, PlayerID: own, TargetPlayerID: other, PhaseGeneration: 1, Threat: ref, CreatedTurn: 1, Status: "pending", Intent: &engine.NativeDiplomaticNuclearIntent{GameID: in.GameID, RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, Request: engine.NativeNuclearAttackRequest{UnitID: "weapon", TargetCityID: "city", TargetTileID: "tile"}, UnitTypeID: "MISSILE", Members: []engine.NativeDiplomaticNuclearMember{{UnitID: "weapon", TypeID: "MISSILE"}}}}
	m, err := NewNativeDiplomacy(context.Background(), in, program)
	if err != nil {
		t.Fatal(err)
	}
	s := m.Snapshot()
	s.FollowThrough = []NativeDiplomaticFollowThroughMemory{{TargetPlayerID: other, Turn: 1, Evidence: engine.NativeDiplomaticFollowThroughEvidence{PhaseGeneration: 1, Threats: []engine.NativeDiplomaticThreatReference{ref}, Removed: []string{ref.ID}, Nuclear: &attempt}}}
	launch := engine.AIDiplomaticObservation{PlayerID: own, FromPlayerID: own, ToPlayerID: other, Turn: 1, Kind: "native-protocol", Native: &engine.AIDiplomaticProtocolObservation{NuclearLaunch: &engine.NativeDiplomaticNuclearLaunchEvidence{Kind: "nuke-city", UnitID: "weapon", CityID: "city"}}}
	if err := foldNativeNuclearJournal(&s, launch); err != nil {
		t.Fatal(err)
	}
	if !s.HasLaunchedNukes {
		t.Fatal("accepted actual launch not retained")
	}
	end := 1
	attempt.Status = "launched"
	attempt.EndedTurn = &end
	fact := launch
	fact.Native = &engine.AIDiplomaticProtocolObservation{NuclearOutcome: &attempt}
	// Own memory is deep-owned; changing the fixture must not mutate its pending.
	before := s.FollowThrough[0].Evidence.Nuclear
	before.Status = "pending"
	before.EndedTurn = nil
	ended := attempt
	ended.Status = "launched"
	ended.EndedTurn = &end
	fact.Native.NuclearOutcome = &ended
	if err := foldNativeNuclearJournal(&s, fact); err != nil {
		t.Fatal(err)
	}
	if s.FollowThrough[0].Evidence.Nuclear.Status != "launched" {
		t.Fatal("actual outcome not consumed")
	}
	raw, _ := json.Marshal(s)
	var loaded NativeDiplomaticState
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s, loaded) {
		t.Fatal("restart changed outcome")
	}
	if err := foldNativeNuclearJournal(&loaded, fact); err == nil {
		t.Fatal("duplicate outcome resurrected pending")
	}
	forged := s
	forged.FollowThrough = nil
	if err := foldNativeNuclearJournal(&forged, fact); err == nil {
		t.Fatal("unbound outcome minted source attempt")
	}
}
