package ai

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestEarlyCadenceHistoryActualSimultaneousPartialParentRetainsExecutionTurnNotCurrent(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceJournalFixture(t)
	state.Phase.Mode = "simultaneous"
	in := ownedRallyPassInput(t, state)
	c, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &c})
	if err != nil {
		t.Fatal(err)
	}
	entries := []OrdinaryBodyHistoryEntry{}
	state = earlyCadenceJournalApply(t, state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: step.Work}, &entries)
	if len(entries) != 0 {
		t.Fatal("queued acceptance generated successful body")
	}
	state = earlyCadenceJournalApply(t, state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-queued-overwrite", ActorPlayerID: "own", Type: engine.CommandSetGovernment, Payload: []byte(`{"government_id":"FISCAL_G"}`)}, &entries)
	for _, id := range []string{"close-first-own", "close-first-enemy", "close-later-own", "close-later-enemy"} {
		actor := "own"
		if id == "close-first-enemy" || id == "close-later-enemy" {
			actor = "enemy"
		}
		state = earlyCadenceJournalApply(t, state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: id, ActorPlayerID: actor, Type: engine.CommandRoundComplete}, &entries)
	}
	if len(entries) != 2 || entries[0].Sequence != entries[1].Sequence || entries[0].Observation.Turn != 2 || state.Phase.Turn != 3 {
		t.Fatal("fixture lacks actual shared resolution turn2 then current3", entries, state.Phase.Turn)
	}
	in = ownedRallyPassInput(t, state)
	source := &earlyCadenceBodySource{input: in, entries: entries}
	r, err := BeginEarlyCadenceBodyRecovery(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	first, err := ReadEarlyCadenceBodyRecovery(ctx, in, *r, source, 1, 1)
	if err != nil || first.Cursor().ActorOrdinal != 0 || first.Outcome() != nil {
		t.Fatal("actual partial parent did not retain cursor", first, err)
	}
	// Known partial-parent remainder must exist, including its original ordinal.
	missing := &earlyCadenceBodySource{input: in, entries: entries, mutate: func(page *OrdinaryBodyHistoryPage) { page.Bodies = nil }}
	if _, err := ReadEarlyCadenceBodyRecovery(ctx, in, first, missing, 1, 1); !errors.Is(err, ErrOrdinaryBodyHistoryGap) {
		t.Fatal("missing known partial parent silently drained", err)
	}
	complete, err := ReadEarlyCadenceBodyRecovery(ctx, in, first, source, 1, 1)
	if err != nil || !complete.Complete() || complete.Outcome() == nil {
		t.Fatal("actual parent remainder did not drain", err)
	}
	outcome := complete.Outcome()
	if outcome.Turn != 2 || outcome.Turn == in.Projection.Turn || outcome.Revision != entries[0].Revision {
		t.Fatal("execution history replaced by current snapshot", outcome)
	}
	progressed, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{*outcome}})
	if err != nil || progressed.Command != nil || progressed.Done || progressed.Known {
		t.Fatal("old source callback used today's new-phase facts", progressed, err)
	}
	draft := in
	draft.Work = &progressed.Work.Next
	memory, err := StrategicCheckpointFromWork(ctx, draft)
	if err != nil || memory.Phase != EarlyCadencePublicWorks || memory.Completed[0].Outcome.Turn != 2 {
		t.Fatal("actual source outcome chronology lost", err)
	}
}
func TestEarlyCadenceHistoryArbitraryFiniteBacklogProgressesAcrossBoundedQuanta(t *testing.T) {
	ctx := context.Background()
	state, _, entries := earlyCadenceJournalPending(t)
	in := ownedRallyPassInput(t, state)
	// Supplied read-window scale fixture: the actual saved first body plus 70
	// unrelated typed own bodies. This tests bounded pagination, not actual bodies.
	base := entries[len(entries)-1]
	for n := 0; n < 70; n++ {
		entry, _ := cloneEarlyCadence(base)
		entry.Sequence = int64(4 + n)
		entry.Revision = int64(4 + n)
		entry.Observation.CommandID = "unrelated-" + strconv.Itoa(n)
		entries = append(entries, entry)
	}
	in.EventSequence = 73
	in.Projection.Revision = 73
	source := &earlyCadenceBodySource{input: in, entries: entries}
	r, err := BeginEarlyCadenceBodyRecovery(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	first, err := ReadEarlyCadenceBodyRecovery(ctx, in, *r, source, 1, 32)
	if err != nil || first.Complete() || source.calls != 32 || first.Outcome() != nil {
		t.Fatal("read quantum unbounded or prematurely certified", err, source.calls)
	}
	second, err := ReadEarlyCadenceBodyRecovery(ctx, in, first, source, 1, 32)
	if err != nil || second.Complete() || source.calls != 64 {
		t.Fatal("second read quantum restarted or lost fixed cursor", err, source.calls)
	}
	last, err := ReadEarlyCadenceBodyRecovery(ctx, in, second, source, 1, 32)
	if err != nil || !last.Complete() || last.Outcome() == nil || source.calls != 73 {
		t.Fatal("finite backlog did not drain through bounded continuation", err, source.calls)
	}
	original := last.Outcome()
	copy := last.Outcome()
	copy.Body.Payload[0] = 'x'
	if !reflect.DeepEqual(original, last.Outcome()) {
		t.Fatal("returned proof aliases continuation")
	}
	source.calls = 0
	if _, err := ReadEarlyCadenceBodyRecovery(ctx, in, last, source, 1, 1); err != nil || source.calls != 0 {
		t.Fatal("completed continuation reread history", err)
	}
}
func TestEarlyCadenceHistoryRejectsMalformedPagesRebindingDuplicatesAndCancellation(t *testing.T) {
	ctx := context.Background()
	state, _, entries := earlyCadenceJournalPending(t)
	in := ownedRallyPassInput(t, state)
	initial, err := BeginEarlyCadenceBodyRecovery(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"game", "actor", "rules", "catalog", "frontier", "from", "nonprogress", "complete", "future-end", "ordinal", "future-revision"} {
		t.Run(kind, func(t *testing.T) {
			source := &earlyCadenceBodySource{input: in, entries: entries, mutate: func(page *OrdinaryBodyHistoryPage) {
				switch kind {
				case "game":
					page.GameID++
				case "actor":
					page.PlayerID = "enemy"
				case "rules":
					page.RulesHash = "other"
				case "catalog":
					page.CatalogHash = "other"
				case "frontier":
					page.ThroughSequence++
				case "from":
					page.From.Sequence++
				case "nonprogress":
					page.Next = page.From
					page.Complete = false
					page.Bodies = nil
				case "complete":
					page.Complete = true
				case "future-end":
					page.Next.Sequence = in.EventSequence + 1
				case "ordinal":
					page.Bodies[0].Observation.Ordinal = 1
				case "future-revision":
					page.Bodies[0].Revision = in.Projection.Revision + 1
				}
			}}
			if _, err := ReadEarlyCadenceBodyRecovery(ctx, in, *initial, source, 1, 1); err == nil {
				t.Fatal("malformed source page accepted", kind)
			}
		})
	}
	source := &earlyCadenceBodySource{input: in, entries: entries}
	first, err := ReadEarlyCadenceBodyRecovery(ctx, in, *initial, source, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	changed := in
	changed.EventSequence++
	if _, err := ReadEarlyCadenceBodyRecovery(ctx, changed, first, source, 1, 1); err == nil {
		t.Fatal("continuation silently rebound fixed frontier")
	}
	pending, _ := StrategicCheckpointFromWork(ctx, in)
	pending.Pending.CommandID = "substituted"
	changed = rawEarlyCadenceCheckpoint(t, in, pending)
	if _, err := ReadEarlyCadenceBodyRecovery(ctx, changed, first, source, 1, 1); err == nil {
		t.Fatal("continuation rebound source request")
	}
	duplicate, _ := cloneEarlyCadence(entries[0])
	duplicate.Sequence = entries[1].Sequence
	duplicate.Revision = entries[1].Revision
	source.entries = []OrdinaryBodyHistoryEntry{entries[0], duplicate, entries[2]}
	if _, err := ReadEarlyCadenceBodyRecovery(ctx, in, first, source, 1, 1); err == nil {
		t.Fatal("later duplicate hidden behind early successful match")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	source.calls = 0
	if _, err := ReadEarlyCadenceBodyRecovery(cancelled, in, first, source, 1, 1); err == nil || source.calls != 0 {
		t.Fatal("cancelled scan read source")
	}
	// A complete empty authoritative window does not infer rejected/successful body.
	source = &earlyCadenceBodySource{input: in, entries: nil}
	empty, err := ReadEarlyCadenceBodyRecovery(ctx, in, *initial, source, 1, 1)
	if err != nil || !empty.Complete() || empty.Outcome() != nil {
		t.Fatal("absence became outcome", err)
	}
}
