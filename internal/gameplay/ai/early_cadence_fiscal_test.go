package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestEarlyCadenceEarlierPWIsIndependentOfUnknownLaterScience(t *testing.T) {
	ctx := context.Background()
	state, program, command, event, result := earlyCadencePendingFixture(t)
	in := ownedRallyPassInput(t, state)
	outcome, err := EarlyCadenceOutcomeFromBody(ctx, in, command, event, result)
	if err != nil {
		t.Fatal(err)
	}
	in.Projection.Diplomacy.FiscalRates.SciencePercent = nil
	in.Projection.Diplomacy.FiscalRates.MaxSciencePercent = nil
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{outcome}})
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandSetPublicWorksRate {
		t.Fatal("unknown later science suppressed earlier PW", step, err)
	}
	if in.Projection.Diplomacy.FiscalRates.SciencePercent != nil || in.Projection.Diplomacy.FiscalRates.MaxSciencePercent != nil {
		t.Fatal("planning invented later science facts")
	}
}
func TestEarlyCadenceCompletedPWIsNeverRewoundByLaterExternalPWChange(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	state, _, outcome := runEarlyCadenceBodies(t, state, program, true, engine.CommandSetPublicWorksRate)
	next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-later-pw-change", ActorPlayerID: "own", Type: engine.CommandSetPublicWorksRate, Payload: []byte(`{"public_works_percent":0}`)}, state.Rules, earlyCadenceSources())
	if err != nil {
		t.Fatal(err)
	}
	state = earlyCadenceRestart(t, next)
	in := ownedRallyPassInput(t, state)
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{*outcome}})
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandSetScienceRate {
		t.Fatal("source completed PW rewound from current changed scalar", step, err)
	}
	if *in.Projection.Diplomacy.FiscalRates.PublicWorksPercent != 0 {
		t.Fatal("source isolation changed actual quote")
	}
	// Current earlier-PW knowledge is irrelevant to the SCI callback too.
	in.Projection.Diplomacy.FiscalRates.PublicWorksPercent = nil
	step, err = PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{*outcome}})
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandSetScienceRate {
		t.Fatal("missing earlier-PW knowledge suppressed current science", step, err)
	}
}

func TestEarlyScienceZeroRequestIndependentOfUnknownCap(t *testing.T) {
	state, _ := ownedFiscalFixture(t)
	state = fiscalApply(t, state, engine.CommandSetScienceRate, []byte(`{"science_percent":50}`))
	in := ownedRallyPassInput(t, state)
	in.Projection.Diplomacy.FiscalRates.MaxSciencePercent = nil
	zero := 0
	known, c, err := planEarlyCadenceFiscal(context.Background(), in, EarlyCadenceScience, earlyCadencePolicy{Science: &zero})
	if err != nil || !known || c == nil || string(c.Payload) != `{"science_percent":0}` {
		t.Fatal(known, c, err)
	}
}
