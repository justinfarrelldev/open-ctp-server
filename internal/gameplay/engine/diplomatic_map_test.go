package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func nativeMapFixture(t *testing.T, units bool) State {
	t.Helper()
	s, _ := diplomaticProtocolFixture(t)
	if units {
		r, _ := runtimeRulesForState(s)
		d := r.Units[0]
		s.Units = []Unit{{ID: "sender", TypeID: d.ID, OwnerID: "player-a", TileID: s.Tiles[0].ID, Domain: d.Domain, Health: 10, MaxHealth: 10, VisibilityRange: 1}}
	}
	s = diplomaticSourceFrameConfiguredFixture(t, s, func(r *rules.RuntimeRules) {
		r.NativeMapSharingVersion = rules.NativeMapSharingVersion
		for n := range r.Units {
			r.Units[n].OriginalClass = &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, VisionStandard: true}
		}
	})
	s.Phase.Mode = turns.ModeSimultaneous
	return applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
}
func acceptNativeMapFixture(t *testing.T, s State) State {
	t.Helper()
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"offer-map"}`)
	return applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"dip:1:2:1","accept":true}`)
}

// Vision::MergeMap248-344: explored receiver + stale sender does NOT replace,
// regardless of newer memory. Unexplored receiver copies stale sender's date.
func TestNativeDiplomaticMapSourceBranchesAndPrivateCityStripping(t *testing.T) {
	s := nativeMapFixture(t, false)
	pop := 99
	s.Fog = []FogObservation{{PlayerID: "player-a", TileID: "tile-a", Turn: 1, Terrain: TerrainForest, CityID: "remembered", CityName: "old", CityPopulation: &pop, CityEffects: []Effect{{ID: "PRIVATE", Kind: EffectProtectFromNukes}}}, {PlayerID: "player-b", TileID: "tile-a", Turn: 0, Terrain: TerrainPlains}, {PlayerID: "player-a", TileID: "tile-b", Turn: 0, Terrain: TerrainForest, CityID: "remembered2", CityName: "old2", CityPopulation: &pop, CityEffects: []Effect{{ID: "PRIVATE", Kind: EffectProtectFromNukes}}}}
	s = acceptNativeMapFixture(t, s)
	found := 0
	for _, m := range s.Fog {
		if m.PlayerID != "player-b" {
			continue
		}
		found++
		if m.TileID == "tile-a" && (m.Terrain != TerrainPlains || m.Turn != 0) {
			t.Fatal("newest-memory merge replaced explored stale receiver", m)
		}
		if m.TileID == "tile-b" && (m.Turn != 0 || m.CityName != "old2" || len(m.CityEffects) != 0) {
			t.Fatal("stale copy refreshed hidden state or leaked private city effects", m)
		}
	}
	if found != 2 {
		t.Fatal("map did not copy unexplored sender memory", s.Fog)
	}
}
func TestNativeDiplomaticMapStandardTemporaryUnitIntelAndActualViewerExpiry(t *testing.T) {
	s := acceptNativeMapFixture(t, nativeMapFixture(t, true))
	sight := MovementSight(s, "player-b", true)
	if sight["tile-a"] {
		t.Fatal("map created ordinary live terrain vision")
	}
	u, _ := unitByID(s, "sender")
	if !MovementUnitVisible(s, "player-b", sight, *u) {
		t.Fatal("source-authorized Standard one-turn intel missing")
	}
	if _, err := NativeMapUnitIntelligenceFor(s, "player-b", u.ID); err != nil {
		t.Fatal(err)
	}
	if err := BeginNativeMapUnitVision(context.Background(), &s, NativeSourceExecutionFrame{}); err == nil {
		t.Fatal("caller minted expiry/source phase")
	}
	runtime, _ := runtimeRulesForState(s)
	if err := enterNativeSourceFrame(&s, NativeSourceStagePlayerBegin, "player-b", runtime); err != nil {
		t.Fatal(err)
	}
	if MovementUnitVisible(s, "player-b", MovementSight(s, "player-b", true), *u) {
		t.Fatal("temporary intel survived next real viewer begin")
	}
}
func TestNativeDiplomaticMapUnitLifetimeCannotReuseGrant(t *testing.T) {
	s := acceptNativeMapFixture(t, nativeMapFixture(t, true))
	u, _ := unitByID(s, "sender")
	copy := *u
	removeUnitAndCargo(&s, u.ID)
	s.Units = append(s.Units, copy)
	if err := NativePhysicalUnitAppended(&s, copy.ID); err != nil {
		t.Fatal(err)
	}
	if MovementUnitVisible(s, "player-b", MovementSight(s, "player-b", true), copy) {
		t.Fatal("same-ID replacement revived map intel")
	}
}

func TestNativeDiplomaticMapIntelOwnedRestartAndNoProbeMint(t *testing.T) {
	s := acceptNativeMapFixture(t, nativeMapFixture(t, true))
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NativeMapUnitIntelligenceFor(loaded, "player-b", "sender"); err != nil {
		t.Fatal("restart lost legitimate intel", err)
	}
	clone, err := canonicalClone(loaded)
	if err != nil {
		t.Fatal(err)
	}
	invalidateNativeMapUnit(&clone, "sender")
	if _, err := NativeMapUnitIntelligenceFor(loaded, "player-b", "sender"); err != nil {
		t.Fatal("clone mutated original grant", err)
	}

	// Real nested planning probe cannot create a transferable intel grant.
	proposal := DiplomaticProposal{FromPlayerID: "player-a", ToPlayerID: "player-b"}
	clone.NativeSourcePreflight = true
	if err := enactNativeMapTerm(&clone, proposal, DiplomaticTerm{Kind: "offer-map"}); err == nil {
		t.Fatal("probe minted map intel")
	}
}

func TestNativeDiplomaticMapOwnerTypeAwayBackInvalidatesBeforeSnapshotEquality(t *testing.T) {
	for _, change := range []string{"owner", "type"} {
		t.Run(change, func(t *testing.T) {
			s := acceptNativeMapFixture(t, nativeMapFixture(t, true))
			u, _ := unitByID(s, "sender")
			before := *u
			if change == "owner" {
				u.OwnerID = "player-b"
			} else {
				u.TypeID = "other-type"
			}
			if err := NativePhysicalUnitMutated(&s, before); err != nil {
				t.Fatal(err)
			}
			middle := *u
			u.OwnerID, u.TypeID = before.OwnerID, before.TypeID
			if err := NativePhysicalUnitMutated(&s, middle); err != nil {
				t.Fatal(err)
			}
			if _, err := NativeMapUnitIntelligenceFor(s, "player-b", "sender"); err == nil {
				t.Fatal("same final object laundered lost lifetime")
			}
		})
	}
}

func TestNativeDiplomaticMapIntelUsesCurrentPublicPositionNotHiddenCellRefresh(t *testing.T) {
	s := acceptNativeMapFixture(t, nativeMapFixture(t, true))
	u, _ := unitByID(s, "sender")
	before := *u
	u.TileID = "tile-b"
	if err := NativePhysicalUnitMutated(&s, before); err != nil {
		t.Fatal(err)
	}
	facts := NativeMapUnitIntelligenceForViewer(s, "player-b")
	if facts["sender"].X != 1 {
		t.Fatal("temporary Standard unit lost actual current position", facts)
	}
	for _, m := range s.Fog {
		if m.PlayerID == "player-b" && m.TileID == "tile-b" && m.Terrain != TerrainForest {
			t.Fatal("hidden terrain refreshed from moving intel", m)
		}
	}
}

func TestNativeDiplomaticMapPublicOverlaySnapshotNeverTransfersPrivateTimer(t *testing.T) {
	s := nativeMapFixture(t, false)
	runtime, _ := runtimeRulesForState(s)
	if len(runtime.TerrainImprovements) == 0 {
		t.Fatal("fixture needs a pinned improvement")
	}
	id := runtime.TerrainImprovements[0].ID
	s.Fog = []FogObservation{{PlayerID: "player-a", TileID: "tile-a", Turn: 0, Terrain: TerrainPlains, Inspection: &TileInspection{Overlays: []ObservedOverlay{{Kind: "improvement", ImprovementID: id, Remaining: 99}}}}}
	s = acceptNativeMapFixture(t, s)
	for _, m := range s.Fog {
		if m.PlayerID == "player-b" {
			if m.Inspection != nil || m.MapOverlays == nil || len(m.MapOverlays.Overlays) != 1 || m.MapOverlays.Overlays[0].Complete {
				t.Fatal("private timer leaked or unfinished became completed", m)
			}
			return
		}
	}
	t.Fatal("missing public map overlay observation")
}
