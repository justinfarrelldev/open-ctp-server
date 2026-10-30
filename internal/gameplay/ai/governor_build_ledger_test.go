package ai

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func governorLedgerFacts() retail.CityBuildInput {
	return retail.CityBuildInput{Inventory: retail.GovernorDemandInput{Units: []retail.GovernorUnit{{ID: "U0", ShieldCost: 5}, {ID: "U1", ShieldCost: 10}}}, City: retail.GovernorBuildContext{Robot: true, AdjacentOcean: true, Availability: []retail.BuildAvailability{{ID: "U0", Player: true, City: true}, {ID: "U1", Player: true, City: true}}}, Buildings: []retail.BuildAvailability{{ID: "B0"}, {ID: "B1"}}, Wonders: []retail.BuildAvailability{{ID: "W0"}}}
}
func governorLedgerDemand() retail.GovernorDemand {
	d := retail.GovernorDemand{}
	d.Roles[retail.RoleAir] = retail.UnitRoleDemand{BestID: "U1", Desired: 2}
	d.Roles[retail.RoleDefense] = retail.UnitRoleDemand{BestID: "U0", Desired: 5}
	return d
}
func actualProductionPage(input ControllerInput, from ProductionHistoryCursor, events []engine.Event) ProductionHistoryPage {
	page := ProductionHistoryPage{Schema: ProductionHistoryPageVersion, GameID: input.GameID, PlayerID: input.Projection.ViewerPlayerID, RulesHash: input.RulesHash, CatalogHash: input.CatalogHash, From: from, ThroughSequence: input.EventSequence, Next: ProductionHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}, Complete: true, Production: []ProductionHistoryEntry{}}
	for _, event := range events {
		if event.AIObservations == nil {
			continue
		}
		ordinal := 0
		for _, fact := range event.AIObservations.Production {
			if fact.PlayerID != page.PlayerID {
				continue
			}
			fact.Ordinal = ordinal
			ordinal++
			page.Production = append(page.Production, ProductionHistoryEntry{Sequence: event.Sequence, Revision: input.Projection.Revision, Observation: fact})
		}
	}
	return page
}

// FillEmptyBuildQueues: Defense deficit25 beats Air20. ONLY after its accepted
// U0 insertion, Defense drops to20 and native first-role tie gives Air/U1 next.
func TestGovernorBuildLedgerActualAcceptedRolesReplayRestartAndOneOrdinaryCAS(t *testing.T) {
	ctx := context.Background()
	state, policy := ownedGovernorBuildFixture(t)
	state.Tiles = append(state.Tiles, engine.Tile{ID: "second-home", X: 3, Terrain: engine.TerrainPlains, Open: true})
	state.Cities = append(state.Cities, engine.City{ID: "second", OwnerID: "own", TileID: "second-home", Population: 1, Happiness: 100})
	in := ownedRallyPassInput(t, state)
	ledger, err := BeginGovernorBuildLedger(ctx, in, governorLedgerDemand())
	if err != nil {
		t.Fatal(err)
	}
	facts := governorLedgerFacts()
	facts.Demand, err = ledger.Demand()
	if err != nil {
		t.Fatal(err)
	}
	choice, err := policy.ChooseCityBuild(facts, retail.CityRanks{Production: .5})
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := TrackGovernorBuildRequest(ctx, in, *ledger, "city", "native-build-1", choice)
	if err != nil {
		t.Fatal(err)
	}
	demand, err := proposal.Demand()
	if err != nil || demand.Roles[retail.RoleDefense].Desired != 5 {
		t.Fatal("planned choice prematurely consumed native desired count")
	}
	commandStep, err := PlanOwnedGovernorProduction(ctx, in, "city", choice)
	if err != nil {
		t.Fatal(err)
	}
	work, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &proposal)
	if err != nil {
		t.Fatal(err)
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("build-ledger"), RNG: noSettlementCheckpointRNG{}}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "native-build-1", ActorPlayerID: "own", Type: commandStep.Command.Type, Payload: commandStep.Command.Payload, AI: work}
	bad := command
	bad.Payload = []byte(`{}`)
	if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil {
		t.Fatal("failed insertion advanced source demand/work")
	}
	next, events, _, err := engine.Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
		t.Fatal("stale queue/work CAS inserted twice")
	}
	raw, _ := engine.CanonicalStateJSON(next)
	state, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	in = ownedRallyPassInput(t, state)
	ledger, err = GovernorBuildLedgerFromWork(ctx, in)
	if err != nil || ledger == nil {
		t.Fatal("restart lost pending source request", err)
	}
	page := actualProductionPage(in, ledger.Cursor, events)
	consumed, err := ReplayGovernorBuildHistory(ctx, in, *ledger, page)
	if err != nil {
		t.Fatal(err)
	}
	demand, err = consumed.Demand()
	if err != nil || demand.Roles[retail.RoleDefense].Desired != 4 || demand.Roles[retail.RoleAir].Desired != 2 {
		t.Fatal("actual Defense insertion decremented stale/other role", err)
	}
	if _, err := ReplayGovernorBuildHistory(ctx, in, consumed, page); err == nil {
		t.Fatal("same source parent consumed twice")
	}
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	replayWork, err := PrepareGovernorBuildLedgerCheckpoint(ctx, batch.Input(), &consumed)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, replayWork); err != nil {
		t.Fatal(err)
	}
	facts.Demand = demand
	choice, err = policy.ChooseCityBuild(facts, retail.CityRanks{Production: .5})
	if err != nil || choice.Choice.Role != retail.RoleAir || choice.Choice.ItemID != "U1" {
		t.Fatal("native post-acceptance role tie chronology changed", err)
	}
	tracked, err := TrackGovernorBuildRequest(ctx, batch.Input(), consumed, "second", "native-build-2", choice)
	if err != nil {
		t.Fatal(err)
	}
	trackWork, err := PrepareGovernorBuildLedgerCheckpoint(ctx, batch.Input(), &tracked)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, trackWork); err != nil {
		t.Fatal(err)
	}
	work, err = batch.Checkpoint(ctx)
	if err != nil || work.ExpectedSequence != in.Work.Sequence || work.Next.Sequence != in.Work.Sequence+1 {
		t.Fatal("pure receipt/request updates consumed more than one actual CAS", err)
	}
	commandStep, err = PlanOwnedGovernorProduction(ctx, in, "second", choice)
	if err != nil || commandStep.Command == nil {
		t.Fatal(err)
	}
	next, events, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "native-build-2", ActorPlayerID: "own", Type: commandStep.Command.Type, Payload: commandStep.Command.Payload, AI: work}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = engine.CanonicalStateJSON(next)
	state, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	in = ownedRallyPassInput(t, state)
	ledger, err = GovernorBuildLedgerFromWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	consumed, err = ReplayGovernorBuildHistory(ctx, in, *ledger, actualProductionPage(in, ledger.Cursor, events))
	if err != nil {
		t.Fatal(err)
	}
	demand, err = consumed.Demand()
	if err != nil || demand.Roles[retail.RoleDefense].Desired != 4 || demand.Roles[retail.RoleAir].Desired != 1 {
		t.Fatal("second actual insertion did not debit its own exact source role", err)
	}
	work, err = PrepareGovernorBuildLedgerCheckpoint(ctx, in, &consumed)
	if err != nil {
		t.Fatal(err)
	}
	state, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "native-build-pass", ActorPlayerID: "own", Type: engine.CommandPass, AI: work}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := GovernorBuildLedgerFromWork(ctx, ownedRallyPassInput(t, state))
	if err != nil || restored == nil || len(restored.Receipts) != 2 {
		t.Fatal("terminal ordinary pass lost exact source accepted history", err)
	}
	finalInput := ownedRallyPassInput(t, state)
	clear, err := PrepareGovernorBuildLedgerCheckpoint(ctx, finalInput, nil)
	if err != nil {
		t.Fatal(err)
	}
	draft := finalInput
	draft.Work = &clear.Next
	cleared, err := GovernorBuildLedgerFromWork(ctx, draft)
	if err != nil || cleared != nil {
		t.Fatal("completed ledger did not release component")
	}
	reborn, err := BeginGovernorBuildLedger(ctx, draft, demand)
	if err != nil || reborn.Generation != restored.Generation+1 || reborn.Baseline.Sequence != state.EventSequence {
		t.Fatal("new source phase reused old accepted baseline/generation", err)
	}
	encoded, _ := json.Marshal(restored)
	if len(encoded) == 0 {
		t.Fatal("ledger not serializable")
	}
}
