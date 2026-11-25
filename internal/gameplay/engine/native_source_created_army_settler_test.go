package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeCreatedArmySettlerNeedsNoEscortForHuman(t *testing.T) {
	state := State{Players: []Player{{ID: "founder-owner", Controller: ControllerHuman}}}
	settler := &rules.RuntimeNativeUnitSettlement{Land: true}
	if err := nativeCreatedArmyEscortAdmission(context.Background(), state, "founder-owner", settler, nil); err != nil {
		t.Fatalf("human settler should register without an AI escort: %v", err)
	}
	state.Players[0].Controller = ControllerAI
	if err := nativeCreatedArmyEscortAdmission(context.Background(), state, "founder-owner", settler, nil); err == nil {
		t.Fatal("missing AI war and escort facts were mistaken for known peace")
	}
}
