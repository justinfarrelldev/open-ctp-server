package ai

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func earlyCadenceJournalFixture(t *testing.T) (engine.State, *rules.OriginalAIProgram) {
	t.Helper()
	state, program := earlyCadenceFixture(t)
	state.Revision = 0
	state.EventSequence = 0
	state.Phase.Turn = 1
	state.Phase.BaseRevision = 0
	var err error
	state, err = engine.InitializeAIOrdinaryBodyHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	return state, program
}

type earlyCadenceBodySource struct {
	input   ControllerInput
	entries []OrdinaryBodyHistoryEntry
	calls   int
	mutate  func(*OrdinaryBodyHistoryPage)
}

func (s *earlyCadenceBodySource) OrdinaryBodyObservationHistory(_ context.Context, game int64, actor string, through int64, after OrdinaryBodyHistoryCursor, limit int) (OrdinaryBodyHistoryPage, error) {
	s.calls++
	page := OrdinaryBodyHistoryPage{Schema: OrdinaryBodyHistoryPageVersion, GameID: game, PlayerID: actor, RulesHash: s.input.RulesHash, CatalogHash: s.input.CatalogHash, ThroughSequence: through, From: after, Next: OrdinaryBodyHistoryCursor{Sequence: through, ActorOrdinal: -1}, Complete: true, Bodies: []OrdinaryBodyHistoryEntry{}}
	for _, entry := range s.entries {
		if entry.Sequence > through || entry.Sequence < after.Sequence || entry.Sequence == after.Sequence && (after.ActorOrdinal < 0 || entry.Observation.Ordinal <= after.ActorOrdinal) {
			continue
		}
		if len(page.Bodies) == limit {
			page.Complete = false
			last := page.Bodies[len(page.Bodies)-1]
			page.Next = OrdinaryBodyHistoryCursor{Sequence: last.Sequence, ActorOrdinal: -1}
			if entry.Sequence == last.Sequence {
				page.Next.ActorOrdinal = last.Observation.Ordinal
			}
			break
		}
		page.Bodies = append(page.Bodies, entry)
	}
	if s.mutate != nil {
		s.mutate(&page)
	}
	return page, nil
}
func earlyCadenceJournalApply(t *testing.T, state engine.State, command engine.Command, entries *[]OrdinaryBodyHistoryEntry) engine.State {
	t.Helper()
	next, events, _, err := engine.Apply(state, command, state.Rules, earlyCadenceSources())
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if event.AIObservations != nil {
			ordinal := 0
			for _, observation := range event.AIObservations.OrdinaryBodies {
				if observation.PlayerID == "own" {
					observation.Ordinal = ordinal
					ordinal++
					*entries = append(*entries, OrdinaryBodyHistoryEntry{Sequence: event.Sequence, Revision: next.Revision, Observation: observation})
				}
			}
		}
	}
	return earlyCadenceRestart(t, next)
}
func earlyCadenceJournalPending(t *testing.T) (engine.State, *rules.OriginalAIProgram, []OrdinaryBodyHistoryEntry) {
	t.Helper()
	ctx := context.Background()
	state, program := earlyCadenceJournalFixture(t)
	in := ownedRallyPassInput(t, state)
	c, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &c})
	if err != nil || step.Command == nil {
		t.Fatal(step, err)
	}
	entries := []OrdinaryBodyHistoryEntry{}
	state = earlyCadenceJournalApply(t, state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: step.Work}, &entries)
	state = earlyCadenceJournalApply(t, state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-overwrite-government", ActorPlayerID: "own", Type: engine.CommandSetGovernment, Payload: []byte(`{"government_id":"FISCAL_G"}`)}, &entries)
	state = earlyCadenceJournalApply(t, state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-unrelated-pw", ActorPlayerID: "own", Type: engine.CommandSetPublicWorksRate, Payload: []byte(`{"public_works_percent":37}`)}, &entries)
	return state, program, entries
}

// Source BeginTurn government executes once before PW; overwriting the actual
// government later cannot erase its old body or authorize snapshot reconstruction.
func TestEarlyCadenceHistoryActualOldBodyRecoveryResumesBoundedChunksAndOrdinaryCAS(t *testing.T) {
	ctx := context.Background()
	state, program, entries := earlyCadenceJournalPending(t)
	in := ownedRallyPassInput(t, state)
	if in.Projection.Diplomacy.GovernmentID != "FISCAL_G" {
		t.Fatal("fixture did not overwrite actual government")
	}
	source := &earlyCadenceBodySource{input: in, entries: entries}
	recovery, err := BeginEarlyCadenceBodyRecovery(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	first, err := ReadEarlyCadenceBodyRecovery(ctx, in, *recovery, source, 1, 1)
	if err != nil || first.Complete() || first.Outcome() != nil {
		t.Fatal("partial history published premature success", first, err)
	}
	if first.Cursor().Sequence != entries[0].Sequence || source.calls != 1 {
		t.Fatal("bounded scan did not retain progress")
	}
	next := first
	for !next.Complete() {
		next, err = ReadEarlyCadenceBodyRecovery(ctx, in, next, source, 1, 1)
		if err != nil {
			t.Fatal(err)
		}
	}
	outcome := next.Outcome()
	if outcome == nil || outcome.Sequence != entries[0].Sequence || outcome.Revision != entries[0].Revision || outcome.Turn != entries[0].Observation.Turn || outcome.Revision == in.Projection.Revision {
		t.Fatal("history was relabelled to current result", outcome)
	}
	if first.Cursor().Sequence != entries[0].Sequence {
		t.Fatal("continuation input mutated")
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{*outcome}})
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandSetPublicWorksRate {
		t.Fatal("old actual government body did not proceed to source PW", step, err)
	}
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err = batch.Append(ctx, step.Work); err != nil {
		t.Fatal(err)
	}
	work, err := batch.Checkpoint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work}
	before, _ := engine.CanonicalStateJSON(state)
	bad := command
	bad.Payload = []byte(`"invalid"`)
	if _, _, _, err = engine.Apply(state, bad, state.Rules, earlyCadenceSources()); err == nil {
		t.Fatal("bad ordinary body committed history consumption")
	}
	after, _ := engine.CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("rejected body changed canonical state/work")
	}
	previous := state
	state = earlyCadenceJournalApply(t, state, command, &entries)
	if _, _, _, err = engine.Apply(state, command, state.Rules, earlyCadenceSources()); err == nil {
		t.Fatal("stale original history/work CAS accepted")
	}
	if previous.RetailRNG.Calls != state.RetailRNG.Calls {
		t.Fatal("history adapter introduced RNG")
	}
	memory, err := StrategicCheckpointFromWork(ctx, ownedRallyPassInput(t, state))
	if err != nil || !reflect.DeepEqual(memory.Completed[0].Outcome, outcome) {
		t.Fatal("old proof not durably coupled to next actual command", err)
	}
	// Fresh restart re-reads from saved pending, not an independently persisted cursor.
	in = ownedRallyPassInput(t, state)
	source.input = in
	source.entries = entries
	recovery, err = BeginEarlyCadenceBodyRecovery(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	completed, err := ReadEarlyCadenceBodyRecovery(ctx, in, *recovery, source, 1, 32)
	if err != nil || !completed.Complete() || completed.Outcome() == nil {
		t.Fatal("restart did not recover actual PW body", err)
	}
	step, err = PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{*completed.Outcome()}})
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandSetScienceRate {
		t.Fatal("history recovery did not preserve source science chronology", step, err)
	}
}
func TestEarlyCadenceOutcomeFromHistoryRequiresExactSavedBodyAndOwnBounds(t *testing.T) {
	ctx := context.Background()
	state, _, entries := earlyCadenceJournalPending(t)
	in := ownedRallyPassInput(t, state)
	for _, kind := range []string{"owner", "token", "type", "event", "command-payload", "body-payload", "future-sequence", "future-revision", "past-turn", "future-turn", "ordinal"} {
		t.Run(kind, func(t *testing.T) {
			entry, _ := cloneEarlyCadence(entries[0])
			switch kind {
			case "owner":
				entry.Observation.PlayerID = "enemy"
			case "token":
				entry.Observation.CommandID = "another"
			case "type":
				entry.Observation.CommandType = engine.CommandSetReadiness
			case "event":
				entry.Observation.EventType = "command.queued"
			case "command-payload":
				entry.Observation.CommandPayload = []byte(`{"government_id":"FISCAL_G"}`)
			case "body-payload":
				entry.Observation.BodyPayload = []byte(`{"government_id":"FISCAL_G"}`)
			case "future-sequence":
				entry.Sequence = in.EventSequence + 1
			case "future-revision":
				entry.Revision = in.Projection.Revision + 1
			case "past-turn":
				entry.Observation.Turn = 0
			case "future-turn":
				entry.Observation.Turn = in.Projection.Turn + 1
			case "ordinal":
				entry.Observation.Ordinal = -1
			}
			if _, err := EarlyCadenceOutcomeFromHistory(ctx, in, entry); err == nil {
				t.Fatal("substituted historical proof accepted", kind)
			}
		})
	}
	outcome, err := EarlyCadenceOutcomeFromHistory(ctx, in, entries[0])
	if err != nil {
		t.Fatal(err)
	}
	outcome.Body.Payload[0] = 'x'
	if entries[0].Observation.BodyPayload[0] != '{' {
		t.Fatal("returned body aliases source")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := EarlyCadenceOutcomeFromHistory(cancelled, in, entries[0]); err == nil {
		t.Fatal("cancelled history accepted")
	}
}
