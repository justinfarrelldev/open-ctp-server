package service

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestDirectorPassOwnerHeader(t *testing.T) {
	s := readCompressedNativeFixture(t, "testdata/native-matching-task.json.gz")
	ctx := context.Background()
	actor := "account-8"
	sources := engine.Sources{Clock: fixedClock{time.Unix(0, 0)}, IDs: &fixedIDs{}, RNG: fixedRNG{}, VerifyAIEvidence: func(engine.AIEvidenceRequest) error { return nil }}
	entered := false
	for i := 0; i < 5; i++ {
		cold := projectedNativePolicy(ctx, s)
		chooser := engine.ProjectedNativePolicy(func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
			if req.SourceCallback == nil || req.SourceCallback.Callback != engine.NativeSourceCallbackPlayerEnd {
				return cold(actual, req)
			}
			entered = true
			return compareCountryEnd(t, actual, req)
		})
		_, cmd, err := engine.PrepareNativeParticipantSource(ctx, s, actor, chooser.Sources(sources))
		if err != nil || cmd == nil {
			t.Fatalf("rev %d: %v cmd=%v", s.Revision, err, cmd)
		}
		if entered {
			if cmd.Type != engine.CommandPass || cmd.AI == nil || len(cmd.AI.Next.Data) == 0 {
				t.Fatal("missing ordinary pass/work", cmd)
			}
			return
		}
		s, _, _, err = engine.ApplyProjectedNativeCommand(ctx, s, *cmd, s.Rules, sources, nil, chooser)
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("did not enter Director pass")
}

func compareCountryEnd(t *testing.T, s engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
	t.Helper()
	ctx := context.Background()
	actor := req.Cursor.PlayerID
	full, e := nativeSourceInputFromSnapshot(ctx, s, req.GameID, actor, req.SourceCallback)
	if e != nil {
		t.Fatal(e)
	}
	in, ok := countryHeaderFactoryInput(ctx, s, req)
	if !ok || len(in.Projection.Tiles)+len(in.Projection.Units)+len(in.Projection.Cities)+len(in.Projection.LegalActions) != 0 {
		t.Fatal("expected only director pass owner header")
	}
	want, e := ai.PlanNativeParticipantFactoryResult(ctx, full, full.NativeProgram, req)
	if e != nil {
		t.Fatal(e)
	}
	got, e := ai.PlanNativeParticipantFactoryResult(ctx, in, in.NativeProgram, req)
	if e != nil || !reflect.DeepEqual(want, got) {
		t.Fatal("different ordinary pass", e)
	}
	return got, e
}
