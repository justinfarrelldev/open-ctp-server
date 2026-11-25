package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
)

func TestNativeSourceProposalTransportArbitratesBeforeCheckingShape(t *testing.T) {
	v := func(x int64) *int64 { return &x }
	known := diplomacy.DiplomaticKnown
	facts := diplomacy.OriginalProposalAvailabilityFacts{
		AtWar: known(false), EffectiveNeutral: known(true), WarDesire: known(false), HasEmbassy: known(false),
		Peace:          &diplomacy.OriginalPeaceProposalFacts{HotwarAge: v(20), ColdwarAge: v(20), LastIncursion: v(20), Round: v(30), Trust: v(500), TimedOut: known(false)},
		MapExchange:    &diplomacy.OriginalMapExchangeFacts{TrustAtLeastNeutral: known(true), PublicAboveColdwar: known(true), TimedOut: known(false), WantMapTurns: v(20), RequestDuration: v(-1)},
		SendPriorities: map[string]*int64{"PROPOSAL_TREATY_PEACE": v(200), "PROPOSAL_REQUEST_MAP": v(150), "PROPOSAL_OFFER_MAP": v(150), "PROPOSAL_TREATY_RESEARCH_PACT": v(-1), "PROPOSAL_TREATY_ALLIANCE": v(-1)},
	}
	for _, tt := range []struct {
		name, kind, second, tone string
		peacePriority            *int64
		complete                 bool
	}{
		{"peace", "peace", "", "kind", v(200), true},
		{"map", "request-map", "offer-map", "equal", v(100), true},
		{"source tie retains peace PRE", "peace", "", "kind", v(150), true},
		{"missing competitor blocks", "", "", "", nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			facts.SendPriorities["PROPOSAL_TREATY_PEACE"] = tt.peacePriority
			a, err := diplomacy.AssessOriginalProposalCandidates(context.Background(), "desire-motivation", diplomacy.MotivationDesireMakeFriend, facts)
			if err != nil {
				t.Fatal(err)
			}
			winner, complete := diplomacy.ChooseOriginalProposalCandidate(a)
			if complete != tt.complete {
				t.Fatalf("completion = %v; callbacks = %+v", complete, a.PreCallbacks)
			}
			if !complete {
				return
			}
			if winner == nil || winner.Kind != tt.kind || winner.SecondKind != tt.second || winner.Tone != tt.tone || !nativeSourceProposalTransportSupports(winner) {
				t.Fatalf("winner not transportable: %+v", winner)
			}
		})
	}
	for _, candidate := range []diplomacy.OriginalProposalCandidate{
		{Kind: "offer-map", SecondKind: "request-map", Tone: "equal"},
		{Kind: "request-map", Tone: "equal"},
		{Kind: "peace", SecondKind: "offer-map", Tone: "kind"},
		{Kind: "peace", Tone: "equal"},
	} {
		if nativeSourceProposalTransportSupports(&candidate) {
			t.Fatalf("unexpected transport: %+v", candidate)
		}
	}
}

func TestNativeSourceProposalTransportBindsSelectedBody(t *testing.T) {
	task := &NativeSourceProposalTask{ProposalID: "dip:1:2:2", ReceiverID: "receiver", Kind: "request-map", SecondKind: "offer-map", Generation: 2}
	for _, tc := range []struct {
		payload string
		want    bool
	}{
		{`{"proposal_id":"dip:1:2:2","target_player_id":"receiver","kind":"request-map","initial_second":{"kind":"offer-map"}}`, true},
		{`{"proposal_id":"dip:1:2:2","target_player_id":"receiver","kind":"request-map"}`, false},
		{`{"proposal_id":"dip:1:2:2","target_player_id":"receiver","kind":"offer-map","initial_second":{"kind":"request-map"}}`, false},
		{`{"proposal_id":"dip:1:2:1","target_player_id":"receiver","kind":"request-map","initial_second":{"kind":"offer-map"}}`, false},
		{`{"proposal_id":"dip:1:2:2","target_player_id":"third","kind":"request-map","initial_second":{"kind":"offer-map"}}`, false},
	} {
		if got := task.matchesCommand(&Command{Type: CommandProposeAgreement, Payload: []byte(tc.payload)}); got != tc.want {
			t.Errorf("transport match = %t for %s", got, tc.payload)
		}
	}
	task.Reject = true
	if !task.matchesCommand(&Command{Type: CommandRespondAgreement, Payload: []byte(`{"proposal_id":"dip:1:2:2","accept":false}`)}) || task.matchesCommand(&Command{Type: CommandRespondAgreement, Payload: []byte(`{"proposal_id":"dip:1:2:2","accept":true}`)}) {
		t.Fatal("sender rejection did not require the exact false response")
	}
}
