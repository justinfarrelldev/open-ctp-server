package service

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestNativeLockedSourceFactoryRejectsForeignActualSnapshot(t *testing.T) {
	state, _ := nativeLockedSourceFixture(t)
	sources := nativeParticipantSources(context.Background(), state, engine.Sources{})
	for _, kind := range []string{"game", "rules", "revision", "sequence", "work"} {
		actual := state
		control := *state.AIControl
		actual.AIControl = &control
		switch kind {
		case "game":
			actual.AIControl.GameID++
		case "rules":
			actual.Rules.ContentHash = "foreign"
		case "revision":
			actual.Revision++
		case "sequence":
			actual.EventSequence++
		case "work":
			actual.AIControl.Players = []engine.AIPlayerWork{{PlayerID: "account-7", Sequence: 1, ContentHash: "foreign"}}
		}
		request := engine.NativeParticipantProgressRequest{GameID: state.AIControl.GameID, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Turn: state.Phase.Turn, Revision: state.Revision, Sequence: state.EventSequence, Command: engine.Command{ActorPlayerID: "account-7"}}
		if _, err := sources.PrepareNativeParticipantProgress(actual, request); err == nil {
			t.Fatal("foreign actual source snapshot accepted", kind)
		}
	}
}
