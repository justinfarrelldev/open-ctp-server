package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestOwnedFiscalZeroMissingFieldDoesNotBecomeZeroQuote(t *testing.T) {
	state, _ := ownedFiscalFixture(t)
	program, _ := fiscalPolicyProgram(t)
	strategy, _ := program.Strategy("BASE", []string{"ZERO"})
	policy, err := CompileOriginalFiscalPolicy(context.Background(), program, strategy)
	if err != nil {
		t.Fatal(err)
	}
	state = fiscalApply(t, state, engine.CommandSetPublicWorksRate, []byte(`{"public_works_percent":58}`))
	in := ownedRallyPassInput(t, state)
	for i := range in.Projection.LegalActions {
		action := &in.Projection.LegalActions[i]
		if action.Command == engine.CommandSetPublicWorksRate && action.TargetID == "0" {
			action.Payload = []byte(`{"unrelated":99}`)
		}
	}
	if _, err := PlanOwnedFiscalRates(context.Background(), in, policy); err == nil {
		t.Fatal("missing named source payload percentage defaulted to zero")
	}
}
func TestOriginalFiscalMissingInvalidSourceFieldsNeverBecomeDefaults(t *testing.T) {
	for _, body := range []string{`BASE { SciencePercent 50 }`, `BASE { PublicWorksPercent 30 }`, `BASE { PublicWorksPercent -1 SciencePercent 50 }`, `BASE { PublicWorksPercent 30 SciencePercent 101 }`} {
		files := originalPolicyTestFiles()
		files["strategies.txt"] = []byte(body)
		catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
		if err != nil {
			t.Fatal(err)
		}
		program, err := rules.NewOriginalAIProgram(catalog)
		if err != nil {
			t.Fatal(err)
		}
		strategy, _ := program.Strategy("BASE", nil)
		if _, err := CompileOriginalFiscalPolicy(context.Background(), program, strategy); err == nil {
			t.Fatal("source absent/uninitialized/out-of-range fiscal value became valid zero")
		}
	}
	percent := 58
	sourceDouble := float64(percent) / 100
	truncated := int(sourceDouble * 100)
	if truncated != 57 {
		t.Fatal("source binary64 truncation fixture changed", truncated)
	}
}

func TestOwnedFiscalUnknownCurrentCapAdvertisementAndForeignAuthority(t *testing.T) {
	for _, kind := range []string{"current", "cap", "advertisement", "quote", "foreign-policy"} {
		t.Run(kind, func(t *testing.T) {
			state, policy := ownedFiscalFixture(t)
			state = fiscalApply(t, state, engine.CommandSetPublicWorksRate, []byte(`{"public_works_percent":58}`))
			in := ownedRallyPassInput(t, state)
			switch kind {
			case "current":
				in.Projection.Diplomacy.FiscalRates.SciencePercent = nil
			case "cap":
				in.Projection.Diplomacy.FiscalRates.MaxSciencePercent = nil
			case "advertisement":
				in.Projection.LegalActions = nil
			case "quote":
				in.Projection.Diplomacy.FiscalRates.Revision++
			case "foreign-policy":
				copy := *policy
				copy.hash = "foreign"
				policy = &copy
			}
			step, err := PlanOwnedFiscalRates(context.Background(), in, policy)
			if kind == "quote" || kind == "foreign-policy" {
				if err == nil {
					t.Fatal("stale/foreign fiscal authority accepted")
				}
			} else if err != nil || step.Known || step.Command != nil {
				t.Fatal("missing current/native cap/ordinary action guessed", err)
			}
		})
	}
	// The earlier PW callback is independently decidable before missing science.
	state, policy := ownedFiscalFixture(t)
	in := ownedRallyPassInput(t, state)
	in.Projection.Diplomacy.FiscalRates.MaxSciencePercent = nil
	step, err := PlanOwnedFiscalRates(context.Background(), in, policy)
	if err != nil || !step.Known || step.Command == nil || step.Command.Type != engine.CommandSetPublicWorksRate {
		t.Fatal("later unknown science getter blocked preceding known source callback", step, err)
	}
}
