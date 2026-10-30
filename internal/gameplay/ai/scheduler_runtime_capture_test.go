package ai

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The actual successful founding proof survives a later ordinary city capture,
// but current ownership loss must not be reported as a fulfilled live objective.
func TestSchedulerActualFoundingThenOrdinaryCaptureDoesNotForgeCurrentCompletion(t *testing.T) {
	ctx := context.Background()
	state, _ := schedulerRuntimeFixture(t)
	var rt rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &rt); err != nil {
		t.Fatal(err)
	}
	warrior := rt.Units[0]
	warrior.ID = "W"
	warrior.Attack = 10
	warrior.Defense = 10
	warrior.Effects = nil
	warrior.OriginalClass = &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, VisionStandard: true}
	warrior.OrderAbilities = &rules.RuntimeUnitOrderAbilities{Version: rules.OriginalUnitOrderAbilitiesVersion, Pretests: []string{}}
	rt.Units = append(rt.Units, warrior)
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = raw, hash
	state.AIControl.RulesHash = hash
	state.Units[0].TileID = "t2-2"
	reserve := state.Units[0]
	reserve.ID = "zzz-reserve"
	reserve.TileID = "t0-2"
	reserve.Movement = 0
	state.Units = append(state.Units, reserve, engine.Unit{ID: "actual-captor", TypeID: "W", OwnerID: "enemy", TileID: "t3-2", Domain: engine.DomainLand, Movement: 200, MaxMovement: 200, Health: 10, MaxHealth: 10, Attack: 10, Defense: 10, ActionState: engine.NewUnitActionState(&rt)})
	in := ownedRallyPassInput(t, state)
	program, _ := settlementRuntimeProgram(t)
	strategy, err := program.Strategy("BASE", nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := CompileSettlementRuntimePolicy(ctx, program, strategy, *in.Projection.Rules)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := InitializeSettlementRuntimeHistory(ctx, batch); err != nil {
		t.Fatal(err)
	}
	step, err := StepSettlementScheduler(ctx, batch.Input(), p)
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandFoundCity {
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
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("captured-founding"), RNG: noSettlementCheckpointRNG{}}
	history := &schedulerActualHistory{}
	applySchedulerActual(t, &state, step.Command, work, sources, history, step.CommandID)
	// TEST-ONLY parent closeout, with the actual founder consumed/reserve spent.
	applySchedulerActual(t, &state, schedulerTestOnlyParentCloseout(t, ownedRallyPassInput(t, state)), nil, sources, history, "parent-before-capture")
	declared, warEvents, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-before-capture-war", ActorPlayerID: "enemy", Type: engine.CommandSetWar, Payload: []byte(`{"target_player_id":"own","at_war":true}`)}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	state = declared
	recordSchedulerActual(history, ownedRallyPassInput(t, state), warEvents)
	next, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-empty-city-capture", ActorPlayerID: "enemy", Type: engine.CommandMoveUnit, Payload: []byte(`{"unit_id":"actual-captor","path":["t2-2"]}`)}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	recordSchedulerActual(history, ownedRallyPassInput(t, next), events)
	raw, err = engine.CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	state, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	captured := false
	for _, city := range state.Cities {
		if city.ID == step.Runtime.Body.CityID {
			captured = city.OwnerID == "enemy"
		}
	}
	if !captured {
		t.Fatal("ordinary movement did not actually capture founded city")
	}
	current := ownedRallyPassInput(t, state)
	checked, err := NewControllerWorkBatch(ctx, current)
	if err != nil {
		t.Fatal(err)
	}
	if err := DrainSettlementRuntimeHistory(ctx, checked, schedulerHistoryReader{history: history, input: current}); err != nil {
		t.Fatal(err)
	}
	r, err := SettlementSchedulerFromWork(ctx, checked.Input(), p)
	if err != nil {
		t.Fatal(err)
	}
	proved, err := provedSchedulerFounding(ctx, checked.Input(), *r)
	if err != nil || !proved {
		t.Fatal("genuine historical founding was overwritten by later capture", err)
	}
	frame, err := prepareSchedulerTaskFrame(ctx, checked.Input())
	if err != nil {
		t.Fatal(err)
	}
	_, outcome, known, err := advanceSchedulerTask(ctx, checked.Input(), p, r, frame)
	if err != nil || !known || outcome == nil || outcome.Status != retail.TaskFailed {
		t.Fatal("captured objective falsely completed", outcome, err)
	}
}
