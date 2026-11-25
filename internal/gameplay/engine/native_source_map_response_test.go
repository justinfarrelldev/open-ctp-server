package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceMapReplyUsesExactRecipientFacts(t *testing.T) {
	const sender, receiver = "sender", "recipient"
	r := releasedNativeResponseRules(t)
	r.NativeInitialCompoundVersion, r.NativeMapSharingVersion = rules.NativeInitialCompoundVersion, rules.NativeMapSharingVersion
	r.NativeDiplomaticParticipantVersion = rules.NativeDiplomaticParticipantVersion
	pin := runtimeStartedState(t).Rules
	indexRules, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	indexRules.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	pin.Definitions, pin.ContentHash, err = rules.CanonicalRuntimeDefinitions(indexRules)
	if err != nil {
		t.Fatal(err)
	}
	secondGeneration := func(s *State) {
		c := &nativeNegotiationsFor(*s, sender).Traversal.Cycles[0]
		c.Offer.ProposalID, c.Offer.Generation = "dip:1:2:2", 2
		d := nativeDirection(s.DiplomaticProtocol, sender, receiver, false)
		d.Generation, d.Latest.Proposal.ProtocolGeneration, d.Latest.Proposal.ID = 2, 2, c.Offer.ProposalID
	}
	prior := func(stage string, round int32) func(*State, *diplomacy.ParticipantPeer) {
		return func(s *State, _ *diplomacy.ParticipantPeer) {
			secondGeneration(s)
			row := nativeDiplomaticParticipantFor(s, sender)
			row.SourceOfferHistory = []nativeSourceOfferReceipt{{
				ProposalID: "dip:1:2:1", Generation: 1, Terms: nativeMapTerms, Stage: stage,
				Continued: NativeSourceCallbackReference{Actor: sender, SubjectID: receiver, EventSerial: 3, FrameGeneration: 3, PlayerRound: round},
			}}
		}
	}
	for _, tc := range []struct {
		name          string
		mutate        func(*State, *diplomacy.ParticipantPeer)
		accept, known bool
	}{
		{name: "equal argument Offer Map is Accept, not Counter", accept: true, known: true},
		{name: "public coldwar at boundary vetoes specialist", known: true, mutate: func(_ *State, p *diplomacy.ParticipantPeer) {
			p.Regard.Total = diplomacy.DiplomaticColdwarRegard
		}},
		{name: "incomplete regard cannot choose accept or reject", mutate: func(_ *State, p *diplomacy.ParticipantPeer) {
			p.RegardComplete = false
		}},
		{name: "unknown war history is not never at war", mutate: func(s *State, _ *diplomacy.ParticipantPeer) {
			s.NativeDiplomacy.Wars = nil
		}},
		{name: "actual trade pact bypasses unavailable duration and regard", accept: true, known: true, mutate: func(s *State, p *diplomacy.ParticipantPeer) {
			s.DiplomaticProtocol.Pacts = []DiplomaticPact{{A: receiver, B: sender, Kind: "trade"}}
			s.NativeDiplomacy.Wars, p.RegardComplete = nil, false
		}},
		{name: "ended pact cannot bypass unavailable duration and regard", mutate: func(s *State, p *diplomacy.ParticipantPeer) {
			s.DiplomaticProtocol.Pacts = []DiplomaticPact{{A: receiver, B: sender, Kind: "trade", EndedTurn: &s.Phase.Turn}}
			s.NativeDiplomacy.Wars, p.RegardComplete = nil, false
		}},
		{name: "missing prior directional birth cannot prove no map agreement", mutate: func(s *State, _ *diplomacy.ParticipantPeer) {
			secondGeneration(s)
		}},
		{name: "prior rejection did not see a map", accept: true, known: true, mutate: prior(diplomaticSenderRejected, 29)},
		{name: "age exactly WantMapTurns uses Shown source round", accept: true, known: true, mutate: prior(diplomaticAccepted, 5)},
		{name: "recent accepted map needs unjoined profit branch", mutate: prior(diplomaticAccepted, 6)},
		{name: "missing recipient policy does not fall back", mutate: func(_ *State, p *diplomacy.ParticipantPeer) {
			p.PolicyID = "MISSING"
		}},
		{name: "map effect not authorized without both recipient records", mutate: func(s *State, _ *diplomacy.ParticipantPeer) {
			s.NativeMapIntelligence.Recipients = s.NativeMapIntelligence.Recipients[:1]
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := nativeSourceAIRecipientWindowFixture()
			s.Rules, s.NativeDiplomacy.RulesHash = pin, pin.ContentHash
			n, c := nativeSourceResponseCycle(s, sender)
			n.Callback.PlayerRound = 30
			c.ReactionSerial = 6
			c.ReactionResult = &NativeSourceCallbackReference{EventSerial: 6, FrameGeneration: 6, PlayerRound: 30}
			c.Offer.ProposalID, c.Offer.Generation, c.Offer.Terms = "dip:1:2:1", 1, &nativeMapTerms
			d := nativeDirection(s.DiplomaticProtocol, sender, receiver, false)
			d.Generation, d.Latest.Proposal.ProtocolGeneration, d.Latest.Proposal.ID = 1, 1, c.Offer.ProposalID
			d.Latest.Proposal.Kind, d.Latest.Proposal.InitialSecond = "request-map", &DiplomaticTerm{Kind: "offer-map"}
			s.AIControl = &AIControlState{DiplomaticHistoryVersion: AIDiplomaticObservationVersion3}
			s.NativeMapIntelligence = &NativeMapIntelligenceState{Recipients: []NativeMapIntelligenceRecipient{{PlayerID: sender}, {PlayerID: receiver}}}
			s.NativeDiplomacy.Version = rules.NativeDiplomaticParticipantVersion
			s.NativeDiplomacy.Wars = &NativeDiplomaticWarHistory{Version: NativeDiplomaticWarClockVersion, Pairs: []NativeSourceWarPair{{A: sender, B: receiver}}}
			row := nativeDiplomaticParticipantFor(&s, receiver)
			p := diplomacy.ParticipantPeerFor(&row.Core, sender)
			p.PolicyID, p.RegardComplete, p.Regard.Total = "DIPLOMACY_DEFAULT", true, diplomacy.DiplomaticColdwarRegard+1
			if tc.mutate != nil {
				tc.mutate(&s, p)
			}
			task, err := nativeSourceProposalResponseTask(s, receiver, r)
			if !tc.known {
				if task != nil || err != ErrNativeSourceTurnCallbacksUnavailable || !NativeSourceProposalWaiting(s, sender) {
					t.Fatalf("unknown answer must hold sender: %+v, %v", task, err)
				}
				return
			}
			if err != nil || task == nil || task.ReceiverID != receiver || task.Generation != c.Offer.Generation || task.ShownSerial != 8 || task.ProposalID != c.Offer.ProposalID || task.Accept != tc.accept {
				t.Fatalf("task %+v, %v; want accept=%t", task, err, tc.accept)
			}
		})
	}
}

func TestNativeSourceMapResponseWinnerPreservesSourceOrder(t *testing.T) {
	known := diplomacy.DiplomaticKnown
	unknown := diplomacy.DiplomaticDecision{}
	for _, tc := range []struct {
		name                  string
		accept, reject        int64
		specialist            diplomacy.DiplomaticDecision
		wantAccept, wantKnown bool
	}{
		{"specialist wins a tie with generic Reject", 100, 100, known(true), true, true},
		{"possible specialist can change a tied Reject", 100, 100, unknown, false, false},
		{"stronger Reject is independent of unknown specialist", 99, 100, unknown, false, true},
		{"generic Accept and specialist Agree", 110, 49, unknown, true, true},
		{"earlier generic Reject wins a tie with generic Accept", 49, 50, unknown, false, true},
		{"advisory alone cannot authorize a response", 0, 10, known(true), false, false},
		{"estimate cannot prove specialist absent", 110, 100, diplomacy.DiplomaticDecision{Known: true, Estimated: true}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accept, resolved := nativeSourceMapResponseWinner(tc.accept, tc.reject, tc.specialist)
			if accept != tc.wantAccept || resolved != tc.wantKnown {
				t.Fatalf("response = %t/%t; want %t/%t", accept, resolved, tc.wantAccept, tc.wantKnown)
			}
		})
	}
}
