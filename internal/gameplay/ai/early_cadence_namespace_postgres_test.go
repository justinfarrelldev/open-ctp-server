package ai_test

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service"
)

func rejectEarlyTokenReuse(t *testing.T, f *evidenceDatabase, token, key string) {
	t.Helper()
	rejectEarlyTokenReuseWithWork(t, f, token, key, nil)
}
func rejectEarlyTokenReuseWithWork(t *testing.T, f *evidenceDatabase, token, key string, work *engine.AIWorkTransition) {
	t.Helper()
	before, _ := engine.CanonicalStateJSON(f.state)
	ids := f.ids.calls
	count := func(table string) int {
		var n int
		if err := f.db.Get(&n, "SELECT count(*) FROM "+table); err != nil {
			t.Fatal(err)
		}
		return n
	}
	events, receipts := count("gameplay_events"), count("gameplay_command_receipts")
	_, err := f.service.ExecuteAICommand(context.Background(), "account-7", service.CommandRequest{GameID: 44, ExpectedRevision: f.state.Revision, IdempotencyKey: key, CommandID: token, Type: engine.CommandSetGovernment, Payload: []byte(`{"government_id":"NEXT_G"}`), AI: work})
	if err == nil {
		t.Fatal("ordinary NEW idempotency key reused a reserved V2 token")
	}
	f.reload(t)
	after, _ := engine.CanonicalStateJSON(f.state)
	if !bytes.Equal(before, after) || f.ids.calls != ids || count("gameplay_events") != events || count("gameplay_command_receipts") != receipts {
		t.Fatal("reserved namespace rejection changed canonical/work/RNG/IDs/receipts")
	}
}
func TestEarlyCadenceV2ActualPostgresReservedTokensCannotBeReinsertedWithNewReceiptKey(t *testing.T) {
	f := newEvidenceDatabase(t, "sequential")
	ctx := context.Background()
	in := f.input(t)
	constructor, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Constructor: &constructor, ReconciliationVersion: ai.EarlyCadenceReconciliationVersion})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"raw-unknown-schema", "raw-v1-migration", "future-reconciliation", "foreign-identity", "foreign-constructor", "foreign-pending-actor"} {
		bad := ai.EvidenceGatewayMutateTestWork(t, step.Work, func(m *ai.StrategicCheckpoint) {
			switch kind {
			case "raw-unknown-schema":
				m.Schema = "future"
			case "raw-v1-migration":
				m.Schema = ai.EarlyCadenceVersion
			case "future-reconciliation":
				m.Reconciliation.Version = "future"
			case "foreign-identity":
				m.Identity.PlayerID = "account-8"
			case "foreign-constructor":
				m.Constructor.Identity.PlayerID = "account-8"
			case "foreign-pending-actor":
				m.Pending.Command.EntityID = "account-8"
			}
		})
		f.reject(t, step.CommandID, step.Command.Type, step.Command.Payload, bad)
	}
	result := f.submit(t, step.CommandID, step.Command.Type, step.Command.Payload, step.Work)
	replay, err := f.service.ExecuteAICommand(ctx, "account-7", service.CommandRequest{GameID: 44, ExpectedRevision: in.Projection.Revision, IdempotencyKey: step.CommandID, CommandID: step.CommandID, Type: step.Command.Type, Payload: step.Command.Payload, AI: step.Work})
	normalize := func(value any) any {
		raw, _ := json.Marshal(value)
		var decoded any
		json.Unmarshal(raw, &decoded)
		return decoded
	}
	if err != nil || !reflect.DeepEqual(normalize(replay), normalize(result)) {
		t.Fatal("immutable original receipt replay changed", err)
	}
	rejectEarlyTokenReuse(t, f, step.CommandID, "new-receipt-before-consumption")
	fresh := f.input(t)
	next, err := engine.NewAIPlayerWork(fresh.Work.PlayerID, fresh.Work.Turn, fresh.Work.Sequence+1, fresh.Work.Data)
	if err != nil {
		t.Fatal(err)
	}
	unchanged := &engine.AIWorkTransition{ExpectedSequence: fresh.Work.Sequence, ExpectedHash: fresh.Work.ContentHash, Next: next}
	rejectEarlyTokenReuseWithWork(t, f, step.CommandID, "new-key-unchanged-pending", unchanged)
}

func TestEarlyCadenceV2ActualPostgresNewBirthRejectsActualPreselectionQueueCollision(t *testing.T) {
	f := newEvidenceDatabase(t, "simultaneous")
	ctx := context.Background()
	in := f.input(t)
	constructor, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	openActions := in.Projection.LegalActions
	future := constructor
	future.Revision++
	future.Sequence++
	predicted := ai.EvidenceGatewayV2TokenTestOnly(in, future, 1, ai.EarlyCadenceGovernment)
	// No actual V2 component yet: legacy ordinary caller retains its historical
	// ID behavior. Its ACTUAL queued token must prevent the later V2 birth.
	_, err = f.service.ExecuteAICommand(ctx, "account-7", service.CommandRequest{GameID: 44, ExpectedRevision: f.state.Revision, CommandID: predicted, IdempotencyKey: "ordinary-preselection-key", Type: engine.CommandSetGovernment, Payload: []byte(`{"government_id":"NEXT_G"}`)})
	if err != nil {
		t.Fatal(err)
	}
	f.reload(t)
	in = f.input(t)
	constructor, err = ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	// Deliberately forged OPEN/advertisement DTO cannot override actual queue.
	in.Projection.PlanningStatus = "open"
	in.Projection.LegalActions = openActions
	step, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Constructor: &constructor, ReconciliationVersion: ai.EarlyCadenceReconciliationVersion})
	if err != nil || step.CommandID != predicted {
		t.Fatal("fixture prediction not actual token", err)
	}
	f.reject(t, step.CommandID, step.Command.Type, step.Command.Payload, step.Work)
}
func TestEarlyCadenceV2ActualPostgresLegacyV1NamespaceRemainsUnchanged(t *testing.T) {
	f := newEvidenceDatabase(t, "sequential")
	ctx := context.Background()
	in := f.input(t)
	constructor, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Constructor: &constructor})
	if err != nil {
		t.Fatal(err)
	}
	f.submit(t, step.CommandID, step.Command.Type, step.Command.Payload, step.Work)
	_, err = f.service.ExecuteAICommand(ctx, "account-7", service.CommandRequest{GameID: 44, ExpectedRevision: f.state.Revision, CommandID: step.CommandID, IdempotencyKey: "legacy-distinct-receipt", Type: step.Command.Type, Payload: step.Command.Payload})
	if err != nil {
		t.Fatal("v1 silently migrated reserved namespace", err)
	}
}
func TestEarlyCadenceV2ActualPostgresForgedEmptyDTOCannotRetireRestoredExecutableQueue(t *testing.T) {
	f := newEvidenceDatabase(t, "simultaneous", func(s *engine.State) {
		for n := range s.Players {
			s.Players[n].Controller = engine.ControllerAI
		}
	})
	ctx := context.Background()
	in := f.input(t)
	constructor, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	first, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Constructor: &constructor, ReconciliationVersion: ai.EarlyCadenceReconciliationVersion})
	if err != nil {
		t.Fatal(err)
	}
	f.submit(t, first.CommandID, first.Command.Type, first.Command.Payload, first.Work)
	openActions := in.Projection.LegalActions
	actualQueued := f.state.Policy.Queue[0]
	closeEvidenceRound(t, f)
	// Deliberate stale/corrupt canonical restore canary, NOT a claimed ordinary
	// reinsertion. A normal new-key reinsertion is denied by the namespace guard.
	f.state.Policy.Queue = append(f.state.Policy.Queue, actualQueued)
	f.persist(t, f.state, nil)
	f.reload(t)
	actual := f.input(t)
	forged := actual
	q := *actual.Projection.OwnCommandQueue
	q.CommandIDs = []string{}
	forged.Projection.OwnCommandQueue = &q
	forged.Projection.PlanningStatus = "open"
	forged.Projection.LegalActions = openActions
	next, err := ai.PlanEarlyCadence(ctx, forged, f.program, ai.EarlyCadenceRequest{})
	if err != nil || next.Command == nil {
		t.Fatal(err)
	}
	f.reject(t, next.CommandID, next.Command.Type, next.Command.Payload, next.Work)
	safe, err := ai.PlanEarlyCadence(ctx, actual, f.program, ai.EarlyCadenceRequest{})
	if err != nil {
		t.Fatal(err)
	}
	draft := actual
	draft.Work = &safe.Work.Next
	saved, err := ai.StrategicCheckpointFromWork(ctx, draft)
	if err != nil || len(saved.Reconciliation.Outstanding) != 1 || len(saved.Reconciliation.Settled) != 0 {
		t.Fatal("actual positive queue ignored", err)
	}
}
