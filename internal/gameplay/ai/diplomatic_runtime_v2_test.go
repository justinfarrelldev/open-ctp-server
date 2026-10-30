package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"strings"
	"testing"
)

func persistentDiplomacyProgram(t *testing.T) *rules.OriginalAIProgram {
	t.Helper()
	files := originalPolicyTestFiles()
	files["personalities.txt"] = []byte("P0 {} P { Discovery:Economic Conquest:Passive Alignment:Good Trustworthiness:Lawful }")
	files["strategies.txt"] = []byte("STRATEGY_BARBARIAN { DesireMakeFriend 1000 DesireGold 900 } STRATEGY_ECONOMIC_DEFAULT { DesireMakeFriend 1000 DesireGold 900 }")
	files["diplomacyproposal.txt"] = []byte("PROPOSAL_TREATY_PEACE {} PROPOSAL_TREATY_TRADE_PACT {}")
	var text strings.Builder
	text.WriteString("DIPLOMACY_DEFAULT { NoWarTrustBonus 3 PreemptiveAttackRegardCost -10 PreemptiveAttackTrustCost -50 ")
	text.WriteString("ProposalElement { Proposal PROPOSAL_TREATY_PEACE AcceptPriority 0 RejectPriority 100 ViolationRegardCost -20 ViolationTrustCost -2 } ProposalElement { Proposal PROPOSAL_TREATY_TRADE_PACT ViolationRegardCost -30 ViolationTrustCost -3 } ")
	for _, name := range []string{"ScenarioEvent", "MilitaryPowerEvent", "MilitarySafetyEvent", "DiplomacyEvent", "GoldEvent", "KnowledgeEvent", "ProductionEvent"} {
		text.WriteString(name + " { PositiveDecay 0.5 NegativeDecay 0.5 } ")
	}
	text.WriteString("} DIPLOMACY_MAKE_FRIEND { Inherit DIPLOMACY_DEFAULT NoWarTrustBonus 1 } DIPLOMACY_PROVOKE_WAR { Inherit DIPLOMACY_DEFAULT }")
	files["diplomacy.txt"] = []byte(text.String())
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	p, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Actual turn-boundary producer is covered by engine tests; this literal source
// fixture checks pre-decay cache chronology and the distinct new-strategy seam.
func TestPersistentDiplomacySourceAttributesBeforeDecayAndNewStrategy(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	input := diplomaticRuntimeInput(p)
	input.Projection.Diplomacy.DiplomaticHistoryVersion = engine.AIDiplomaticObservationVersion2
	m, err := NewPersistentDiplomacy(ctx, input, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := FinishDiplomaticTurn(ctx, input, p, m, nil); err == nil {
		t.Fatal("new strategy proof invented")
	}
	retained, _, err := InitializeOriginalStrategicPolicy(ctx, p, "P")
	if err != nil {
		t.Fatal(err)
	}
	m, err = AdvanceDiplomaticAttributesAndRegard(ctx, input, p, m, newDiplomaticAttributesBoundary(input))
	if err != nil {
		t.Fatal(err)
	}
	proof := newDiplomaticStrategyBoundary(input, retained)
	m, err = FinishDiplomaticTurn(ctx, input, p, m, proof)
	if err != nil {
		t.Fatal(err)
	}
	input.EventSequence = 1
	input.Projection.Revision = 1
	page := DiplomaticHistoryPage{Schema: DiplomaticHistoryPageVersion2, GameID: 44, PlayerID: "own", RulesHash: input.RulesHash, CatalogHash: input.CatalogHash, ThroughSequence: 1, From: DiplomaticHistoryCursor{ActorOrdinal: -1}, Next: DiplomaticHistoryCursor{Sequence: 1, ActorOrdinal: -1}, Complete: true, Diplomacy: []DiplomaticHistoryEntry{{Sequence: 1, Revision: 1, Observation: engine.AIDiplomaticObservation{PlayerID: "own", Turn: 1, Kind: "contact", FromPlayerID: "own", ToPlayerID: "enemy"}}}}
	m, err = ReplayPersistentDiplomacy(ctx, input, p, m, page)
	if err != nil {
		t.Fatal(err)
	}
	s := m.Snapshot()
	if s.Peers[0].Trust != 500 || s.Peers[0].Regard.Effective != 500 {
		t.Fatal("source constructor regard stays cached until actual RecomputeRegard", s.Peers[0])
	}
	input.EventSequence = 2
	input.Projection.Revision = 2
	input.Projection.Turn = 2
	page.From = m.Snapshot().Cursor
	page.ThroughSequence = 2
	page.Next = DiplomaticHistoryCursor{Sequence: 2, ActorOrdinal: -1}
	page.Diplomacy = []DiplomaticHistoryEntry{{Sequence: 2, Revision: 2, Observation: engine.AIDiplomaticObservation{PlayerID: "own", Turn: 2, Kind: "turn-start", FromPlayerID: "own", ToPlayerID: "own"}}}
	m, err = ReplayPersistentDiplomacy(ctx, input, p, m, page)
	if err != nil {
		t.Fatal(err)
	}
	s = m.Snapshot()
	if !s.AttributesPending || s.NeedsStrategy || s.Peers[0].Regard.LastDecayRound != -1 {
		t.Fatal("year marker falsely executed attributes", s)
	}
	m, err = AdvanceDiplomaticAttributesAndRegard(ctx, input, p, m, newDiplomaticAttributesBoundary(input))
	if err != nil {
		t.Fatal(err)
	}
	s = m.Snapshot()
	if !s.NeedsStrategy || s.Peers[0].Regard.LastDecayRound != 2 || !s.Peers[0].WarDesire.Known || s.Peers[0].WarDesire.Value {
		t.Fatal("actual BeginTurn cache/decay chronology", s)
	}
	m, err = FinishDiplomaticTurn(ctx, input, p, m, newDiplomaticStrategyBoundary(input, retained))
	if err != nil {
		t.Fatal(err)
	}
	s = m.Snapshot()
	if s.NeedsStrategy || s.Peers[0].DiplomacyState != "DIPLOMACY_MAKE_FRIEND" || len(s.Motivations) != 2 || s.Motivations[0].Kind != "gold" {
		t.Fatal("source new diplomacy/motivation priorities", s)
	}
}

func TestPersistentDiplomacyViolationRecomputesBeforeCancellationButPreemptiveOnlyLogs(t *testing.T) {
	// Source LogViolationEvent(CEASEFIRE)->PEACE then TRADE: recompute BEFORE
	// cancelling each pact; preemptive cost afterwards does NOT recompute.
	// Literal current default costs peace(-20,-2), trade(-30,-3), preemptive(-10,-50).
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = engine.AIDiplomaticObservationVersion2
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	peer, err := persistentPeer(&m.state, "enemy")
	if err != nil {
		t.Fatal(err)
	}
	peer.Contact = true
	peer.History.PeaceActive = true
	peer.Trade = true
	fact := engine.AIDiplomaticObservation{PlayerID: "own", Turn: 1, Kind: "hot-attack", FromPlayerID: "enemy", ToPlayerID: "own", Evidence: &engine.DiplomaticEventEvidence{Peace: true, Trade: true}}
	if err := applyPersistentDiplomaticFact(ctx, p, &m.state, DiplomaticHistoryEntry{Sequence: 1, Revision: 1, Observation: fact}); err != nil {
		t.Fatal(err)
	}
	peer = &m.state.Peers[0]
	if peer.Trust != 445 || peer.Regard.Effective != 650 || peer.RegardBase != 700 || len(peer.RegardBasis.Buckets) != 2 || len(peer.Influences.Buckets) != 3 || peer.History.PeaceActive || peer.Trade {
		t.Fatal("native callback/cache chronology", *peer)
	}
}

func TestPersistentDiplomacyKeepsActualFirstWarEndAcrossPeaceRenewalAndNewWar(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = engine.AIDiplomaticObservationVersion2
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
	apply := func(kind string, turn int, mutate func(*engine.AIDiplomaticObservation)) {
		t.Helper()
		f := engine.AIDiplomaticObservation{PlayerID: "own", Turn: turn, Kind: kind, FromPlayerID: "own", ToPlayerID: "enemy"}
		if mutate != nil {
			mutate(&f)
		}
		if err := applyPersistentDiplomaticFact(ctx, p, &m.state, DiplomaticHistoryEntry{Sequence: 1, Revision: 1, Observation: f}); err != nil {
			t.Fatal(err)
		}
	}
	apply("war", 1, nil)
	apply("peace", 1, nil)
	apply("turn-start", 2, func(f *engine.AIDiplomaticObservation) { f.ToPlayerID = "own" })
	terms := func(f *engine.AIDiplomaticObservation) { f.ProposalID = "renewal"; f.Term = "peace"; f.CreatedTurn = 2 }
	apply("proposed", 2, terms)
	apply("responded", 2, func(f *engine.AIDiplomaticObservation) {
		terms(f)
		f.Accept = true
		f.Evidence = &engine.DiplomaticEventEvidence{Peace: true}
	})
	if end := m.state.Peers[0].History.WarEnd; end == nil || *end != 1 {
		t.Fatal("peace renewal invented a new war-end date", end)
	}
	apply("war", 2, nil)
	if end := m.state.Peers[0].History.WarEnd; end == nil || *end != 1 {
		t.Fatal("new war erased known prior actual end", end)
	}
}

func TestPersistentDiplomacyCannotFabricateConstructorForLaterForeignBirth(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = engine.AIDiplomaticObservationVersion2
	in.Projection.Players = []visibility.PlayerIdentity{{ID: "own"}, {ID: "enemy"}}
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	fact := engine.AIDiplomaticObservation{PlayerID: "own", Turn: 1, Kind: "contact", FromPlayerID: "later-rebels", ToPlayerID: "own"}
	if err := applyPersistentDiplomaticFact(ctx, p, &m.state, DiplomaticHistoryEntry{Sequence: 1, Revision: 1, Observation: fact}); err == nil {
		t.Fatal("later unknown birth inherited invented constructor500/trust500")
	}
}

func TestPersistentDiplomacyUnsupportedObservableEffectsStayUnknownNotZero(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = engine.AIDiplomaticObservationVersion2
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	peer, err := persistentPeer(&m.state, "enemy")
	if err != nil {
		t.Fatal(err)
	}
	peer.Contact = true
	fact := engine.AIDiplomaticObservation{PlayerID: "own", Turn: 1, Kind: "territorial-entry", FromPlayerID: "enemy", ToPlayerID: "own"}
	if err := applyPersistentDiplomaticFact(ctx, p, &m.state, DiplomaticHistoryEntry{Sequence: 1, Revision: 1, Observation: fact}); err != nil {
		t.Fatal(err)
	}
	if m.state.Peers[0].RegardComplete || m.state.Peers[0].TrustComplete {
		t.Fatal("unported actual local callback became known zero")
	}
	m, err = AdvanceDiplomaticAttributesAndRegard(ctx, in, p, m, newDiplomaticAttributesBoundary(in))
	if err != nil {
		t.Fatal(err)
	}
	if m.state.FriendCountKnown || m.state.EnemyCountKnown || m.state.Peers[0].WarDesire.Known || m.state.Peers[0].WarDesire.Value {
		t.Fatal("partial subtotal used as complete count/regard/trust", m.state)
	}
	m, err = FinishDiplomaticTurn(ctx, in, p, m, newDiplomaticStrategyBoundary(in, m.state.Strategy))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.state.Motivations) != 1 || m.state.Motivations[0].Kind != "gold" || m.state.Peers[0].RegardComplete || m.state.Peers[0].DiplomacyState != "DIPLOMACY_MAKE_FRIEND" {
		t.Fatal("zero-dependent motivation, recertification, or independently decisive friend state", m.state)
	}
}

func TestPersistentDiplomacyKeepsOppositeDirectionalLatestNegotiations(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = engine.AIDiplomaticObservationVersion2
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"proposed", "responded"} {
		for n, from := range []string{"own", "enemy"} {
			to := "own"
			if from == "own" {
				to = "enemy"
			}
			f := engine.AIDiplomaticObservation{PlayerID: "own", Turn: 1, Kind: kind, FromPlayerID: from, ToPlayerID: to, ProposalID: []string{"out", "in"}[n], Term: "peace", CreatedTurn: 1}
			if kind == "responded" {
				f.Evidence = &engine.DiplomaticEventEvidence{}
			}
			if err := applyPersistentDiplomaticFact(ctx, p, &m.state, DiplomaticHistoryEntry{Sequence: 1, Revision: 1, Observation: f}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(m.state.Pending) != 0 || len(m.state.Peers[0].LastNegotiations) != 2 {
		t.Fatal("opposite response replaced other directional result", m.state.Peers[0].LastNegotiations)
	}
}

func TestPersistentDiplomacyOwnsActualResponseEvidence(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = engine.AIDiplomaticObservationVersion2
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	f := engine.AIDiplomaticObservation{PlayerID: "own", Turn: 1, Kind: "proposed", FromPlayerID: "own", ToPlayerID: "enemy", ProposalID: "p", Term: "peace", CreatedTurn: 1}
	if err := applyPersistentDiplomaticFact(ctx, p, &m.state, DiplomaticHistoryEntry{Sequence: 1, Revision: 1, Observation: f}); err != nil {
		t.Fatal(err)
	}
	f.Kind = "responded"
	f.Evidence = &engine.DiplomaticEventEvidence{Peace: true}
	f.Accept = true
	if err := applyPersistentDiplomaticFact(ctx, p, &m.state, DiplomaticHistoryEntry{Sequence: 2, Revision: 2, Observation: f}); err != nil {
		t.Fatal(err)
	}
	f.Evidence.Peace = false
	if !m.Snapshot().LastResponse.Evidence.Peace {
		t.Fatal("caller-owned actual event aliased private summary")
	}
}
