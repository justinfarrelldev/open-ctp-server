package visibility

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestRoutePreviewKnownSourceMasksRoadsDeepWaterAndOwnCityAreNotDomainFallback(t *testing.T) {
	for _, mode := range []string{"blocked-ocean", "all-boats-deep-water", "own-city", "land-road"} {
		t.Run(mode, func(t *testing.T) {
			p := routePreviewProjection()
			p.Units[0].TypeID = "record"
			p.Units[0].Domain = engine.DomainLand
			movement := rules.NativeMoveShallowWater
			if mode == "land-road" {
				movement = rules.NativeMoveLand
			}
			p.Rules.NativeConnectivity = &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion}
			p.Rules.Units = []rules.RuntimeUnitDefinition{{ID: "record", Movement: 100, Mobility: &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: movement}}}
			p.Tiles = p.Tiles[:3]
			for i := range p.Tiles {
				p.Tiles[i].X = i
				p.Tiles[i].Y = 1
				p.Tiles[i].ID = []string{"0,1", "1,1", "2,1"}[i]
				p.Tiles[i].Planning.SourceMovement = &rules.SourceMovementCell{Movement: rules.NativeMoveShallowWater}
			}
			target := p.Tiles[2].Planning.SourceMovement
			target.Movement = rules.NativeMoveSea
			target.AllBoatsDeepWater = mode == "all-boats-deep-water"
			target.OwnCity = mode == "own-city"
			if mode == "land-road" {
				for i := range p.Tiles {
					p.Tiles[i].Planning.SourceMovement.Road = true
				}
			}
			q := RoutePreviewRequest{UnitID: "warrior", TargetX: 2, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
			result, err := PreviewMovementRoute(context.Background(), p, q)
			want := "complete"
			if mode == "blocked-ocean" {
				want = "blocked"
			}
			if err != nil || result == nil || result.Status != want {
				t.Fatal("raw source permissions reconstructed from Domain", mode, result, err)
			}
			if want == "complete" && len(result.Legs) != 2 {
				t.Fatal("source path legs missing", result)
			}
		})
	}
}

func TestRoutePreviewNativeRosterBindingAndExactCompleteMembership(t *testing.T) {
	for _, variant := range []string{"complete", "missing-unit-mirror", "missing-army-member", "stale", "foreign-owner", "duplicate-group", "overlapping-group", "empty-unit-id", "empty-other-group", "unknown-other-member"} {
		t.Run(variant, func(t *testing.T) {
			p := routePreviewProjection()
			p.Rules.NativeArmyRosterVersion = rules.NativeArmyRosterVersion
			p.Units[0].ArmyID = "group"
			second := p.Units[0]
			second.ID = "second"
			p.Units = append(p.Units, second)
			p.NativePhysicalOrder = &engine.OwnNativePhysicalOrderObservation{Version: rules.NativePhysicalOrderVersion, Revision: p.Revision, Turn: p.Turn, PlayerID: p.ViewerPlayerID, RulesHash: p.Rules.ContentHash, UnitIDs: []string{"warrior", "second"}, Armies: []engine.AIPhysicalArmyFact{{ArmyID: "group", MemberOrderVersion: rules.OriginalArmyMemberOrderVersion, UnitIDs: []string{"warrior", "second"}}}}
			switch variant {
			case "overlapping-group":
				p.NativePhysicalOrder.Armies = append(p.NativePhysicalOrder.Armies, engine.AIPhysicalArmyFact{ArmyID: "other", MemberOrderVersion: rules.OriginalArmyMemberOrderVersion, UnitIDs: []string{"warrior"}})
			case "empty-other-group":
				p.NativePhysicalOrder.Armies = append(p.NativePhysicalOrder.Armies, engine.AIPhysicalArmyFact{MemberOrderVersion: rules.OriginalArmyMemberOrderVersion, UnitIDs: []string{"second"}})
			case "unknown-other-member":
				p.NativePhysicalOrder.Armies = append(p.NativePhysicalOrder.Armies, engine.AIPhysicalArmyFact{ArmyID: "other", MemberOrderVersion: rules.OriginalArmyMemberOrderVersion, UnitIDs: []string{"absent"}})
			case "empty-unit-id":
				p.Units[1].ID = ""
				p.NativePhysicalOrder.UnitIDs[1] = ""
				p.NativePhysicalOrder.Armies[0].UnitIDs[1] = ""

			case "missing-unit-mirror":
				p.Units = p.Units[:1]
			case "missing-army-member":
				p.NativePhysicalOrder.Armies[0].UnitIDs = p.NativePhysicalOrder.Armies[0].UnitIDs[:1]
			case "stale":
				p.NativePhysicalOrder.Revision--
			case "foreign-owner":
				p.NativePhysicalOrder.PlayerID = "foreign"
			case "duplicate-group":
				p.NativePhysicalOrder.Armies = append(p.NativePhysicalOrder.Armies, p.NativePhysicalOrder.Armies[0])
			}
			q := RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
			result, err := PreviewMovementRoute(context.Background(), p, q)
			want := "unavailable"
			if variant == "complete" {
				want = "complete"
			}
			if err != nil || result == nil || result.Status != want {
				t.Fatal("source group binding/completeness lost", variant, result, err)
			}
			if want == "complete" && len(result.MemberIDs) != 2 {
				t.Fatal("source cohort observation truncated", result)
			}
		})
	}
}

func TestRoutePreviewCannotInferSelectedNativeArmyCompletenessFromUnitMirrors(t *testing.T) {
	p := routePreviewProjection()
	p.Rules.NativeArmyRosterVersion = rules.NativeArmyRosterVersion
	p.Units[0].ArmyID = "actual-army"
	q := RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
	result, err := PreviewMovementRoute(context.Background(), p, q)
	if err != nil || result == nil || result.Status != "unavailable" || len(result.Legs) != 0 {
		t.Fatal("missing real owned roster inferred from unit ArmyID", result, err)
	}
}

func TestRoutePreviewSelectedUnknownMovementFactsAreUnavailableNotBlocked(t *testing.T) {
	p := routePreviewProjection()
	p.Rules.NativeConnectivity = &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion}
	q := RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
	result, err := PreviewMovementRoute(context.Background(), p, q)
	if err != nil || result == nil || result.Status != "unavailable" || len(result.Legs) != 0 {
		t.Fatal("unknown selected raw movement facts became a claimed blockade", result, err)
	}
}
