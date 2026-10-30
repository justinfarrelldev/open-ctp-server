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

func TestSchedulerActualQueuedFoundingNeedsExactBodyResultBeforeSuccessOrFailure(t *testing.T) {
	for _, mode := range []string{"simultaneous", "hybrid"} {
		for _, interference := range []string{"none", "different-founder", "original-disbanded-different-founder"} {
			t.Run(mode+"/"+interference, func(t *testing.T) {
				ctx := context.Background()
				state, p := schedulerRuntimeFixture(t)
				state.Phase.Mode = mode
				state.Units[0].TileID = "t2-2"
				if interference != "none" {
					other := state.Units[0]
					other.ID = "aaa-other-settler"
					other.TileID = "t1-2"
					state.Units = append(state.Units, other)
				}
				in := ownedRallyPassInput(t, state)
				batch, err := NewControllerWorkBatch(ctx, in)
				if err != nil {
					t.Fatal(err)
				}
				if err := InitializeSettlementRuntimeHistory(ctx, batch); err != nil {
					t.Fatal(err)
				}
				step, err := StepSettlementScheduler(ctx, batch.Input(), p)
				if err != nil || step.Command == nil || step.Command.Type != engine.CommandFoundCity || step.Runtime.Body.SettlerID != "settler" {
					t.Fatal(step, err)
				}
				transition, err := PrepareSettlementSchedulerCheckpoint(ctx, batch.Input(), p, step.Runtime)
				if err != nil {
					t.Fatal(err)
				}
				if err := batch.Append(ctx, transition); err != nil {
					t.Fatal(err)
				}
				work, err := batch.Checkpoint(ctx)
				if err != nil {
					t.Fatal(err)
				}
				sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("queued-settlement"), RNG: noSettlementCheckpointRNG{}}
				history := &schedulerActualHistory{}
				if interference == "original-disbanded-different-founder" {
					applySchedulerActual(t, &state, &Candidate{Type: engine.CommandDisband, Payload: []byte(`{"unit_id":"settler"}`)}, nil, sources, history, "earlier-actual-disband")
				}
				if interference != "none" {
					// Resolver orders by actual unit ID then receipt sequence. The earlier
					// moving founder starts farther away so native matching chooses settler,
					// yet its real move/found bodies execute first during resolution.
					applySchedulerActual(t, &state, &Candidate{Type: engine.CommandMoveUnit, Payload: []byte(`{"unit_id":"aaa-other-settler","path":["t2-2"]}`)}, nil, sources, history, "earlier-other-move")
					payload, _ := json.Marshal(engine.FoundCityPayload{UnitID: "aaa-other-settler", CityID: step.Runtime.Body.CityID, Name: "Different founder"})
					applySchedulerActual(t, &state, &Candidate{Type: engine.CommandFoundCity, Payload: payload}, nil, sources, history, "earlier-other-founder")
				}
				applySchedulerActual(t, &state, step.Command, work, sources, history, step.CommandID)
				current := ownedRallyPassInput(t, state)
				pending, err := PlanSettlementSchedulerCommand(ctx, current, p, schedulerHistoryReader{history: history, input: current})
				if err != nil || pending.Known || pending.Finished || pending.Runtime == nil || pending.Runtime.Body == nil || pending.Runtime.Body.Rejections == nil || len(pending.Runtime.Schedule.Allocation.Committed) == 0 {
					t.Fatalf("queued proposal became completed body: %+v/%v", pending, err)
				}
				// TEST-ONLY overall-parent resolution boundary for the isolated queued body.
				// This does not certify every native family/production controller phase.
				applySchedulerActual(t, &state, &Candidate{Type: engine.CommandRoundComplete, Payload: []byte(`{}`)}, nil, sources, history, "close-own")
				next, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "close-enemy", ActorPlayerID: "enemy", Type: engine.CommandRoundComplete, Payload: []byte(`{}`)}, state.Rules, sources)
				if err != nil {
					t.Fatal(err)
				}
				recordSchedulerActual(history, ownedRallyPassInput(t, next), events)
				raw, err := engine.CanonicalStateJSON(next)
				if err != nil {
					t.Fatal(err)
				}
				state, err = engine.DecodeCanonicalStateJSON(raw)
				if err != nil {
					t.Fatal(err)
				}
				current = ownedRallyPassInput(t, state)
				checked, err := NewControllerWorkBatch(ctx, current)
				if err != nil {
					t.Fatal(err)
				}
				reader := schedulerHistoryReader{history: history, input: current}
				if err := DrainSettlementRuntimeHistory(ctx, checked, reader); err != nil {
					t.Fatal(err)
				}
				if err := drainSchedulerFoundingRejections(ctx, checked, p, reader); err != nil {
					t.Fatal(err)
				}
				body, err := SettlementSchedulerFromWork(ctx, checked.Input(), p)
				if err != nil {
					t.Fatal(err)
				}
				frame, err := prepareSchedulerTaskFrame(ctx, checked.Input())
				if err != nil {
					t.Fatal(err)
				}
				_, outcome, known, err := advanceSchedulerTask(ctx, checked.Input(), p, body, frame)
				want := retail.TaskComplete
				if interference != "none" {
					want = retail.TaskFailed
				}
				if err != nil || !known || outcome == nil || outcome.Status != want {
					t.Fatalf("actual exact original body status=%+v want%v: %v", outcome, want, err)
				}
				resolved, err := PlanSettlementSchedulerCommand(ctx, current, p, schedulerHistoryReader{history: history, input: current})
				if err != nil || !resolved.Known || !resolved.Finished || resolved.Command != nil || resolved.Runtime.Body != nil {
					t.Fatalf("actual queued body result unresolved: %+v/%v", resolved, err)
				}
				goal := resolved.Runtime.Schedule.Input.Goals[0]
				if interference == "none" && !goal.Complete {
					t.Fatal("exact actual consumed founding did not complete native goal")
				}
				// A later native task may independently observe an already-satisfied city
				// goal. It must NEVER relabel the original queued body as successful: the
				// exact original outcome above is FAILED from its actual rejection record.

			})
		}
	}
}
