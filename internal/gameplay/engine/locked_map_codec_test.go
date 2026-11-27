package engine_test

import (
	"context"
	"errors"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestCapturedMapCodecChangeDeclinesBeforeChooser(t *testing.T) {
	calls, fallback := 0, 0
	stop := errors.New("legacy Map factory")
	sources := engine.WithLockedMapProjector(engine.Sources{}, visibility.LockedMapProjector(), func(v visibility.LockedMapView, h engine.LockedNativeDecisionInput) (engine.NativeParticipantMapAnalysis, error) {
		calls++
		return ai.ChooseLockedMap(v, h)
	})
	root, actor, sources := engine.PG97MapCodecSources(t, ai.ChooseLockedNativeIntent, sources)
	sources.PrepareNativePolicyResult = func(_ engine.State, r engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
		if r.SourceCallback.Callback != engine.NativeSourceCallbackMapAnalysis {
			t.Fatalf("unexpected fallback: %v", r.SourceCallback)
		}
		fallback++
		return nil, stop
	}
	_, cmd, err := engine.PrepareNativeParticipantSource(context.Background(), root, actor, sources)
	if calls != 0 || fallback != 1 || cmd != nil || !errors.Is(err, stop) {
		t.Fatalf("Map chooser=%d fallback=%d cmd=%v err=%v", calls, fallback, cmd, err)
	}
}
