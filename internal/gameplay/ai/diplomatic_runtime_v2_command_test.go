package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"reflect"
	"testing"
	"time"
)

// Source UpdateAttributes -> old-policy decay -> source new-strategy seam. The
// native phase proof is a typed integration protocol here; ordinary event/CAS/
// replay mechanics are actual production engine bodies, not supplied clocks.
func TestPersistentDiplomacyActualMultiTurnTrustAndRestart(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	state, _ := observedResearchStopsFixture(t)
	state.Diplomacy = nil
	state.Proposals = nil
	state.AIControl.CatalogHash = p.ContentHash()
	var err error
	state, err = engine.InitializeDiplomaticHistoryV2(state)
	if err != nil {
		t.Fatal(err)
	}
	in := ownedRallyPassInput(t, state)
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	retained, _, _ := InitializeOriginalStrategicPolicy(ctx, p, "P")
	m, err = AdvanceDiplomaticAttributesAndRegard(ctx, in, p, m, newDiplomaticAttributesBoundary(in))
	if err != nil {
		t.Fatal(err)
	}
	m, err = FinishDiplomaticTurn(ctx, in, p, m, newDiplomaticStrategyBoundary(in, retained))
	if err != nil {
		t.Fatal(err)
	}
	transition, err := PreparePersistentDiplomacyCheckpoint(ctx, in, p, m)
	if err != nil {
		t.Fatal(err)
	}
	var journal []engine.Event
	sources := func() engine.Sources {
		return engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("dip-v2"), RNG: noSettlementCheckpointRNG{}}
	}
	apply := func(actor, kind, body string, tr *engine.AIWorkTransition) {
		t.Helper()
		command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("actual-%d", state.EventSequence+1), ActorPlayerID: actor, Type: kind, Payload: json.RawMessage(body), AI: tr}
		before, _ := engine.CanonicalStateJSON(state)
		bad := command
		bad.Type = "invalid-body"
		if _, _, _, err := engine.Apply(state, bad, state.Rules, sources()); err == nil {
			t.Fatal("bad body accepted")
		}
		after, _ := engine.CanonicalStateJSON(state)
		if string(before) != string(after) {
			t.Fatal("failed body committed memory")
		}
		a, events, _, err := engine.Apply(state, command, state.Rules, sources())
		if err != nil {
			t.Fatal(err)
		}
		b, again, _, err := engine.Apply(state, command, state.Rules, sources())
		if err != nil {
			t.Fatal(err)
		}
		ar, _ := engine.CanonicalStateJSON(a)
		br, _ := engine.CanonicalStateJSON(b)
		if string(ar) != string(br) || !reflect.DeepEqual(events, again) || !reflect.DeepEqual(a.RNG, state.RNG) || a.RetailRNG.Calls != state.RetailRNG.Calls {
			t.Fatal("ordinary state/events/RNG replay differs")
		}
		if tr != nil {
			if _, _, _, err := engine.Apply(a, command, a.Rules, sources()); err == nil {
				t.Fatal("stale CAS accepted")
			}
		}
		state, err = engine.DecodeCanonicalStateJSON(ar)
		if err != nil {
			t.Fatal(err)
		}
		journal = append(journal, events...)
	}
	apply("own", engine.CommandEstablishContact, `{"target_player_id":"enemy"}`, transition)
	drain := func() PersistentDiplomacy {
		t.Helper()
		in = ownedRallyPassInput(t, state)
		loaded, err := PersistentDiplomacyFromWork(ctx, in, p)
		if err != nil || loaded == nil {
			t.Fatal("load", err)
		}
		source := persistentActualHistory{input: in, events: journal}
		step, err := PlanPersistentDiplomacy(ctx, in, p, *loaded, source)
		if err != nil {
			t.Fatal("drain", err)
		}
		if step.AttributesPending {
			step.Memory, err = AdvanceDiplomaticAttributesAndRegard(ctx, in, p, step.Memory, newDiplomaticAttributesBoundary(in))
			if err != nil {
				t.Fatal("actual attributes boundary", err)
			}
			step.NeedsStrategy = true
		}
		if step.NeedsStrategy {
			step.Memory, err = FinishDiplomaticTurn(ctx, in, p, step.Memory, newDiplomaticStrategyBoundary(in, retained))
			if err != nil {
				t.Fatal("source phase finish", err)
			}
			step, err = PlanPersistentDiplomacy(ctx, in, p, step.Memory, source)
			if err != nil {
				t.Fatal(err)
			}
		}
		if step.HistoryPending || step.NeedsStrategy {
			t.Fatal("current actual history not drained")
		}
		return step.Memory
	}
	m = drain()
	transition, err = PreparePersistentDiplomacyCheckpoint(ctx, in, p, m)
	if err != nil {
		t.Fatal(err)
	}
	apply("own", engine.CommandProposeAgreement, `{"proposal_id":"actual-peace","target_player_id":"enemy","kind":"peace"}`, transition)
	apply("enemy", engine.CommandRespondAgreement, `{"proposal_id":"actual-peace","accept":true}`, nil)
	for round := 2; round <= 25; round++ {
		m = drain()
		transition, err = PreparePersistentDiplomacyCheckpoint(ctx, in, p, m)
		if err != nil {
			t.Fatal(err)
		}
		apply("own", engine.CommandRoundComplete, `{}`, transition)
		m = drain()
		s := m.Snapshot()
		want := int64(500 + round - 1)
		if round >= 2 {
			want += 2
		}
		if want > 520 {
			want = 520
		}
		// First actual boundary uses DEFAULT +3, all later boundaries FRIEND +1;
		// source precondition trust<520 suppresses further increments at520.
		if s.Turn != round || s.Peers[0].Trust != want || s.Peers[0].Regard.LastDecayRound != int64(round) || s.Peers[0].DiplomacyState != "DIPLOMACY_MAKE_FRIEND" || !s.Peers[0].WarDesire.Known || s.Peers[0].WarDesire.Value {
			t.Fatalf("source actual round%d wanted trust%d got %+v", round, want, s.Peers[0])
		}
	}
	// Last summary joins the actual next end-of-turn body, never a repeated
	// contact or bookkeeping command.
	transition, err = PreparePersistentDiplomacyCheckpoint(ctx, in, p, m)
	if err != nil {
		t.Fatal(err)
	}
	apply("own", engine.CommandRoundComplete, `{}`, transition)
	if len(state.AIControl.Players[0].Data) > 60000 {
		t.Fatal("summary grew with lifetime ordinary history")
	}
}

type persistentActualHistory struct {
	input  ControllerInput
	events []engine.Event
}

func (s persistentActualHistory) DiplomaticObservationHistoryV2(ctx context.Context, gameID int64, actor string, through int64, from DiplomaticHistoryCursor, limit int) (DiplomaticHistoryPage, error) {
	if err := ctx.Err(); err != nil {
		return DiplomaticHistoryPage{}, err
	}
	page := DiplomaticHistoryPage{Schema: DiplomaticHistoryPageVersion2, GameID: gameID, PlayerID: actor, RulesHash: s.input.RulesHash, CatalogHash: s.input.CatalogHash, ThroughSequence: through, From: from, Next: DiplomaticHistoryCursor{Sequence: through, ActorOrdinal: -1}, Complete: true}
	for index := range s.events {
		event := &s.events[index]
		if event.Sequence > through || event.Sequence < from.Sequence || event.Sequence == from.Sequence && from.ActorOrdinal == -1 || event.AIObservations == nil {
			continue
		}
		ordinal := 0
		for _, f := range event.AIObservations.Diplomacy {
			if f.PlayerID != actor {
				continue
			}
			f.Ordinal = ordinal
			ordinal++
			if event.Sequence == from.Sequence && f.Ordinal <= from.ActorOrdinal {
				continue
			}
			if len(page.Diplomacy) == limit {
				last := page.Diplomacy[len(page.Diplomacy)-1]
				page.Next = DiplomaticHistoryCursor{Sequence: last.Sequence, ActorOrdinal: last.Observation.Ordinal}
				page.Complete = false
				return page, nil
			}
			page.Diplomacy = append(page.Diplomacy, DiplomaticHistoryEntry{Sequence: event.Sequence, Revision: event.Sequence, Observation: f})
		}
	}
	return page, nil
}

// >4096 actual ordinary bilateral facts, not a synthetic fact list or repeated
// contact noops. A human repeatedly proposes peace; the source-positive generic
// RejectPriority100 dominates its zero AcceptPriority. Every owner response
// retires a real proposal and carries the original work CAS through restart.
func TestPersistentDiplomacyActualLongNegotiationHistoryIsNotLifetimeMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("actual >4096-event restart acceptance")
	}
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	state, _ := observedResearchStopsFixture(t)
	state.Diplomacy = nil
	state.Proposals = nil
	state.AIControl.CatalogHash = p.ContentHash()
	var err error
	state, err = engine.InitializeDiplomaticHistoryV2(state)
	if err != nil {
		t.Fatal(err)
	}
	in := ownedRallyPassInput(t, state)
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	m, err = AdvanceDiplomaticAttributesAndRegard(ctx, in, p, m, newDiplomaticAttributesBoundary(in))
	if err != nil {
		t.Fatal(err)
	}
	m, err = FinishDiplomaticTurn(ctx, in, p, m, newDiplomaticStrategyBoundary(in, m.state.Strategy))
	if err != nil {
		t.Fatal(err)
	}
	tr, err := PreparePersistentDiplomacyCheckpoint(ctx, in, p, m)
	if err != nil {
		t.Fatal(err)
	}
	var journal []engine.Event
	apply := func(actor, kind string, raw json.RawMessage, tr *engine.AIWorkTransition) {
		t.Helper()
		c := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("negotiation-%d", state.EventSequence+1), ActorPlayerID: actor, Type: kind, Payload: raw, AI: tr}
		next, events, _, err := engine.Apply(state, c, state.Rules, engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("long-dip"), RNG: noSettlementCheckpointRNG{}})
		if err != nil {
			t.Fatal(err)
		}
		if next.RetailRNG.Calls != state.RetailRNG.Calls {
			t.Fatal("pure negotiation consumed native RNG")
		}
		bytes, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(bytes)
		if err != nil {
			t.Fatal(err)
		}
		journal = append(journal, events...)
	}
	apply("own", engine.CommandEstablishContact, json.RawMessage(`{"target_player_id":"enemy"}`), tr)
	const negotiations = 2050
	for n := 0; n < negotiations; n++ {
		raw, _ := json.Marshal(map[string]string{"proposal_id": fmt.Sprintf("human-offer-%d", n), "target_player_id": "own", "kind": "peace"})
		apply("enemy", engine.CommandProposeAgreement, raw, nil)
		in = ownedRallyPassInput(t, state)
		saved, err := PersistentDiplomacyFromWork(ctx, in, p)
		if err != nil || saved == nil {
			t.Fatal(err)
		}
		step, err := PlanPersistentDiplomacy(ctx, in, p, *saved, persistentActualHistory{input: in, events: journal})
		if err != nil {
			t.Fatal(err)
		}
		if !step.Known || step.Command == nil || step.Command.Type != engine.CommandRespondAgreement {
			t.Fatal("native generic response unavailable", step)
		}
		var response struct {
			Accept bool `json:"accept"`
		}
		if err := json.Unmarshal(step.Command.Payload, &response); err != nil || response.Accept {
			t.Fatal("literal generic RejectPriority100 lost", err)
		}
		apply("own", step.Command.Type, step.Command.Payload, step.Checkpoint)
		if len(state.AIControl.Players[0].Data) > 60000 {
			t.Fatal("private memory grew with lifetime history", n, len(state.AIControl.Players[0].Data))
		}
	}
	in = ownedRallyPassInput(t, state)
	saved, err := PersistentDiplomacyFromWork(ctx, in, p)
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanPersistentDiplomacy(ctx, in, p, *saved, persistentActualHistory{input: in, events: journal})
	if err != nil {
		t.Fatal(err)
	}
	summary := step.Memory.Snapshot()
	if summary.ResponseCount != negotiations || len(summary.Pending) != 0 || len(summary.Peers) != 1 || len(summary.Peers[0].LastNegotiations) != 1 || summary.LastResponse == nil || summary.LastResponse.ProposalID != "human-offer-2049" {
		t.Fatal("bounded actual latest result/term summary", summary)
	}
	if len(journal) <= 4096 {
		t.Fatal("fixture failed to cross lifetime log cap")
	}
}
