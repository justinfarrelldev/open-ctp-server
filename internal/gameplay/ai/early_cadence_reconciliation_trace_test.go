package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func reconciliationCloseUnitRound(t *testing.T, s engine.State) engine.State {
	t.Helper()
	turn := s.Phase.Turn
	for s.Phase.Turn == turn {
		actor := s.Phase.ActivePlayerOrder[s.Phase.ActivePlayerIndex]
		var err error
		s, _, _, err = engine.Apply(s, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("real-round-close-%d", s.Revision), ActorPlayerID: actor, Type: engine.CommandPass, Payload: []byte(`{}`)}, s.Rules, earlyCadenceSources())
		if err != nil {
			t.Fatal(err)
		}
	}
	return earlyCadenceRestart(t, s)
}
func reconciliationKnownEmptyQueue(in ControllerInput) ControllerInput {
	in.Projection.OwnCommandQueue = &engine.OwnCommandQueueObservation{Version: engine.OwnCommandQueueVersion, GameID: in.GameID, PlayerID: in.Projection.ViewerPlayerID, RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, Revision: in.Projection.Revision, Sequence: in.EventSequence, Turn: in.Projection.Turn, Complete: true, CommandIDs: []string{}}
	return in
}

// Five real scalar bodies in five real rounds, but all body callbacks/history
// unavailable. No older pending ref may be silently dropped for a newer one.
func TestEarlyCadenceV2RetainsAllPhaseOriginsAndCompactsOnlyExplicitUnknown(t *testing.T) {
	ctx := context.Background()
	s, program := earlyCadenceFixture(t)
	// Explicit fresh scenario: both technologies cost99, so ordinary passive
	// research does not finish A and auto-select Z before the fourth round.
	// Offer slots/minimum2/seed123 are unchanged; no target/history is invented.
	runtime, err := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	for n := range runtime.Advances {
		if runtime.Advances[n].ID == "A" {
			runtime.Advances[n].Cost = 99
		}
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions = raw
	s.Rules.ContentHash = hash
	s.AIControl.RulesHash = hash
	in := ownedRallyPassInput(t, s)
	constructor, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	request := EarlyCadenceRequest{Constructor: &constructor, ReconciliationVersion: EarlyCadenceReconciliationVersion}
	for n, kind := range []string{engine.CommandSetGovernment, engine.CommandSetPublicWorksRate, engine.CommandSetScienceRate, engine.CommandSetResearch, engine.CommandSetReadiness} {
		in = ownedRallyPassInput(t, s)
		facts := strategicPolicyFacts()
		facts.Round = int64(in.Projection.Turn)
		bound, err := BindEarlyCadenceFacts(ctx, in, facts)
		if err != nil {
			t.Fatal(err)
		}
		request.Facts = &bound
		step, err := PlanEarlyCadence(ctx, in, program, request)
		if err != nil || step.Command == nil || step.Command.Type != kind {
			t.Fatalf("generation%d expected%s got%+v candidate=%+v nations=%+v %v", n+1, kind, step, step.Command, s.Nations, err)
		}
		s, _, _, err = engine.Apply(s, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: in.Projection.ViewerPlayerID, Type: kind, Payload: step.Command.Payload, AI: step.Work}, s.Rules, earlyCadenceSources())
		if err != nil {
			t.Fatal(err)
		}
		s = reconciliationCloseUnitRound(t, s)
		request = EarlyCadenceRequest{}
	}
	in = ownedRallyPassInput(t, s)
	blocked, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{})
	if err != nil || blocked.Command != nil || blocked.Done || blocked.Work == nil {
		t.Fatal("old live PW must block conflicting new PW", err)
	}
	projected := in
	projected.Work = &blocked.Work.Next
	m, err := StrategicCheckpointFromWork(ctx, projected)
	if err != nil {
		t.Fatal(err)
	}
	if m.Reconciliation.Generation != 6 || m.Reconciliation.HighWater != 5 || len(m.Reconciliation.Outstanding) != 5 || m.Reconciliation.UnknownCount != 0 || m.Phase != EarlyCadencePublicWorks || len(m.Completed) != 1 {
		t.Fatal("unresolved origins dropped or unrelated known Gov blocked")
	}
	old := m.Reconciliation.Outstanding[0]
	// Current pending is nil. Archived reference recovery must still use its exact
	// original sparse history cursor/frontier, not invent a replacement pending.
	recovery, err := BeginEarlyCadenceReferenceRecovery(ctx, projected, old)
	if err != nil || recovery == nil || recovery.pending.CommandID != old.Pending.CommandID || recovery.cursor.Sequence != old.Pending.Sequence {
		t.Fatal("older reference cannot recover", err)
	}
	bad := old
	bad.Pending.CommandID = "rebound"
	if _, err := BeginEarlyCadenceReferenceRecovery(ctx, projected, bad); err == nil {
		t.Fatal("reference recovery rebound")
	}
	// Pure expiry metadata rides a REAL independent unit body, not a noop/pass
	// inserted just to journal the controller.
	var unit string
	for _, u := range s.Units {
		if u.OwnerID == in.Projection.ViewerPlayerID {
			unit = u.ID
			break
		}
	}
	body, _ := json.Marshal(map[string]string{"unit_id": unit})
	s, _, _, err = engine.Apply(s, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-independent-fortify", ActorPlayerID: in.Projection.ViewerPlayerID, Type: engine.CommandFortify, Payload: body, AI: blocked.Work}, s.Rules, earlyCadenceSources())
	if err != nil {
		t.Fatal(err)
	}
	in = reconciliationKnownEmptyQueue(ownedRallyPassInput(t, s))
	next, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{})
	if err != nil || next.Command == nil || next.Command.Type != engine.CommandSetPublicWorksRate {
		t.Fatal("complete absence did not permit current legal PW", err)
	}
	projected = in
	projected.Work = &next.Work.Next
	retired, err := StrategicCheckpointFromWork(ctx, projected)
	if err != nil || len(retired.Reconciliation.Outstanding) != 0 || len(retired.Reconciliation.Settled) != 5 || retired.Reconciliation.UnknownCount != 5 {
		t.Fatal("unknown tombstones lost/credited", err)
	}
	for _, settled := range retired.Reconciliation.Settled {
		if settled.Disposition != "UNKNOWN" || settled.Outcome != nil {
			t.Fatal("missing history became body credit")
		}
	}
	if _, err := BeginEarlyCadenceReferenceRecovery(ctx, projected, old); err == nil {
		t.Fatal("retired/compacted old token resurrected")
	}
}
