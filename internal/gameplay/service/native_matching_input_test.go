package service

import (
	"compress/gzip"
	"context"
	"io"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// At rev7 the first settler's founding order is queued but not consumed. The
// second settler has an independent ordinary move toward an observed hut.
func TestMatchingTaskFactoryInput(t *testing.T) {
	f, err := os.Open("testdata/native-matching-task.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const actor = "account-8"
	var fullCommand *engine.Command
	var fullEvents []engine.Event
	var fullResult engine.Result
	for _, narrow := range []bool{false, true} {
		state, err := engine.DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		if state.Revision != 7 {
			t.Fatalf("expected staged rev7 match, got revision %d", state.Revision)
		}
		sources := engine.Sources{
			Clock: fixedClock{time.Unix(0, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{},
			VerifyAIEvidence: func(engine.AIEvidenceRequest) error { return nil },
		}
		calls := 0
		chooser := engine.ProjectedNativePolicy(func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
			calls++
			if req.SourceCallback == nil || req.SourceCallback.Callback != engine.NativeSourceCallbackMatchResources || req.OldWork == nil || len(req.OldWork.Data) == 0 {
				t.Fatal("expected matching callback with existing work")
			}
			if (calls == 1) != req.IsNativeSourceReadPlan() {
				t.Fatal("expected one read plan, then one locked submission")
			}
			var in ai.ControllerInput
			if narrow {
				var ok bool
				in, ok = matchingTaskFactoryInput(ctx, actual, req)
				if !ok {
					t.Fatal("ordinary matching reader declined")
				}
				if len(in.Projection.Units) != 1 || in.Projection.Units[0].ID != "settler-8-2" || in.Projection.Units[0].OwnerID != actor || len(in.Projection.Tiles) != 0 {
					t.Fatal("narrow reader did not isolate the owned task unit")
				}
			} else {
				var err error
				in, err = nativeSourceInputFromSnapshot(ctx, actual, req.GameID, actor, req.SourceCallback)
				if err != nil {
					t.Fatal(err)
				}
				if len(in.Projection.Units) < 2 || len(in.Projection.Tiles) == 0 {
					t.Fatal("full reader lacks unrelated observations")
				}
			}
			if task := in.NativeMatchingTask; task == nil || task.GoalTypeID != "GOAL_GOODY_HUT" || task.NextTileID != "tile-12-22" || in.NativeStrategicOpportunity != nil || in.NativeRefuelOpportunity != nil || in.NativeBombardOpportunity != nil {
				t.Fatal("expected plain hut approach", task)
			}
			// The newer actor-event receipt also consumes the owner identity.
			// This checkpoint predates that receipt; check its input here even
			// though the old work format would accept a missing identity.
			if in.Projection.OwnNativeIdentity == nil {
				t.Fatal("missing actor-event owner identity")
			}
			identity, err := engine.NativePlayerIdentityHash(*in.Projection.OwnNativeIdentity)
			if err != nil || identity != req.Cursor.NativeIdentityHash {
				t.Fatal("actor-event owner differs from sealed cursor", err)
			}
			return ai.PlanNativeParticipantFactoryResult(ctx, in, in.NativeProgram, req)
		})
		_, cmd, err := engine.PrepareNativeParticipantSource(ctx, state, actor, chooser.Sources(sources))
		if err != nil || calls != 1 || cmd == nil || cmd.Type != engine.CommandMoveUnit || cmd.AI == nil || len(cmd.AI.Next.Data) == 0 {
			t.Fatalf("plan narrow=%t: calls=%d cmd=%v err=%v", narrow, calls, cmd, err)
		}
		if narrow && !reflect.DeepEqual(fullCommand, cmd) {
			t.Fatal("different matching command or work transition")
		}
		_, events, result, err := engine.ApplyProjectedNativeCommand(ctx, state, *cmd, state.Rules, sources, nil, chooser)
		if err != nil || calls != 2 || len(events) == 0 || result.CommandID != cmd.ID {
			t.Fatalf("apply narrow=%t: calls=%d events=%d result=%v err=%v", narrow, calls, len(events), result, err)
		}
		// Applying the second order drains the queued founding before the move.
		observations := events[len(events)-1].AIObservations
		if observations == nil || len(observations.PhysicalBodies) != 2 || observations.PhysicalBodies[0].CommandType != engine.CommandFoundCity || observations.PhysicalBodies[1].CommandID != cmd.ID {
			t.Fatal("expected observer facts for the founding and the matched move")
		}
		if !narrow {
			fullCommand, fullEvents, fullResult = cmd, events, result
		} else if !reflect.DeepEqual(fullEvents, events) || !reflect.DeepEqual(fullResult, result) {
			t.Fatal("different ordered events or result")
		}
	}
}
