package visibility

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestRoutePreviewRequiresKnownControllerAndRetainsActualTiePolicy(t *testing.T) {
	p := routePreviewProjection()
	q := RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
	if result, err := PreviewMovementRouteForController(context.Background(), p, q, "future-controller"); err == nil || result != nil {
		t.Fatal("unknown controller granted a route/tie policy", result, err)
	}
	for _, controller := range []string{engine.ControllerHuman, engine.ControllerAI} {
		result, err := PreviewMovementRouteForController(context.Background(), p, q, controller)
		if err != nil || result == nil || result.Status != "complete" {
			t.Fatal(controller, result, err)
		}
		expected, err := NewMovementPlanner(p).search(context.Background(), q.UnitID, "4,1", controller == engine.ControllerHuman, true)
		if err != nil {
			t.Fatal(err)
		}
		var actual []string
		for _, leg := range result.Legs {
			actual = append(actual, leg.TileID)
		}
		if !reflect.DeepEqual(actual, expected) {
			t.Fatal("route used another controller's path preference", controller, actual, expected)
		}
	}
}
