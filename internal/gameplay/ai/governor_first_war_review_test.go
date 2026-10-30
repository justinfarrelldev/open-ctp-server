package ai

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"strings"
	"testing"
)

func TestFirstWarBusyQueueNeedsExactReplacementQuoteAndSafeNoChoiceDoesNotClear(t *testing.T) {
	for _, kind := range []string{"missing-quote", "stale-quote", "no-choice", "unadvertised"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			state, batch, ledger := firstWarCityPassBirth(t)
			in := batch.Input()
			facts := normalCityPassFacts(in, "Z")
			if kind != "missing-quote" && kind != "no-choice" {
				options, err := engine.InspectProductionReplacement(state, "Z", "own", true)
				if err != nil {
					t.Fatal(err)
				}
				facts.Replacement = &GovernorReplacementQuote{Identity: in.Identity(), Revision: in.Projection.Revision, Turn: in.Projection.Turn, CityID: "Z", Options: options}
				if kind == "stale-quote" {
					facts.Replacement.Revision--
				} else {
					facts.Replacement.Options.Items = nil
				}
			}
			if kind == "no-choice" {
				facts.Build.Full = true
			}
			before, _ := json.Marshal(state)
			step, err := NextFirstWarGovernorBuild(ctx, in, *ledger, facts, "safe-war-body")
			if kind == "stale-quote" {
				if err == nil {
					t.Fatal("stale first-war replacement quote authorized destructive edit")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if step.Command != nil || len(step.Ledger.Requests) != 0 {
				t.Fatal("unsupported/missing/unavailable war choice issued or credited a destructive clear")
			}
			if kind == "missing-quote" {
				if step.Known || len(step.Ledger.CityPass.Visits) != 0 {
					t.Fatal("missing cleared-state eligibility treated as known skip/success")
				}
			} else {
				if !step.Known || len(step.Ledger.CityPass.Visits) != 1 {
					t.Fatal("safe unavailable first-war branch failed to record one non-inserting city")
				}
				work, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &step.Ledger)
				if err != nil || work == nil {
					t.Fatal("first-war no-insertion branch lacks exact reexecuted work transition", err)
				}
			}
			after, _ := json.Marshal(state)
			if string(before) != string(after) {
				t.Fatal("source first-war probe mutated actual queue/shields")
			}
		})
	}
}
func TestFirstWarBoundaryCannotBeUnknownFalseStaleOrRebound(t *testing.T) {
	ctx := context.Background()
	_, batch, ledger := firstWarCityPassBirth(t)
	in := batch.Input()
	for _, kind := range []string{"unknown", "older-war", "foreign", "turn", "revision", "false-output"} {
		t.Run(kind, func(t *testing.T) {
			copy, err := cloneGovernorBuildLedger(*ledger)
			if err != nil {
				t.Fatal(err)
			}
			boundary := copy.CityPass.WarBoundary
			switch kind {
			case "unknown":
				boundary.Facts.Clocks[0].Duration = nil
			case "older-war":
				old := int64(2)
				boundary.Facts.Clocks[0].Duration = &old
			case "foreign":
				boundary.Identity.PlayerID = "foreign"
			case "turn":
				boundary.Turn--
			case "revision":
				boundary.Revision--
			case "false-output":
				boundary.FirstTurn.Value = false
			}
			if err := validateGovernorBuildLedger(ctx, in, copy); err == nil {
				t.Fatal("first-war saved semantics accepted unknown/false/unbound timing")
			}
		})
	}
	changed, err := cloneGovernorBuildLedger(*ledger)
	if err != nil {
		t.Fatal(err)
	}
	changed.CityPass.WarBoundary.Facts.SelfOrdinal = 3
	if _, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &changed); err == nil {
		t.Fatal("valid true but different source treaty roster rebound saved destructive phase")
	}
	_, _, normal := normalCityPassBirth(t)
	raw, _ := json.Marshal(normal)
	if strings.Contains(string(raw), "war_boundary") || strings.Contains(string(raw), "replacement") {
		t.Fatal("normal/legacy city pass acquired destructive war metadata")
	}
}
