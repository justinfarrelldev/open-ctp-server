package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceAIRecipientEndEmbargoRequiresSourceWinner(t *testing.T) {
	income, priority := int64(0), int64(200)
	facts := diplomacy.OriginalProposalAvailabilityFacts{
		Income: &income, ReceiverEmbargo: diplomacy.DiplomaticKnown(true), EndEmbargoTimeout: diplomacy.DiplomaticKnown(false),
		AtWar: diplomacy.DiplomaticKnown(false), PublicAtLeastColdwar: diplomacy.DiplomaticKnown(true),
		SendPriorities: map[string]*int64{nativeEndEmbargoRecord: &priority},
	}
	ctx := context.Background()
	motivation, err := diplomacy.AssessOriginalProposalCandidates(ctx, diplomacy.OriginalDesireMotivation, diplomacy.MotivationDesireGold, facts)
	if err != nil {
		t.Fatal(err)
	}
	for _, joined := range []bool{false, true} {
		facts.BorderIncursion.Known = joined
		reaction, err := diplomacy.AssessOriginalProposalCandidates(ctx, diplomacy.OriginalReactionMotivation, "", facts)
		if err != nil {
			t.Fatal(err)
		}
		winner, err := nativeSourceArbitrateProposal(motivation, reaction)
		if !joined {
			if err == nil || winner != nil {
				t.Fatal("recipient support bypassed unresolved sender REACTION")
			}
			continue
		}
		if err != nil || winner == nil || winner.Kind != nativeEndEmbargoTerms.Kind || winner.Priority != priority || winner.Tone != "equal" {
			t.Fatalf("did not retain the original End Embargo winner: %v, %v", winner, err)
		}
	}
}

func TestNativeSourceEndEmbargoResponsePrecedence(t *testing.T) {
	for _, tc := range []struct {
		accept, reject        int64
		wantAccept, wantKnown bool
	}{
		{110, 100, true, true}, {100, 100, true, true}, {99, 100, false, true},
		{30, 50, false, true}, {30, 49, true, true}, {0, 100, false, true}, {0, 0, false, false}, {0, 10, false, false},
	} {
		accept, known := nativeSourceEndEmbargoResponseWinner(tc.accept, tc.reject)
		if accept != tc.wantAccept || known != tc.wantKnown {
			t.Errorf("priorities %d/%d: got %t/%t, want %t/%t", tc.accept, tc.reject, accept, known, tc.wantAccept, tc.wantKnown)
		}
	}
}

func releasedNativeResponseRules(t *testing.T) *rules.RuntimeRules {
	t.Helper()
	files := make(map[string][]byte)
	for _, name := range rules.OriginalAIFilenames() {
		files[name] = []byte("ROOT {}")
	}
	for _, name := range []string{"diplomacy.txt", "diplomacyproposal.txt"} {
		var err error
		files[name], err = os.ReadFile(filepath.Join("../../../ctp2/ctp2_released_game/ctp2_data/default/aidata", name))
		if err != nil {
			t.Fatal(err)
		}
	}
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := rules.CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	absences, err := rules.CompileCombatModifierAbsence("diplomacy.slc", func(string) ([]byte, error) {
		return os.ReadFile("../../../ctp2/ctp2_released_game/ctp2_data/default/gamedata/diplomacy.slc")
	})
	if err != nil {
		t.Fatal(err)
	}
	return &rules.RuntimeRules{NativeController: &rules.RuntimeNativeController{Version: rules.NativeParticipantLifecycleVersion, Catalog: raw, CatalogHash: hash},
		NativeSourceEventsVersion: rules.NativeSourceEventsVersion, NativeDiplomaticTermsVersion: rules.NativeDiplomaticTermsVersion, CombatModifierAbsence: absences}
}

func TestNativeSourceEndEmbargoResponseUsesRecipientPolicyAndRegard(t *testing.T) {
	program, err := releasedNativeResponseRules(t).NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	s := nativeSourceAIRecipientWindowFixture()
	row := nativeDiplomaticParticipantFor(&s, "recipient")
	peer := diplomacy.ParticipantPeerFor(&row.Core, "sender")
	for _, tc := range []struct {
		name, policy          string
		complete              bool
		public, effective     int64
		mutual, accept, known bool
	}{
		{"released 110 beats 100", "DIPLOMACY_DEFAULT", true, 500, 900, false, true, true},
		{"no fallback to sender or default policy", "MISSING", true, 500, 500, false, false, false},
		{"unknown public regard", "DIPLOMACY_DEFAULT", false, 500, 500, false, false, false},
		{"unjoined gold counter", "DIPLOMACY_DEFAULT", true, 700, 500, false, false, false},
		{"unjoined mutual counter", "DIPLOMACY_DEFAULT", true, 500, 500, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			peer.PolicyID, peer.RegardComplete, peer.Regard.Total, peer.Regard.Effective = tc.policy, tc.complete, tc.public, tc.effective
			nativeDirection(s.DiplomaticProtocol, "sender", "recipient", false).Embargo = tc.mutual
			yes, known := nativeSourceEndEmbargoReply(s, "sender", "recipient", program)
			if yes != tc.accept || known != tc.known {
				t.Fatalf("response = %t/%t; want %t/%t", yes, known, tc.accept, tc.known)
			}
		})
	}
}

func TestNativeSourceAIProposalRecipientUsesPublishedShownGeneration(t *testing.T) {
	s := nativeSourceAIRecipientWindowFixture()
	_, cycle := nativeSourceResponseCycle(s, "sender")
	if cycle == nil {
		t.Fatal("published AI End Embargo is not awaiting a response")
	}
	valid := []byte(`{"proposal_id":"dip:1:2:2","accept":true}`)
	if NativeSourceAIProposalRecipient(s) != "recipient" || !AllowsNativeSourceProposalResponse(s, "recipient", CommandRespondAgreement, valid) || AllowsNativeSourceProposalResponse(s, "sender", CommandRespondAgreement, valid) {
		t.Fatal("wrong recipient/window for exact visible generation")
	}
	if AllowsNativeSourceProposalResponse(s, "recipient", CommandRespondAgreement, []byte(`{"proposal_id":"dip:1:2:1","accept":true}`)) {
		t.Fatal("older generation admitted")
	}
	cycle.Offer.Shown = false
	if NativeSourceAIProposalRecipient(s) != "" {
		t.Fatal("unshown offer scheduled")
	}
	cycle.Offer.Shown = true
	direction := nativeDirection(s.DiplomaticProtocol, "sender", "recipient", false)
	direction.Latest.Proposal.ProtocolGeneration = 1
	if NativeSourceAIProposalRecipient(s) != "" {
		t.Fatal("rebound ordinary generation scheduled")
	}
	direction.Latest.Proposal.ProtocolGeneration = 2
	direction.Latest.Proposal.Kind, cycle.Offer.Terms = "peace", &nativePeaceTerms
	if NativeSourceAIProposalRecipient(s) != "recipient" || !AllowsNativeSourceProposalResponse(s, "recipient", CommandRespondAgreement, valid) {
		t.Fatal("exact bare AI Peace not scheduled")
	}
	direction.Latest.Proposal.InitialSecond = &DiplomaticTerm{Kind: "offer-map"}
	if NativeSourceAIProposalRecipient(s) != "" {
		t.Fatal("compound Peace scheduled")
	}
	direction.Latest.Proposal.Kind, cycle.Offer.Terms = "request-map", &nativeMapTerms
	if NativeSourceAIProposalRecipient(s) != "recipient" || !AllowsNativeSourceProposalResponse(s, "recipient", CommandRespondAgreement, valid) {
		t.Fatal("exact ordered AI Map not scheduled")
	}
	direction.Latest.Proposal.InitialSecond = nil
	if NativeSourceAIProposalRecipient(s) != "" || AllowsNativeSourceProposalResponse(s, "recipient", CommandRespondAgreement, valid) {
		t.Fatal("bare request-map rebound the published compound")
	}
}

func TestNativeSourcePeaceResponseUsesRecipientPolicyAndSourceRound(t *testing.T) {
	const sender, receiver = "sender", "recipient"
	r := releasedNativeResponseRules(t)
	for _, tc := range []struct {
		name   string
		change func(*State, *NativeDiplomaticParticipant, *diplomacy.ParticipantPeer)
		accept bool
		known  bool
	}{
		{name: "released specialist Accept(150) beats Reject(75)", accept: true, known: true},
		{name: "released Provoke War Reject(100) needs no regard or history", known: true, change: func(_ *State, row *NativeDiplomaticParticipant, peer *diplomacy.ParticipantPeer) {
			peer.PolicyID, peer.RegardComplete, row.Coldwar = "DIPLOMACY_PROVOKE_WAR", false, nil
		}},
		{name: "coldwar boundary vetoes specialist", known: true, change: func(_ *State, _ *NativeDiplomaticParticipant, peer *diplomacy.ParticipantPeer) {
			peer.Regard.Effective = diplomacy.DiplomaticColdwarRegard
		}},
		{name: "attack exactly five selected-source rounds ago vetoes specialist", known: true, change: func(_ *State, row *NativeDiplomaticParticipant, _ *diplomacy.ParticipantPeer) {
			row.Coldwar.Attacks[1] = 25
		}},
		{name: "desire war vetoes specialist", known: true, change: func(_ *State, _ *NativeDiplomaticParticipant, peer *diplomacy.ParticipantPeer) {
			peer.WarDesire = diplomacy.DiplomaticKnown(true)
		}},
		{name: "known low trust veto despite missing attack history", known: true, change: func(_ *State, row *NativeDiplomaticParticipant, peer *diplomacy.ParticipantPeer) {
			row.Coldwar = nil
			peer.Trust = diplomacy.DiplomaticColdwarRegard - 1
		}},
		{name: "missing coldwar is not never", change: func(_ *State, row *NativeDiplomaticParticipant, _ *diplomacy.ParticipantPeer) { row.Coldwar = nil }},
		{name: "missing recipient policy is not default", change: func(_ *State, _ *NativeDiplomaticParticipant, peer *diplomacy.ParticipantPeer) {
			peer.PolicyID = "MISSING"
		}},
		{name: "estimated desire cannot choose ordinary yes", change: func(_ *State, _ *NativeDiplomaticParticipant, peer *diplomacy.ParticipantPeer) {
			peer.WarDesire.Estimated = true
		}},
		{name: "unknown incursion with no sender withdrawal cannot make counter", accept: true, known: true, change: func(_ *State, _ *NativeDiplomaticParticipant, peer *diplomacy.ParticipantPeer) {
			peer.LastIncursion = nil
		}},
		{name: "known no current incursion with unknown withdrawal cannot make counter", accept: true, known: true, change: func(s *State, _ *NativeDiplomaticParticipant, _ *diplomacy.ParticipantPeer) {
			s.DiplomaticProtocol.Commitments = nil
		}},
		{name: "sender incurs this round and promised withdrawal; no ordinary counter substitute", change: func(s *State, _ *NativeDiplomaticParticipant, peer *diplomacy.ParticipantPeer) {
			*peer.LastIncursion = 30
			s.DiplomaticProtocol.Commitments.Rows = []NativeDiplomaticCommitment{{PromisorID: sender, BeneficiaryID: receiver, Term: DiplomaticTerm{Kind: "offer-withdraw-troops"}}}
		}},
		{name: "reciprocal withdrawal does not trigger counter", accept: true, known: true, change: func(s *State, _ *NativeDiplomaticParticipant, peer *diplomacy.ParticipantPeer) {
			*peer.LastIncursion = 30
			s.DiplomaticProtocol.Commitments.Rows = []NativeDiplomaticCommitment{{PromisorID: receiver, BeneficiaryID: sender, Term: DiplomaticTerm{Kind: "offer-withdraw-troops"}}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := nativeSourceAIRecipientWindowFixture()
			n, c := nativeSourceResponseCycle(s, sender)
			n.Callback.PlayerRound = 30 // not logical turn two or the recipient's round
			c.ReactionResult.PlayerRound = 30
			c.Offer.Terms = &nativePeaceTerms
			nativeDirection(s.DiplomaticProtocol, sender, receiver, false).Latest.Proposal.Kind = "peace"
			s.DiplomaticProtocol.Commitments = &NativeDiplomaticCommitments{Version: rules.NativeDiplomaticTermsVersion}
			row := nativeDiplomaticParticipantFor(&s, receiver)
			row.Hotwar, row.Coldwar = newNativeDiplomaticHotwarHistory(), newNativeDiplomaticColdwarHistory()
			row.Coldwar.Attacks[1] = 24
			peer := diplomacy.ParticipantPeerFor(&row.Core, sender)
			peer.PolicyID, peer.RegardComplete, peer.TrustComplete = "DIPLOMACY_DEFAULT", true, true
			peer.Regard.Total, peer.Regard.Effective, peer.Trust = 100, 301, diplomacy.DiplomaticColdwarRegard
			peer.LastIncursion, peer.WarDesire = new(int64), diplomacy.DiplomaticKnown(false)
			*peer.LastIncursion = 29
			if tc.change != nil {
				tc.change(&s, row, peer)
			}
			task, err := nativeSourceProposalResponseTask(s, receiver, r)
			if !tc.known {
				if task != nil || err != ErrNativeSourceTurnCallbacksUnavailable || !NativeSourceProposalWaiting(s, sender) {
					t.Fatalf("unresolved answer did not hold the sender: %+v, %v", task, err)
				}
				return
			}
			if err != nil || task == nil || task.ReceiverID != receiver || task.Generation != 2 || task.ShownSerial != 8 || task.ProposalID != "dip:1:2:2" || task.Accept != tc.accept {
				t.Fatalf("wrong locked task: %+v, %v; want accept %t", task, err, tc.accept)
			}
		})
	}
}

func TestNativeSourcePeaceResponsePrecedence(t *testing.T) {
	known := diplomacy.DiplomaticKnown
	unknown := diplomacy.DiplomaticDecision{}
	for _, tc := range []struct {
		name                  string
		accept, reject        int64
		eligible, counter     diplomacy.DiplomaticDecision
		wantAccept, wantKnown bool
	}{
		{"specialist beats tied generic Reject", 75, 75, known(true), known(false), true, true},
		{"tied possible specialist prevents claiming Reject", 75, 75, unknown, known(false), false, false},
		{"strictly stronger Reject wins even against counter", 74, 75, known(true), known(true), false, true},
		{"tied specialist counter beats generic Accept", 50, 10, known(true), known(true), false, false},
		{"generic Accept survives strictly weaker counter", 49, 10, known(true), known(true), true, true},
		{"generic Accept is invariant when specialist can only accept", 75, 10, unknown, known(false), true, true},
		{"generic Reject beats tied generic Accept", 49, 50, unknown, unknown, false, true},
		{"advisory fallback cannot authorize rejection", 0, 10, known(false), known(false), false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accept, known := nativeSourcePeaceResponseWinner(tc.accept, tc.reject, tc.eligible, tc.counter)
			if accept != tc.wantAccept || known != tc.wantKnown {
				t.Fatalf("got %t/%t; want %t/%t", accept, known, tc.wantAccept, tc.wantKnown)
			}
		})
	}
}

func TestNativeSourceAIProposalResponseBindsOrdinaryReceipt(t *testing.T) {
	task := NativeSourceProposalResponseTask{ProposalID: "dip:1:2:2", ReceiverID: "recipient", Generation: 2, ShownSerial: 8, Accept: true}
	body := Command{ID: task.CommandID(), IdempotencyKey: task.CommandID(), Type: CommandRespondAgreement, ActorPlayerID: "recipient", Payload: []byte(`{"proposal_id":"dip:1:2:2","accept":true}`)}
	if !task.matchesCommand(body) {
		t.Fatal("exact ordinary response was not bound to Shown")
	}
	for name, change := range map[string]func(*Command){
		"direction":  func(c *Command) { c.Payload = []byte(`{"proposal_id":"dip:2:1:2","accept":true}`) },
		"generation": func(c *Command) { c.Payload = []byte(`{"proposal_id":"dip:1:2:1","accept":true}`) },
		"outcome":    func(c *Command) { c.Payload = []byte(`{"proposal_id":"dip:1:2:2","accept":false}`) },
		"actor":      func(c *Command) { c.ActorPlayerID = "sender" },
		"receipt":    func(c *Command) { c.IdempotencyKey = "native-proposal-response:dip:1:2:2:7" },
	} {
		t.Run(name, func(t *testing.T) {
			forged := body
			change(&forged)
			if task.matchesCommand(forged) {
				t.Fatal("substituted body was admitted")
			}
		})
	}
	request := NativeParticipantProgressRequest{Command: body, Cursor: NativeParticipantCursor{PlayerID: "recipient"}}
	if _, err := request.NativeSourceProposalResponseTask(context.Background()); err == nil {
		t.Fatal("caller-constructed request obtained a sealed task")
	}
	if _, err := NewNativeSourceProposalResponseAdmission(request, NativeParticipantPolicyBody{Type: body.Type, Payload: body.Payload, CommandID: body.ID}); err == nil {
		t.Fatal("caller-constructed request obtained a locked admission")
	}
}

func TestNewNativeSourceProposalResponseAdmissionBindsExactBodyAndWork(t *testing.T) {
	command := Command{SchemaVersion: CommandSchemaV1, ID: "native-proposal-response:dip:1:2:2:8", IdempotencyKey: "native-proposal-response:dip:1:2:2:8", Type: CommandRespondAgreement, ActorPlayerID: "recipient", Payload: []byte(`{"accept":false,"proposal_id":"dip:1:2:2"}`), AI: &AIWorkTransition{ExpectedSequence: 6, ExpectedHash: "original"}}
	r := NativeParticipantProgressRequest{Command: command, Cursor: NativeParticipantCursor{PlayerID: "recipient"}}
	r.origin = &nativeParticipantProgressOrigin{purpose: nativeParticipantExecute, scope: cloneNativeProgressRequest(r)}
	body := NativeParticipantPolicyBody{Type: command.Type, Payload: command.Payload, CommandID: command.ID, Work: command.AI}
	if _, err := NewNativeSourceProposalResponseAdmission(r, body); err != nil {
		t.Fatal(err)
	}
	for _, changed := range []NativeParticipantPolicyBody{
		{Type: body.Type, Payload: []byte(`{"accept":true,"proposal_id":"dip:1:2:2"}`), CommandID: body.CommandID, Work: body.Work},
		{Type: body.Type, Payload: body.Payload, CommandID: "native-proposal-response:dip:1:2:2:7", Work: body.Work},
		{Type: body.Type, Payload: body.Payload, CommandID: body.CommandID, Work: &AIWorkTransition{ExpectedSequence: 7, ExpectedHash: body.Work.ExpectedHash}},
	} {
		if _, err := NewNativeSourceProposalResponseAdmission(r, changed); err == nil {
			t.Fatalf("admitted substituted body/work: %+v", changed)
		}
	}
}

func nativeSourceAIRecipientWindowFixture() State {
	const sender, recipient = "sender", "recipient"
	one, two := 1, 2
	ref := NativeSourceCallbackReference{Actor: sender, FrameTurn: 2}
	s := State{
		Players:            []Player{{ID: sender, Controller: ControllerAI, Lifecycle: PlayerActive, NativeIndex: &one}, {ID: recipient, Controller: ControllerAI, Lifecycle: PlayerActive, NativeIndex: &two}},
		NativeSourceTurn:   &NativeSourceTurnState{Stage: NativeSourceStageDispatch, Events: &NativeSourceEventFrontier{SelectedActor: sender, NextSerial: 9}},
		DiplomaticProtocol: &DiplomaticProtocolState{Policies: []DiplomaticParticipantPolicy{{PlayerID: sender}, {PlayerID: recipient}}},
		NativeDiplomacy: &NativeDiplomacyState{Actors: []NativeDiplomaticParticipant{
			{PlayerID: sender, Negotiations: &NativeSourceNegotiations{Callback: ref, OutstandingProposals: 1, Traversal: &NativeNegotiationTraversal{Cycles: []NativeNegotiationCycle{
				{PeerID: recipient, ReactionResult: &ref, Offer: &NativeNegotiationOffer{ProposalID: "dip:1:2:2", Generation: 2, Terms: &nativeEndEmbargoTerms, ReadySerial: 7, ShownSerial: 8, Ready: true, Shown: true}},
			}}}},
			{PlayerID: recipient, Core: diplomacy.ParticipantCore{Peers: []diplomacy.ParticipantPeer{{PlayerID: sender}}}},
		}},
	}
	s.Phase.Mode, s.Phase.Turn, s.Phase.ActivePlayerOrder = turns.ModeSequential, 2, []string{sender, recipient}
	outgoing := nativeDirection(s.DiplomaticProtocol, sender, recipient, true)
	outgoing.Generation = 2
	outgoing.Latest = &DiplomaticNegotiation{Proposal: DiplomaticProposal{ID: "dip:1:2:2", ProtocolGeneration: 2, Kind: nativeEndEmbargoTerms.Kind, FromPlayerID: sender, ToPlayerID: recipient, CreatedTurn: 2}, Stage: diplomaticAwaitReceiver}
	nativeDirection(s.DiplomaticProtocol, recipient, sender, true).Embargo = true
	return s
}

func TestNativeNegotiationWindowCounterAndThreatInitiative(t *testing.T) {
	s := nativeSourceAIRecipientWindowFixture()
	d := nativeDirection(s.DiplomaticProtocol, "sender", "recipient", false)
	id := d.Latest.Proposal.ID
	counter := []byte(`{"proposal_id":"` + id + `","second":{"kind":"peace"}}`)
	if !AllowsNativeSourceProposalResponse(s, "recipient", CommandCounterAgreement, counter) {
		t.Fatal("published recipient cannot counter")
	}
	s.Proposals = []DiplomaticProposal{d.Latest.Proposal}
	if event, _, err := applyNativeDiplomacyCommand(&s, Command{Type: CommandCounterAgreement, ActorPlayerID: "recipient", Payload: counter}); err != nil || event != EventAgreementCountered {
		t.Fatalf("ordinary counter: %s %v", event, err)
	}
	if NativeSourceAIProposalRecipient(s) != "sender" {
		t.Fatal("counter failed to return initiative")
	}
	r := releasedNativeResponseRules(t)
	r.NativeFairMotivationsVersion = rules.NativeFairMotivationsVersion
	sender := nativeDiplomaticParticipantFor(&s, "sender")
	sender.Core.Peers = []diplomacy.ParticipantPeer{{PlayerID: "recipient", PolicyID: "DIPLOMACY_DEFAULT", RegardComplete: true}}
	task, err := nativeSourceProposalResponseTask(s, "sender", r)
	if err != nil || task.Action != CommandThreatenAgreement || task.Term != "trade-embargo" {
		t.Fatalf("locked source selection after counter: %+v %v", task, err)
	}
	_, threat, err := task.OrdinaryBody()
	if err != nil {
		t.Fatal(err)
	}
	if !AllowsNativeSourceProposalResponse(s, "sender", CommandThreatenAgreement, threat) || AllowsNativeSourceProposalResponse(s, "recipient", CommandThreatenAgreement, threat) {
		t.Fatal("threat initiative mismatch")
	}
	if _, _, err := applyNativeDiplomacyCommand(&s, Command{Type: CommandThreatenAgreement, ActorPlayerID: "sender", Payload: threat}); err != nil {
		t.Fatal(err)
	}
	response := []byte(`{"proposal_id":"` + id + `","accept":false}`)
	if NativeSourceAIProposalRecipient(s) != "recipient" || !AllowsNativeSourceProposalResponse(s, "recipient", CommandRespondThreat, response) {
		t.Fatal("threat failed to return initiative")
	}
	if _, _, err := applyNativeDiplomacyCommand(&s, Command{Type: CommandRespondThreat, ActorPlayerID: "recipient", Payload: response}); err != nil {
		t.Fatal(err)
	}
	n := nativeNegotiationsFor(s, "sender")
	if !nativeOfferTerminal(d.Latest, n, n.Traversal.Cycles[0]) || len(d.ActiveThreats) != 1 {
		t.Fatal("ordinary rejected threat not available to continuation/follow-through")
	}

}

func TestFairSourceProposalMotivesAndTypedGold(t *testing.T) {
	for _, tc := range []struct {
		kind string
		m    diplomacy.DiplomaticMotivationKind
	}{{"request-withdraw-troops", diplomacy.MotivationDesireAttack}, {"request-give-gold", diplomacy.MotivationDesireGold}, {"research-pact", diplomacy.MotivationDesireMakeFriend}, {"ceasefire", diplomacy.MotivationFearCityDefense}} {
		if !nativeFairOfferMotivation(tc.kind, tc.m) {
			t.Fatal(tc)
		}
	}
	if priority, ok := nativeSourceDiplomaticStatePriority(&rules.RuntimeRules{NativeFairMotivationsVersion: rules.NativeFairMotivationsVersion}, "DIPLOMACY_PROVOKE_WAR"); !ok || priority != 75 {
		t.Fatal("selected provoke-war not dispatchable")
	}
	terms := nativeSourceOfferTerms{Kind: "request-give-gold", Gold: 12}
	v := 13
	if !terms.valid() || terms.matches(DiplomaticProposal{Kind: terms.Kind, Argument: &DiplomaticTermArgument{Gold: &v}}) {
		t.Fatal("gold amount not bound to issued generation")
	}
}

func TestNativeOrdinaryInboxSelectsOnlyActorInitiative(t *testing.T) {
	s := nativeSourceAIRecipientWindowFixture()
	s.Players[0].Controller = ControllerHuman
	s.NativeDiplomacy.Actors[0].Negotiations = nil
	s.Phase.ActivePlayerIndex = 1
	s.NativeSourceTurn.Events.SelectedActor = "recipient"
	if NativeSourceAIProposalRecipient(s) != "recipient" {
		t.Fatal("human's ordinary proposal ignored on recipient's active turn")
	}
	s.NativeSourceTurn.Events.Current = &NativeSourceEvent{}
	if NativeSourceAIProposalRecipient(s) != "" {
		t.Fatal("mailbox interrupted a source callback")
	}
}

func TestNativeNegotiationReleaseAfterTerminalWorkCleanup(t *testing.T) {
	s := nativeSourceAIRecipientWindowFixture()
	h := s.NativeSourceTurn
	h.Generation = 20
	h.Director = &NativeSourceDirectorState{}
	h.Scheduler = newNativeSourceScheduler()
	h.Scheduler.Slots[1].Work = nil
	cause := NativeSourceCallbackReference{Actor: "sender", EventSerial: 2, FrameGeneration: 11}
	post := cause
	post.EventActor = cause.Actor
	post.EventKind = NativeSourceEventBeginScheduler
	post.FrameStage = NativeSourceStageCallback
	post.EventSerial = 5
	post.FrameGeneration = 14
	post.Callback = NativeSourceCallbackDirectorReleaseScheduler
	post.CallbackOrdinal, _ = nativeSourceCallbackOrdinal(post.EventKind, post.Callback)
	primary := post
	primary.FrameGeneration--
	primary.Callback = NativeSourceCallbackBeginScheduler
	primary.CallbackOrdinal, _ = nativeSourceCallbackOrdinal(primary.EventKind, primary.Callback)
	n := NativeSourceNegotiations{Callback: cause, Traversal: &NativeNegotiationTraversal{Complete: true, Released: &post, ReleasePrimary: &primary}}
	if validateNativeNegotiationRelease(s, &n, nil) == nil {
		t.Fatal("archive replaced live work")
	}
	s.Terminal.Ended = true
	if err := validateNativeNegotiationRelease(s, &n, nil); err != nil {
		t.Fatal(err)
	}
	primary.NativeIdentityHash = "other"
	if validateNativeNegotiationRelease(s, &n, nil) == nil {
		t.Fatal("archive borrowed another primary")
	}
}
