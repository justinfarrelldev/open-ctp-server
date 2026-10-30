package ai

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"reflect"
	"testing"
	"time"
)

// Source: Accept/Reject_ProposalResponseEvent + strict Foreigner::ConsiderResponse.
// Turn1, native RNG123, constructor default. No foreign statistics/personality.
func TestDiplomaticRuntimeActualOrdinaryResponseCASRestartReplay(t *testing.T) {
	for _, test := range []struct {
		reject string
		accept bool
	}{{"50", false}, {"49", true}} {
		t.Run(test.reject, func(t *testing.T) { testDiplomaticRuntimeActualResponse(t, test.reject, test.accept) })
	}
}
func testDiplomaticRuntimeActualResponse(t *testing.T, reject string, accept bool) {
	ctx := context.Background()
	p := diplomaticRuntimeProgramWithReject(t, reject)
	state, _ := observedResearchStopsFixture(t)
	state.AIControl.CatalogHash = p.ContentHash()
	state.Diplomacy = nil
	state.Proposals = nil
	var err error
	state, err = engine.InitializeDiplomaticHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	input := ownedRallyPassInput(t, state)
	memory, err := NewDiplomaticRuntime(ctx, input, p, "PERSONALITY_PEACEFUL", DiplomaticRuntimeVersion)
	if err != nil {
		t.Fatal(err)
	}
	checkpoint, err := PrepareDiplomaticCheckpoint(ctx, input, p, memory)
	if err != nil {
		t.Fatal(err)
	}
	sources := func() engine.Sources {
		return engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("diplomatic"), RNG: noSettlementCheckpointRNG{}}
	}
	var history []engine.Event
	apply := func(c engine.Command) {
		t.Helper()
		next, events, _, err := engine.Apply(state, c, state.Rules, sources())
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(state.RNG, next.RNG) || state.RetailRNG.Calls != next.RetailRNG.Calls {
			t.Fatal("diplomacy consumed RNG")
		}
		history = append(history, events...)
		raw, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
	}
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "contact", ActorPlayerID: "own", Type: engine.CommandEstablishContact, Payload: json.RawMessage(`{"target_player_id":"enemy"}`), AI: checkpoint})
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "offer", ActorPlayerID: "enemy", Type: engine.CommandProposeAgreement, Payload: json.RawMessage(`{"proposal_id":"actual-offer","target_player_id":"own","kind":"offer-stop-research","advance_id":"Z"}`)})
	input = ownedRallyPassInput(t, state)
	loaded, err := DiplomaticRuntimeFromWork(ctx, input, p)
	if err != nil || loaded == nil {
		t.Fatal(err)
	}
	plan, err := PlanDiplomaticRuntime(ctx, input, p, *loaded, actualDiplomaticHistorySource{input: input, events: history})
	if err != nil || !plan.Known || plan.HistoryPending || plan.Command == nil {
		t.Fatal("actual controller orchestration", err)
	}
	memory = plan.Memory
	candidate := plan.Command
	checkpoint = plan.Checkpoint
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "reaction", ActorPlayerID: "own", Type: candidate.Type, Payload: candidate.Payload, AI: checkpoint}
	bad := command
	bad.Payload = json.RawMessage(`{"proposal_id":"absent","accept":true}`)
	before, _ := engine.CanonicalStateJSON(state)
	if _, _, _, err := engine.Apply(state, bad, state.Rules, sources()); err == nil {
		t.Fatal("bad ordinary response accepted")
	}
	after, _ := engine.CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("rejected response committed memory")
	}
	// Replay the SAME original canonical input/command/sources: exact state/event/RNG.
	replay, events, _, err := engine.Apply(state, command, state.Rules, sources())
	if err != nil {
		t.Fatal(err)
	}
	apply(command)
	want, _ := engine.CanonicalStateJSON(replay)
	got, _ := engine.CanonicalStateJSON(state)
	if string(want) != string(got) || !reflect.DeepEqual(events, history[len(history)-1:]) {
		t.Fatal("ordinary replay differs")
	}
	if _, _, _, err := engine.Apply(state, command, state.Rules, sources()); err == nil {
		t.Fatal("stale CAS applied twice")
	}
	input = ownedRallyPassInput(t, state)
	loaded, err = DiplomaticRuntimeFromWork(ctx, input, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.state.Results) != 0 {
		t.Fatal("proposed reaction credited before actual receipt")
	}
	memory, err = ReplayDiplomaticHistory(ctx, input, p, *loaded, diplomaticActualPage(input, loaded.state.Cursor, history))
	if err != nil {
		t.Fatal(err)
	}
	if len(memory.state.Results) != 1 || memory.state.Results[0].Accept != accept || memory.state.Results[0].ProposalID != "actual-offer" || len(memory.state.Pending) != 0 {
		t.Fatal("actual response chronology wrong")
	}
	if accept {
		if len(state.Diplomacy[0].ResearchStops) != 1 || state.Diplomacy[0].ResearchStops[0].ResearcherID != "enemy" {
			t.Fatal("accepted OFFER bound wrong researcher")
		}
	} else if len(state.Diplomacy[0].ResearchStops) != 0 {
		t.Fatal("rejection invented agreement")
	}
	// Persist drained result on a REAL terminal pass, never a bookkeeping noop.
	checkpoint, err = PrepareDiplomaticCheckpoint(ctx, input, p, memory)
	if err != nil {
		t.Fatal(err)
	}
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-pass", ActorPlayerID: "own", Type: engine.CommandPass, AI: checkpoint})
	input = ownedRallyPassInput(t, state)
	loaded, err = DiplomaticRuntimeFromWork(ctx, input, p)
	if err != nil || loaded == nil || len(loaded.state.Results) != 1 {
		t.Fatal("restart lost actual receipt", err)
	}
}
func diplomaticActualPage(input ControllerInput, from DiplomaticHistoryCursor, events []engine.Event) DiplomaticHistoryPage {
	page := DiplomaticHistoryPage{Schema: DiplomaticHistoryPageVersion, GameID: input.GameID, PlayerID: input.Projection.ViewerPlayerID, RulesHash: input.RulesHash, CatalogHash: input.CatalogHash, ThroughSequence: input.EventSequence, From: from, Next: DiplomaticHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}, Complete: true}
	for _, e := range events {
		if e.Sequence <= from.Sequence || e.AIObservations == nil {
			continue
		}
		ordinal := 0
		for _, f := range e.AIObservations.Diplomacy {
			if f.PlayerID != page.PlayerID {
				continue
			}
			f.Ordinal = ordinal
			ordinal++
			page.Diplomacy = append(page.Diplomacy, DiplomaticHistoryEntry{Sequence: e.Sequence, Revision: e.Sequence, Observation: f})
		}
	}
	return page
}

type actualDiplomaticHistorySource struct {
	input  ControllerInput
	events []engine.Event
}

func (s actualDiplomaticHistorySource) DiplomaticObservationHistory(ctx context.Context, gameID int64, playerID string, through int64, after DiplomaticHistoryCursor, limit int) (DiplomaticHistoryPage, error) {
	if err := ctx.Err(); err != nil {
		return DiplomaticHistoryPage{}, err
	}
	return diplomaticActualPage(s.input, after, s.events), nil
}
