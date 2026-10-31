package ai

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

func TestNativeParticipantFactoryMissingContextFailsClosed(t *testing.T) {
	factory := NewNativeParticipantProgressFactory(nil, ControllerInput{}, nil)
	if _, err := factory(engine.NativeParticipantProgressRequest{}); err == nil {
		t.Fatal("missing source factory context admitted request")
	}
}
