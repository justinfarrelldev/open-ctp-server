package ai

import (
	"context"
	"errors"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func governorPendingPage(in ControllerInput, ledger *GovernorBuildLedger) ProductionHistoryPage {
	r := ledger.Requests[0]
	return ProductionHistoryPage{Schema: ProductionHistoryPageVersion, GameID: in.GameID, PlayerID: in.Projection.ViewerPlayerID, RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, From: ledger.Cursor, Next: ProductionHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}, ThroughSequence: in.EventSequence, Complete: true, Production: []ProductionHistoryEntry{{Sequence: in.EventSequence, Revision: in.Projection.Revision, Observation: engine.AIProductionObservation{Ordinal: 0, Turn: in.Projection.Turn, PlayerID: in.Projection.ViewerPlayerID, CityID: r.CityID, CommandID: r.CommandID, EntryID: "city:queue:1", ItemID: r.Item.ID, ItemKind: r.Item.Kind, Cost: r.Item.Cost, Position: 0}}}}
}
func TestGovernorLedgerFallbackDebitsDefenseNotPriorAirAndRetainsSignedDemand(t *testing.T) {
	ctx := context.Background()
	state, _ := ownedGovernorBuildFixture(t)
	program := governorBuildProgram(t, false, false, true)
	active, _ := program.Strategy("BASE", nil)
	policy, err := CompileOriginalGovernorBuildPolicy(ctx, program, active)
	if err != nil {
		t.Fatal(err)
	}
	state.AIControl.CatalogHash = program.ContentHash()
	in := ownedRallyPassInput(t, state)
	base := governorLedgerDemand()
	base.Roles[retail.RoleDefense].Desired = 0
	ledger, err := BeginGovernorBuildLedger(ctx, in, base)
	if err != nil {
		t.Fatal(err)
	}
	facts := governorLedgerFacts()
	facts.Demand = base
	choice, err := policy.ChooseCityBuild(facts, retail.CityRanks{Production: .8})
	if err != nil || !choice.Choice.Fallback || choice.Choice.Role != retail.RoleDefense {
		t.Fatal("native safe fallback role not explicit Defense", err)
	}
	tracked, err := TrackGovernorBuildRequest(ctx, in, *ledger, "city", "fallback-command", choice)
	if err != nil {
		t.Fatal(err)
	}
	in.EventSequence++
	in.Projection.Revision++
	next, err := ReplayGovernorBuildHistory(ctx, in, tracked, governorPendingPage(in, &tracked))
	if err != nil {
		t.Fatal(err)
	}
	demand, err := next.Demand()
	if err != nil || demand.Roles[retail.RoleDefense].Desired != -1 || demand.Roles[retail.RoleAir].Desired != 2 {
		t.Fatal("AI-047 fallback inherited another city's list_num or clamped signed native decrement", err)
	}
}
func TestGovernorLedgerReplayRejectsSubstitutionAndCannotConsumeTwice(t *testing.T) {
	ctx := context.Background()
	for _, kind := range []string{"foreign-actor", "wrong-city", "wrong-item", "wrong-cost", "early-revision", "wrong-role-kind", "duplicate", "wrong-pin"} {
		t.Run(kind, func(t *testing.T) {
			in, ledger := governorLedgerDraft(t)
			in.EventSequence++
			in.Projection.Revision++
			page := governorPendingPage(in, ledger)
			fact := &page.Production[0].Observation
			switch kind {
			case "foreign-actor":
				fact.PlayerID = "foreign"
			case "wrong-city":
				fact.CityID = "other"
			case "wrong-item":
				fact.ItemID = "U1"
			case "wrong-cost":
				fact.Cost++
			case "early-revision":
				page.Production[0].Revision = ledger.Requests[0].Revision
			case "wrong-role-kind":
				fact.ItemKind = engine.ProductionBuilding
			case "duplicate":
				second := page.Production[0]
				second.Observation.Ordinal = 1
				second.Observation.EntryID = "second-entry"
				page.Production = append(page.Production, second)
			case "wrong-pin":
				page.CatalogHash = "foreign"
			}
			if _, err := ReplayGovernorBuildHistory(ctx, in, *ledger, page); err == nil {
				t.Fatal("nonmatching/duplicate/foreign insertion consumed source role")
			}
			demand, _ := ledger.Demand()
			if demand.Roles[retail.RoleDefense].Desired != 5 {
				t.Fatal("rejected receipt mutated caller demand")
			}
		})
	}
}
func TestGovernorLedgerPartialParentKeepsFixedFrontierAndUnknownCommandNoDebit(t *testing.T) {
	ctx := context.Background()
	in, ledger := governorLedgerDraft(t)
	in.EventSequence++
	in.Projection.Revision++
	first := governorPendingPage(in, ledger)
	first.Production[0].Observation.CommandID = "untracked-real-command"
	first.Production[0].Observation.EntryID = "untracked-entry"
	first.Complete = false
	first.Next.ActorOrdinal = 0
	partial, err := ReplayGovernorBuildHistory(ctx, in, *ledger, first)
	if err != nil {
		t.Fatal(err)
	}
	demand, _ := partial.Demand()
	if demand.Roles[retail.RoleDefense].Desired != 5 || len(partial.Receipts) != 0 || !partial.Draining {
		t.Fatal("untracked/partial parent fabricated accepted source insertion")
	}
	second := governorPendingPage(in, ledger)
	second.From = partial.Cursor
	second.Production[0].Observation.Ordinal = 1
	done, err := ReplayGovernorBuildHistory(ctx, in, partial, second)
	if err != nil {
		t.Fatal(err)
	}
	demand, _ = done.Demand()
	if demand.Roles[retail.RoleDefense].Desired != 4 || done.Draining {
		t.Fatal("known partial remainder skipped matching receipt")
	}
	skipped := second
	skipped.Production = nil
	if _, err := ReplayGovernorBuildHistory(ctx, in, partial, skipped); !errors.Is(err, ErrProductionHistoryGap) {
		t.Fatalf("missing known own remainder not explicit gap: %v", err)
	}
	changed := second
	in.EventSequence++
	changed.ThroughSequence++
	changed.Next.Sequence++
	if _, err := ReplayGovernorBuildHistory(ctx, in, partial, changed); err == nil {
		t.Fatal("partial drain changed accepted-build frontier")
	}
}
