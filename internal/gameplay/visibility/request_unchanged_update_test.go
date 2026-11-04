package visibility

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestActualNoopObservationBoundaryReusesUnchangedInspectionOwnership(t *testing.T) {
	// The actual gateway decodes/normalizes canonical storage before recording
	// the pre-command visibility boundary. A raw shorthand fixture is not that
	// boundary (normalization legitimately changes rule/unit defaults).
	raw, err := engine.CanonicalStateJSON(fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	admitted, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	before, err := Update(admitted)
	if err != nil {
		t.Fatal(err)
	}
	after, _, _, err := engine.Apply(before, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "unchanged-noop", ActorPlayerID: "a", Type: engine.CommandNoop, Payload: []byte(`{}`)}, before.Rules, engine.Sources{Clock: topologyClock{}, IDs: &topologyIDs{}, RNG: topologyRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	want, err := Update(after)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UpdateAfterCommand(before, after, engine.CommandNoop)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("complete unchanged observation differs", err)
	}
	if len(got.Fog) == 0 || got.Fog[0].Inspection == nil || got.Fog[0].Inspection != after.Fog[0].Inspection {
		t.Fatal("actual no-op unnecessarily rebuilt unchanged owned observation facts")
	}
	if got.Fog[0].Inspection == before.Fog[0].Inspection {
		t.Fatal("post-command observation borrowed previous canonical boundary")
	}
}

func TestObservationReuseDependsOnActualStateNotCommandClass(t *testing.T) {
	before, err := Update(fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{engine.CommandNoop, engine.CommandSetResearch, engine.CommandSetGovernor, engine.CommandCancelMovementOrder, engine.CommandProposeAgreement, "future-command"} {
		t.Run(kind, func(t *testing.T) {
			// This table tests ONLY observation dependency equivalence, never authorizes
			// these command labels or claims their bodies normally have no consequences.
			after := before
			after.Revision++
			after.EventSequence++
			got, err := UpdateAfterCommand(before, after, kind)
			if err != nil {
				t.Fatal(err)
			}
			want, err := Update(after)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("unchanged dependency response differs", err)
			}
			if got.Fog[0].Inspection != after.Fog[0].Inspection {
				t.Fatal("unchanged inputs recomputed by command label", kind)
			}
			raw, err := engine.CanonicalStateJSON(after)
			if err != nil {
				t.Fatal(err)
			}
			changed, err := engine.DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			changed.Units[0].TileID = "1,0"
			actual, actualErr := UpdateAfterCommand(before, changed, kind)
			expected, expectedErr := Update(changed)
			if (actualErr != nil) != (expectedErr != nil) || actualErr == nil && !reflect.DeepEqual(actual, expected) {
				t.Fatal("label suppressed actual changed sight", kind, actualErr, expectedErr)
			}
			badQueue := after
			badQueue.Cities = append([]engine.City(nil), after.Cities...)
			badQueue.Cities[0].Queue = []engine.ProductionItem{{ID: "invalid", Kind: "invalid", Cost: -1}}
			if _, err := UpdateAfterCommand(before, badQueue, kind); err == nil {
				t.Fatal("reuse waived authoritative final queue validation", kind)
			}
			changed.Tiles[0].Terrain = "invalid-terrain"
			actual, actualErr = UpdateAfterCommand(before, changed, kind)
			expected, expectedErr = Update(changed)
			if (actualErr != nil) != (expectedErr != nil) || actualErr == nil && !reflect.DeepEqual(actual, expected) {
				t.Fatal("label suppressed full changed-world admission", kind)
			}
		})
	}
}
