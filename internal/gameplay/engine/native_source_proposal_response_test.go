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

func TestNativeSourceEndEmbargoResponseUsesRecipientPolicyAndRegard(t *testing.T) {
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
	program, err := rules.NewOriginalAIProgram(catalog)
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
	if NativeSourceAIProposalRecipient(s) != "" {
		t.Fatal("unsupported AI Peace scheduled")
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
