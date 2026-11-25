package engine

import (
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceResponseAuthorityBindsOnlyShownDirectionAndGeneration(t *testing.T) {
	const sender, first, second = "ai", "first", "second"
	one, two, three := 1, 2, 3
	s := State{
		Players:            []Player{{ID: sender, Controller: ControllerAI, Lifecycle: PlayerActive, NativeIndex: &one}, {ID: first, Controller: ControllerHuman, Lifecycle: PlayerActive, NativeIndex: &two}, {ID: second, Controller: ControllerHuman, Lifecycle: PlayerActive, NativeIndex: &three}},
		DiplomaticProtocol: &DiplomaticProtocolState{Policies: []DiplomaticParticipantPolicy{{PlayerID: sender}, {PlayerID: first}, {PlayerID: second}}},
		NativeSourceTurn:   &NativeSourceTurnState{Stage: NativeSourceStageDispatch, Events: &NativeSourceEventFrontier{SelectedActor: sender, Queue: []NativeSourceEvent{{Serial: 9, Kind: NativeSourceEventProposalReady, Actor: sender, SubjectID: second}}}},
		NativeDiplomacy:    &NativeDiplomacyState{Actors: []NativeDiplomaticParticipant{{PlayerID: sender}}},
	}
	s.Phase.Mode, s.Phase.Turn, s.Phase.ActivePlayerOrder = turns.ModeSequential, 2, []string{sender, first, second}
	ref := NativeSourceCallbackReference{Actor: sender, FrameTurn: 2}
	a := NativeNegotiationCycle{PeerID: first, ReactionResult: &ref, Offer: &NativeNegotiationOffer{ProposalID: "dip:1:2:2", Generation: 2, Terms: &nativePeaceTerms, Ready: true, Shown: true, ReadySerial: 7, ShownSerial: 8}}
	b := NativeNegotiationCycle{PeerID: second, ReactionResult: &ref, Offer: &NativeNegotiationOffer{ProposalID: "dip:1:3:1", Generation: 1, Terms: &nativePeaceTerms, ReadySerial: 9, ShownSerial: 10}}
	n := &NativeSourceNegotiations{Callback: ref, OutstandingProposals: 2, Traversal: &NativeNegotiationTraversal{Cycles: []NativeNegotiationCycle{a, b}}}
	s.NativeDiplomacy.Actors[0].Negotiations = n
	for _, c := range n.Traversal.Cycles {
		d := nativeDirection(s.DiplomaticProtocol, sender, c.PeerID, true)
		d.Generation = c.Offer.Generation
		d.Latest = &DiplomaticNegotiation{Proposal: DiplomaticProposal{ID: c.Offer.ProposalID, ProtocolGeneration: d.Generation, Kind: "peace", FromPlayerID: sender, ToPlayerID: c.PeerID, CreatedTurn: 2}, Stage: diplomaticAwaitReceiver}
	}
	allows := func(actor, id string) bool {
		raw, err := json.Marshal(respondAgreementPayload{ProposalID: id, Accept: true})
		if err != nil {
			t.Fatal(err)
		}
		return AllowsNativeSourceProposalResponse(s, actor, CommandRespondAgreement, raw)
	}
	if !NativeSourceProposalWaiting(s, sender) || !allows(first, a.Offer.ProposalID) || allows(second, b.Offer.ProposalID) || allows(first, "dip:1:2:1") || allows(second, a.Offer.ProposalID) {
		t.Fatal("not exactly the shown receiver and directional generation could respond")
	}
	b.Offer.Shown = true
	b.Offer.Ready = true
	if allows(first, a.Offer.ProposalID) || allows(second, b.Offer.ProposalID) {
		t.Fatal("two concurrently shown awaiting offers granted response authority")
	}
	b.Offer.Shown = false
	firstDirection := nativeDirection(s.DiplomaticProtocol, sender, first, false)
	firstDirection.Latest.Stage = diplomaticReceiverRejected
	if NativeSourceProposalWaiting(s, sender) || allows(first, a.Offer.ProposalID) {
		t.Fatal("already answered offer still suspended the sender or allowed a response")
	}
}

func TestNativeCompletedNegotiationCauseUsesLastCompletionNotCycleBirth(t *testing.T) {
	reject := NativeSourceCallbackReference{EventSerial: 20, FrameGeneration: 50, SubjectID: "first"}
	end := NativeSourceCallbackReference{EventSerial: 14, FrameGeneration: 40, SubjectID: "second"}
	n := &NativeSourceNegotiations{Traversal: &NativeNegotiationTraversal{Complete: true, Cycles: []NativeNegotiationCycle{
		{PeerID: "first", MotivationSerial: 6, Offer: &NativeNegotiationOffer{Rejection: &NativeOfferRejection{}, Continued: &reject}},
		{PeerID: "second", ReactionResult: &end},
	}}}
	if cause, ok := nativeCompletedNegotiationCause(n); !ok || cause != reject {
		t.Fatalf("Director released from %v instead of the last actual peer completion", cause)
	}
}

func TestNativeSourceArbitrationRetainsEarlierWinnerAcrossReaction(t *testing.T) {
	present := func(kind, tone string, priority int64) diplomacy.OriginalProposalAssessment {
		return diplomacy.OriginalProposalAssessment{PreCallbacks: []diplomacy.OriginalProposalCallbackAssessment{{
			Availability: diplomacy.OriginalProposalPresent, Candidate: &diplomacy.OriginalProposalCandidate{Kind: kind, Priority: priority, Tone: tone},
		}}}
	}
	peace := present("peace", "kind", 150)
	if winner, err := nativeSourceArbitrateProposal(peace, present("request-withdraw-troops", "angry", 150)); err != nil || winner == nil || winner.Kind != "peace" {
		t.Fatalf("lost genuine earlier winning terms: %v, %v", winner, err)
	}
	if winner, err := nativeSourceArbitrateProposal(peace, present("request-withdraw-troops", "angry", 151)); err == nil || winner != nil {
		t.Fatalf("filtered out a later winning unsupported term: %v, %v", winner, err)
	}
	unknown := diplomacy.OriginalProposalAssessment{PreCallbacks: []diplomacy.OriginalProposalCallbackAssessment{{Availability: diplomacy.OriginalProposalUnavailable}}}
	if winner, err := nativeSourceArbitrateProposal(peace, unknown); err == nil || winner != nil {
		t.Fatalf("treated unresolved Reaction as known-none: %v, %v", winner, err)
	}
}

func TestNativeSourceNegotiationQueueKeepsPeerContinuationsAcrossDecode(t *testing.T) {
	const ai, a, b = "ai", "first", "second"
	one, two, three := 1, 2, 3
	zero := uint32(0)
	absences, err := rules.CompileCombatModifierAbsence("script.slc", func(string) ([]byte, error) {
		return []byte(`HandleEvent(NewProposal) 'Default_ProposalResponseEvent' pre { ConsiderResponse(player[0].owner, player[1].owner, 10, 1, 1, 1, 1); }
HandleEvent(Reject) 'Default_ThreatResponseEvent' pre { ConsiderResponse(player[0].owner, player[1].owner, 10, 1, 1, 1, 1); }`), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.RuntimeRules{NativeFairMotivationsVersion: rules.NativeFairMotivationsVersion, CombatModifierAbsence: absences}
	s := State{
		Players:            []Player{{ID: ai, Controller: ControllerAI, Lifecycle: PlayerActive, NativeIndex: &one}, {ID: a, Controller: ControllerHuman, Lifecycle: PlayerActive, NativeIndex: &two}, {ID: b, Controller: ControllerHuman, Lifecycle: PlayerActive, NativeIndex: &three}},
		DiplomaticProtocol: &DiplomaticProtocolState{Policies: []DiplomaticParticipantPolicy{{PlayerID: ai}, {PlayerID: a}, {PlayerID: b}}, Pacts: []DiplomaticPact{{Kind: "peace", FromPlayerID: ai, ToPlayerID: b, Generation: 1, StartedTurn: 2}}},
		NativeDiplomacy:    &NativeDiplomacyState{CatalogHash: "catalog"},
		NativeSourceTurn:   &NativeSourceTurnState{Generation: 50, Stage: NativeSourceStageDispatch, Events: &NativeSourceEventFrontier{NextSerial: 15, SelectedActor: ai}},
	}
	s.Phase.Turn, s.Rules.ContentHash = 2, "rules"
	ensureRelation(&s, ai, b).Treaty = "peace"
	start := NativeSourceCallbackReference{Actor: ai, EventActor: ai, EventSerial: 2, FrameTurn: 2, PlayerRound: 2, ParticipantInvocation: 2, FrameGeneration: 3, RulesHash: "rules", ProgramHash: "catalog", NativeIdentityHash: "identity", FrameStage: NativeSourceStageCallback, Version: rules.NativeSourceEventsVersion}
	ref := func(kind NativeSourceEventKind, peer string, serial uint64) *NativeSourceCallbackReference {
		out := start
		out.SubjectID, out.EventSerial, out.FrameGeneration, out.EventKind = peer, serial, serial*2, kind
		if callbacks := nativeNegotiationCallbacks(kind, r); len(callbacks) != 0 {
			out.Callback, out.CallbackOrdinal = callbacks[len(callbacks)-1], len(callbacks)-1
		} else if kind == NativeSourceEventProposalRejected {
			out.Callback, out.CallbackOrdinal = NativeSourceCallbackRejectProposal, len(nativeSourceRejectCallbacks)-1
		} else {
			out.Callback = NativeSourceCallbackKind(kind)
		}
		return &out
	}
	row := NativeDiplomaticParticipant{
		PlayerID: ai, BeginCaches: &NativeDiplomaticBeginCaches{Motivations: []diplomacy.DiplomaticMotivation{{Kind: diplomacy.MotivationDesireMakeFriend}}},
		Negotiations: &NativeSourceNegotiations{Callback: start, OutstandingProposals: 2, Traversal: &NativeNegotiationTraversal{
			Visits: []NativeNegotiationVisit{{PeerID: a, NativeIndex: 2, Eligible: true}, {PeerID: b, NativeIndex: 3, Eligible: true}},
			Cycles: []NativeNegotiationCycle{
				{PeerID: a, MotivationSerial: 3, ReactionSerial: 4, MotivationResult: ref(NativeSourceEventDesireMotivation, a, 3), ReactionResult: ref(NativeSourceEventReactionMotivation, a, 4), Offer: &NativeNegotiationOffer{Terms: &nativePeaceTerms, Generation: 1, ProposalID: "dip:1:2:1", ReadySerial: 7, ShownSerial: 8, Ready: true, Shown: true, Rejection: &NativeOfferRejection{ToggleSerial: 12, RejectSerial: 13}}},
				{PeerID: b, MotivationSerial: 5, ReactionSerial: 6, MotivationResult: ref(NativeSourceEventDesireMotivation, b, 5), ReactionResult: ref(NativeSourceEventReactionMotivation, b, 6), Offer: &NativeNegotiationOffer{Terms: &nativePeaceTerms, Generation: 1, ProposalID: "dip:1:3:1", ReadySerial: 9, ShownSerial: 10, Ready: true, Shown: true, ContinueSerial: 14}},
			},
		}},
	}
	row.BeginCaches.LastMotivation[two], row.BeginCaches.LastMotivation[three] = &zero, &zero
	s.NativeDiplomacy.Actors = []NativeDiplomaticParticipant{row}
	for _, c := range row.Negotiations.Traversal.Cycles {
		d := nativeDirection(s.DiplomaticProtocol, ai, c.PeerID, true)
		d.Generation = 1
		d.Latest = &DiplomaticNegotiation{Proposal: DiplomaticProposal{ID: c.Offer.ProposalID, ProtocolGeneration: 1, Kind: "peace", FromPlayerID: ai, ToPlayerID: c.PeerID, CreatedTurn: 2}, Stage: diplomaticReceiverRejected, ResponsePlayerID: c.PeerID, ResponseAccept: new(bool)}
		if c.PeerID == b {
			d.Latest.Stage, d.Latest.ResolvedTurn, *d.Latest.ResponseAccept = diplomaticAccepted, &s.Phase.Turn, true
		}
	}
	event := func(kind NativeSourceEventKind, peer string, serial uint64, index *uint32) NativeSourceEvent {
		return NativeSourceEvent{Kind: kind, Actor: ai, SubjectID: peer, Turn: 2, PlayerRound: 2, Serial: serial, NegotiationIndex: index}
	}
	frontier := s.NativeSourceTurn.Events
	frontier.Queue = []NativeSourceEvent{
		event(NativeSourceEventAIFinishBegin, "", 11, nil),
		event(NativeSourceEventToggleInitiative, a, 12, &zero),
		event(NativeSourceEventProposalRejected, a, 13, &zero),
		event(NativeSourceEventContinueDiplomacy, b, 14, &zero),
	}
	check := func(candidate NativeDiplomaticParticipant) error {
		s.NativeDiplomacy.Actors[0] = candidate
		live, first, err := nativeNegotiationTailFrontier(frontier, ai)
		if err != nil {
			return err
		}
		return validateNativeNegotiationCycles(s, candidate, r, live, first)
	}
	reload := func(row NativeDiplomaticParticipant) NativeDiplomaticParticipant {
		t.Helper()
		raw, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		var loaded NativeDiplomaticParticipant
		if err := json.Unmarshal(raw, &loaded); err != nil {
			t.Fatal(err)
		}
		return loaded
	}
	row = reload(row)
	if err := check(row); err != nil {
		t.Fatalf("reloaded queued reject and accept failed: %v", err)
	}
	unanswered := cloneNativeDiplomaticParticipant(row)
	unanswered.Negotiations.Traversal.Cycles[0].Offer.Rejection = nil
	first := nativeDirection(s.DiplomaticProtocol, ai, a, false).Latest
	original, originalQueue := *first, frontier.Queue
	first.Stage, first.ResponsePlayerID, first.ResponseAccept = diplomaticAwaitReceiver, "", nil
	frontier.Queue = []NativeSourceEvent{originalQueue[0], originalQueue[3]}
	if err := check(unanswered); err == nil {
		t.Fatal("later peer crossed the first unanswered Shown pause")
	}
	*first, frontier.Queue = original, originalQueue
	frontier.Queue[2], frontier.Queue[3] = frontier.Queue[3], frontier.Queue[2]
	if err := check(row); err == nil {
		t.Fatal("accepted Continue ahead of older Reject TAIL")
	}
	frontier.Queue[2], frontier.Queue[3] = frontier.Queue[3], frontier.Queue[2]
	actualReject := frontier.Queue[2]
	frontier.Queue[2] = event(NativeSourceEventAIFinishBegin, "", actualReject.Serial, nil)
	if err := check(row); err == nil {
		t.Fatal("accepted unrelated work in place of the exact Reject TAIL")
	}
	frontier.Queue[2] = actualReject
	frontier.Queue = append(frontier.Queue[:2:2], frontier.Queue[3:]...)
	if err := check(row); err == nil {
		t.Fatal("lost Reject TAIL was accepted")
	}

	// Complete the receiver's rejection through the real sender-close shape.
	// Only the accepted peer appends the extra end-iterator Reaction.
	endIndex := uint32(1)
	frontier.NextSerial, frontier.Queue = 17, []NativeSourceEvent{event(NativeSourceEventReactionMotivation, b, 16, &endIndex)}
	n := row.Negotiations
	ca, cb := &n.Traversal.Cycles[0], &n.Traversal.Cycles[1]
	ca.Offer.Rejection.Toggled = true
	ca.Offer.Rejection.Closed = ref(NativeSourceEventProposalRejected, a, 13)
	ca.Offer.ContinueSerial, ca.Offer.Continued = 15, ref(NativeSourceEventContinueDiplomacy, a, 15)
	cb.Offer.Continued = ref(NativeSourceEventContinueDiplomacy, b, 14)
	rejected := nativeDirection(s.DiplomaticProtocol, ai, a, false).Latest
	rejected.Stage, rejected.ResolvedTurn, rejected.ResponsePlayerID = diplomaticSenderRejected, &s.Phase.Turn, ai
	row.SourceOfferHistory = []nativeSourceOfferReceipt{
		{ProposalID: cb.Offer.ProposalID, Generation: 1, Terms: nativePeaceTerms, Stage: diplomaticAccepted, Continued: *cb.Offer.Continued},
		{ProposalID: ca.Offer.ProposalID, Generation: 1, Terms: nativePeaceTerms, Stage: diplomaticSenderRejected, Continued: *ca.Offer.Continued},
	}
	row.BeginCaches.LastMotivation[two], row.BeginCaches.LastMotivation[three] = nil, nil
	n.OutstandingProposals--
	n.Traversal.Cycles = append(n.Traversal.Cycles, NativeNegotiationCycle{PeerID: b, Index: 1, ReactionSerial: 16})
	row = reload(row)
	if err := check(row); err != nil {
		t.Fatalf("reloaded per-peer continuation failed: %v", err)
	}
	round := int32(2)
	if err := validateNativeSourceOfferHistory(s, row, &NativeParticipantCursor{SourceRound: &round, Invocation: 2, NativeIdentityHash: "identity"}, r); err != nil {
		t.Fatalf("same-invocation outcomes on different directions were lost: %v", err)
	}
	wrong := cloneNativeDiplomaticParticipant(row)
	wrong.Negotiations.Traversal.Cycles[2].PeerID, frontier.Queue[0].SubjectID = a, a
	if err := check(wrong); err == nil {
		t.Fatal("rejected peer stole accepted peer's successor")
	}
}

func TestNativeNegotiationTailFrontierPreservesAfterCurrent(t *testing.T) {
	const actor = "ai"
	tail := NativeSourceEvent{Serial: 8, Actor: actor, Kind: NativeSourceEventProposalReady}
	older := NativeSourceEvent{Serial: 7, Actor: actor, Kind: NativeSourceEventAIFinishBegin}
	child := NativeSourceEvent{Serial: 14, Actor: actor, Kind: NativeSourceEventMakePop}
	frontier := &NativeSourceEventFrontier{Current: &older, NextSerial: 15, Queue: []NativeSourceEvent{child, tail}}
	live, first, err := nativeNegotiationTailFrontier(frontier, actor)
	if err != nil || first != older.Serial || !live[child.Serial] {
		t.Fatalf("valid AfterCurrent ahead of TAIL failed: %v", err)
	}
	frontier.Current, frontier.Queue = &tail, []NativeSourceEvent{child, older}
	if _, _, err := nativeNegotiationTailFrontier(frontier, actor); err == nil {
		t.Fatal("negotiation TAIL overtook older work")
	}
}
