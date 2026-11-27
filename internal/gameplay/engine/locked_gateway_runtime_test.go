package engine_test

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"testing"
)

func TestCapturedLateRuntimeRefusal(t *testing.T) {
	engine.CheckCapturedLateRuntimeRefusal(t, ai.ChooseLockedNativeIntent, engine.WithLockedMapProjector(engine.Sources{}, visibility.LockedMapProjector(), ai.ChooseLockedMap))
}
