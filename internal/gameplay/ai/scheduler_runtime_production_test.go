package ai

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// This source retains ACTUAL ordinary engine event facts with their actual
// accepted revision; it is not a supplied eligibility/status or snapshot replay.
type schedulerActualHistory struct {
	rejections []RejectionHistoryEntry
	entries    []CityHistoryEntry
	reads      int
}

// Binding wrapper models the actor-only read contract, with no access to any
// canonical state, foreign facts, or current own snapshot for event synthesis.
type schedulerHistoryReader struct {
	history *schedulerActualHistory
	input   ControllerInput
}

func (s schedulerHistoryReader) CityObservationHistory(ctx context.Context, game int64, player string, through int64, from CityHistoryCursor, limit int) (CityHistoryPage, error) {
	if err := ctx.Err(); err != nil {
		return CityHistoryPage{}, err
	}
	if game != s.input.GameID || player != s.input.Projection.ViewerPlayerID {
		return CityHistoryPage{}, fmt.Errorf("foreign history request")
	}
	s.history.reads++
	p := settlementPage(s.input, from, CityHistoryCursor{Sequence: through, ActorOrdinal: -1}, true)
	for _, e := range s.history.entries {
		if compareCityHistoryCursor(CityHistoryCursor{Sequence: e.Sequence, ActorOrdinal: e.Observation.Ordinal}, from) > 0 && e.Sequence <= through {
			p.Cities = append(p.Cities, e)
		}
	}
	return p, nil
}

// Source execution outcome sequence is move -> ALREADY_MOVED/preserved goal ->
// real end turn -> same goal birth/new pass -> actual founding -> COMPLETE ->
// real end turn. Every actual command restarts canonical aggregate; rejected
// mechanics/stale work share neither memory nor RNG advancement.
func TestSettlementSchedulerActualMovementFoundingEveryCommandRestartAndCAS(t *testing.T) {
	state, policy := schedulerRuntimeFixture(t)
	runSettlementSchedulerScenario(t, state, policy, []string{engine.CommandMoveUnit, engine.CommandPass, engine.CommandFoundCity, engine.CommandPass})
}
func runSettlementSchedulerScenario(t *testing.T, state engine.State, policy *SettlementRuntimePolicy, want []string) *SchedulerRuntime {
	t.Helper()
	ctx := context.Background()
	history := &schedulerActualHistory{}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("settlement-scheduler"), RNG: noSettlementCheckpointRNG{}}
	kinds := []string{}
	birth := ""
	completed := false
	var lastRuntime *SchedulerRuntime
	var lastSequence uint64
	for n := 0; n < 16; n++ {
		in := ownedRallyPassInput(t, state)
		if n == 0 {
			batch, err := NewControllerWorkBatch(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
			if err := InitializeSettlementRuntimeHistory(ctx, batch); err != nil {
				t.Fatal(err)
			}
			step, err := StepSettlementScheduler(ctx, batch.Input(), policy)
			if err != nil {
				t.Fatal(err)
			}
			work, err := PrepareSettlementSchedulerCheckpoint(ctx, batch.Input(), policy, step.Runtime)
			if err != nil {
				t.Fatal(err)
			}
			if err := batch.Append(ctx, work); err != nil {
				t.Fatal(err)
			}
			transition, err := batch.Checkpoint(ctx)
			if err != nil {
				t.Fatal(err)
			}
			applySchedulerActual(t, &state, step.Command, transition, sources, history, "scheduler-0")
			kinds = append(kinds, step.Command.Type)
			lastRuntime = step.Runtime
			lastSequence = step.Runtime.Goals.LastSequence
			birth = step.Runtime.Goals.Live[0].ID
			continue
		}
		// Enemy uses the same ordinary closeout mechanics, not a scheduler bookkeeping
		// action. It is necessary to progress the actual shared turn chronology.
		p := in.Projection
		if p.TurnContext != nil && p.TurnContext.ActivePlayerID == "enemy" {
			next, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("enemy-%d", n), ActorPlayerID: "enemy", Type: engine.CommandRoundComplete, Payload: []byte(`{}`)}, state.Rules, sources)
			if err != nil {
				t.Fatal(err)
			}
			state = next
			recordSchedulerActual(history, ownedRallyPassInput(t, state), events)
			continue
		}
		result, err := PlanSettlementSchedulerCommand(ctx, in, policy, schedulerHistoryReader{history, in})
		if err != nil || !result.Known {
			t.Fatalf("step%d %+v/%v", n, result, err)
		}
		if result.Runtime.Goals.Live[0].ID != birth || result.Runtime.Goals.LastSequence < lastSequence {
			t.Fatalf("restart/new pass rebound source goal birth step%d old%s now%+v sequence%d", n, birth, result.Runtime.Goals.Live, result.Runtime.Goals.LastSequence)
		}
		lastRuntime = result.Runtime
		lastSequence = result.Runtime.Goals.LastSequence
		if result.Runtime.Schedule.LastReceipt != nil && result.Runtime.Schedule.Input.Goals[0].Complete {
			completed = true
		}
		if result.Finished {
			if result.Command != nil {
				t.Fatal("land subphase emitted a global end-turn command")
			}
			result.Command = schedulerTestOnlyParentCloseout(t, in)
		}
		if result.Command == nil {
			t.Fatal("isolated scheduler fixture returned no action or parent boundary")
		}
		commandID := fmt.Sprintf("scheduler-%d", n)
		if result.CommandID != "" {
			commandID = result.CommandID
		}
		applySchedulerActual(t, &state, result.Command, result.Work, sources, history, commandID)
		kinds = append(kinds, result.Command.Type)
		if completed {
			break
		}
	}
	if !reflect.DeepEqual(kinds, want) {
		t.Fatalf("actual source task chronology %v want%v", kinds, want)
	}
	if !completed || history.reads == 0 || len(state.Cities) != 2 || len(state.Units) != 0 {
		t.Fatalf("task did not prove actual own city + consumed settler; history reads%d", history.reads)
	}
	return lastRuntime
}
func recordSchedulerActual(h *schedulerActualHistory, in ControllerInput, events []engine.Event) {
	page := actualNativeCityPage(in, CityHistoryCursor{ActorOrdinal: -1}, events)
	h.entries = append(h.entries, page.Cities...)
	for _, event := range events {
		if event.AIObservations == nil {
			continue
		}
		ordinal := 0
		for _, fact := range event.AIObservations.Rejections {
			if fact.PlayerID != in.Projection.ViewerPlayerID {
				continue
			}
			fact.Ordinal = ordinal
			ordinal++
			h.rejections = append(h.rejections, RejectionHistoryEntry{Sequence: event.Sequence, Revision: in.Projection.Revision, Observation: fact})
		}
	}
}
func applySchedulerActual(t *testing.T, state *engine.State, c *Candidate, w *engine.AIWorkTransition, sources engine.Sources, h *schedulerActualHistory, id string) {
	t.Helper()
	before, err := engine.CanonicalStateJSON(*state)
	if err != nil {
		t.Fatal(err)
	}
	bad := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: id, ActorPlayerID: "own", Type: engine.CommandFoundCity, Payload: []byte(`{}`), AI: w}
	if _, _, _, err := engine.Apply(*state, bad, state.Rules, sources); err == nil {
		t.Fatal("bad mechanics committed scheduler memory")
	}
	after, _ := engine.CanonicalStateJSON(*state)
	if string(before) != string(after) {
		t.Fatal("rejected task mutated original")
	}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: id, ActorPlayerID: "own", Type: c.Type, Payload: c.Payload, AI: w}
	next, events, _, err := engine.Apply(*state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	if w != nil {
		if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
			t.Fatal("stale scheduler CAS accepted")
		}
	}
	raw, err := engine.CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	*state, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	recordSchedulerActual(h, ownedRallyPassInput(t, *state), events)
}

// TEST-ONLY parent orchestration for this isolated body scenario. It is NOT
// evidence that production governor/diplomacy/other native phases are complete.
func schedulerTestOnlyParentCloseout(t *testing.T, in ControllerInput) *Candidate {
	t.Helper()
	for _, unit := range in.Projection.Units {
		if unit.OwnerID == in.Projection.ViewerPlayerID && unit.Movement > 0 {
			t.Fatal("test parent end boundary lacks spent/consumed source resource proof")
		}
	}
	for _, ad := range in.Projection.LegalActions {
		if ad.Command == engine.CommandPass || ad.Command == engine.CommandRoundComplete {
			return &Candidate{Type: ad.Command, Payload: append([]byte(nil), ad.Payload...)}
		}
	}
	t.Fatal("no ordinary parent closeout advertised")
	return nil
}

func (s schedulerHistoryReader) RejectionObservationHistory(ctx context.Context, game int64, player string, through int64, from RejectionHistoryCursor, limit int) (RejectionHistoryPage, error) {
	if err := ctx.Err(); err != nil {
		return RejectionHistoryPage{}, err
	}
	if game != s.input.GameID || player != s.input.Projection.ViewerPlayerID {
		return RejectionHistoryPage{}, fmt.Errorf("foreign rejection request")
	}
	page := RejectionHistoryPage{Schema: RejectionHistoryPageVersion, GameID: game, PlayerID: player, RulesHash: s.input.RulesHash, CatalogHash: s.input.CatalogHash, From: from, Next: RejectionHistoryCursor{Sequence: through, ActorOrdinal: -1}, ThroughSequence: through, Complete: true, Rejections: []RejectionHistoryEntry{}}
	for _, entry := range s.history.rejections {
		if compareRejectionCursor(RejectionHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: entry.Observation.Ordinal}, from) > 0 && entry.Sequence <= through {
			page.Rejections = append(page.Rejections, entry)
		}
	}
	return page, nil
}
