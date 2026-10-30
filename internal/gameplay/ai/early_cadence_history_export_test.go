package ai

import (
	"bytes"
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Test-only exports let external tests use the REAL service history adapter
// (service imports ai), without a production ai -> service dependency or cycle.
func EarlyCadenceHistoryTestFixture(t *testing.T) (engine.State, *rules.OriginalAIProgram, engine.Sources) {
	t.Helper()
	state, program := earlyCadenceJournalFixture(t)
	// Fixed source scenario76 after explicit fresh history activation, not a legacy
	// migration or an assertion that this fixture simulated constructor interleaving.
	state.Phase.Turn = 76
	raw, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.ReplaceAll(raw, []byte(`"own"`), []byte(`"account-7"`))
	raw = bytes.ReplaceAll(raw, []byte(`"enemy"`), []byte(`"account-8"`))
	state, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	return state, program, earlyCadenceSources()
}
func EarlyCadenceHistoryTestFacts(ctx context.Context, input ControllerInput) (EarlyCadenceFacts, error) {
	facts := strategicPolicyFacts()
	facts.ViewerID = input.Projection.ViewerPlayerID
	facts.Round = int64(input.Projection.Turn)
	return BindEarlyCadenceFacts(ctx, input, facts)
}
