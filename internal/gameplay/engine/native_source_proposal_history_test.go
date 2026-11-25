package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceOfferHistoryPreservesExactRetiredGeneration(t *testing.T) {
	const ai, human = "sender", "receiver"
	one, two := 1, 2
	s := State{
		Players:            []Player{{ID: ai, Controller: ControllerAI, Lifecycle: PlayerActive, NativeIndex: &one}, {ID: human, Controller: ControllerHuman, Lifecycle: PlayerActive, NativeIndex: &two}},
		DiplomaticProtocol: &DiplomaticProtocolState{Policies: []DiplomaticParticipantPolicy{{PlayerID: ai}, {PlayerID: human}}},
		NativeDiplomacy:    &NativeDiplomacyState{CatalogHash: "catalog", Actors: []NativeDiplomaticParticipant{{PlayerID: ai}}},
		NativeSourceTurn:   &NativeSourceTurnState{Generation: 20, Events: &NativeSourceEventFrontier{NextSerial: 20}},
	}
	s.Phase.Turn, s.Rules.ContentHash = 9, "rules"
	r := &rules.RuntimeRules{NativeFairMotivationsVersion: rules.NativeFairMotivationsVersion}
	round := int32(8)
	cursor := &NativeParticipantCursor{SourceRound: &round, Invocation: 4, NativeIdentityHash: "identity"}
	ref := NativeSourceCallbackReference{Version: rules.NativeSourceEventsVersion, EventKind: NativeSourceEventContinueDiplomacy, Callback: NativeSourceCallbackKind(NativeSourceEventContinueDiplomacy), Actor: ai, EventActor: ai, SubjectID: human, FrameStage: NativeSourceStageCallback, FrameGeneration: 3, EventSerial: 3, ParticipantInvocation: 2, FrameTurn: 5, PlayerRound: 4, NativeIdentityHash: "identity", RulesHash: "rules", ProgramHash: "catalog"}
	row := nativeDiplomaticParticipantFor(&s, ai)
	row.EndEmbargoOutcome = &ref
	first := nativeDirection(s.DiplomaticProtocol, ai, human, true)
	first.Generation = 1
	accepted := true
	first.Latest = &DiplomaticNegotiation{Proposal: DiplomaticProposal{ID: "dip:1:2:1", ProtocolGeneration: 1, Kind: "request-end-embargo", FromPlayerID: ai, ToPlayerID: human, CreatedTurn: 5}, Stage: diplomaticAccepted, ResolvedTurn: &ref.FrameTurn, ResponsePlayerID: human, ResponseAccept: &accepted}
	legacy, ok := nativeLegacyEndEmbargoReceipt(s, *row)
	if !ok {
		t.Fatal("legacy generation one no longer recognized")
	}
	row.SourceOfferHistory = []nativeSourceOfferReceipt{legacy}

	// Ordinary generation two supersedes only Latest, not the past result.
	second := ref
	second.FrameTurn, second.PlayerRound, second.ParticipantInvocation, second.FrameGeneration, second.EventSerial = 7, 6, 3, 7, 7
	first.Generation = 2
	first.Latest = &DiplomaticNegotiation{Proposal: DiplomaticProposal{ID: "dip:1:2:2", ProtocolGeneration: 2, Kind: "peace", FromPlayerID: ai, ToPlayerID: human, CreatedTurn: 7}, Stage: diplomaticSenderRejected, ResolvedTurn: copyMapValue(&second.FrameTurn), ResponsePlayerID: ai, ResponseAccept: new(bool)}
	row.SourceOfferHistory = append(row.SourceOfferHistory, nativeSourceOfferReceipt{ProposalID: first.Latest.Proposal.ID, Generation: 2, Terms: nativePeaceTerms, Stage: first.Latest.Stage, Continued: second})
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	duplicateGeneration := bytes.Replace(raw, []byte(`"generation":2`), []byte(`"generation":2,"generation":2`), 1)
	var malformed NativeDiplomaticParticipant
	if err := json.Unmarshal(duplicateGeneration, &malformed); err == nil {
		t.Fatal("duplicate generation passed strict receipt decode")
	}
	var loaded NativeDiplomaticParticipant
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	s.NativeDiplomacy.Actors[0] = loaded
	if err := validateNativeSourceOfferHistory(s, loaded, cursor, r); err != nil {
		t.Fatal(err)
	}
	if err := validateNativeEndEmbargoOutcome(s, loaded, cursor, r); err != nil {
		t.Fatal(err)
	}
	if !nativeSourceCompletedOfferTo(s, human, *first) || nativeSourceCompletedOfferTo(s, ai, *first) {
		t.Fatal("retired terminal Peace receipt did not release only its actual receiver")
	}
	s.NativeDiplomacy.Actors[0].SourceOfferHistory = loaded.SourceOfferHistory[:1]
	if nativeSourceCompletedOfferTo(s, human, *first) {
		t.Fatal("unrelated terminal Latest was mistaken for a retired native callback")
	}
	s.NativeDiplomacy.Actors[0] = loaded
	if _, ok := nativeLegacyEndEmbargoReceipt(s, loaded); ok || nativeIssuedNegotiation(s, ai, human, legacy.ProposalID, 1, nativeEndEmbargoTerms) != nil {
		t.Fatal("retired receipt became response authority")
	}
	prefix, ok := nativeSourceOfferPrefix(s, ai, human)
	if !ok || len(prefix) != 2 || prefix[0] != legacy {
		t.Fatalf("lost exact source prefix: %+v", prefix)
	}
	corrupt := cloneNativeDiplomaticParticipant(loaded)
	corrupt.SourceOfferHistory = corrupt.SourceOfferHistory[1:]
	if err := validateNativeSourceOfferHistory(s, corrupt, cursor, r); err == nil {
		t.Fatal("receipt admitted without older generation")
	}
	corrupt = cloneNativeDiplomaticParticipant(loaded)
	corrupt.SourceOfferHistory[1].Stage = diplomaticAccepted
	if err := validateNativeSourceOfferHistory(s, corrupt, cursor, r); err == nil || loaded.SourceOfferHistory[1].Stage != diplomaticSenderRejected {
		t.Fatal("retained history was not owned or failed to check same-generation Latest")
	}
	first.Generation++
	if _, ok := nativeSourceOfferPrefix(s, ai, human); ok {
		t.Fatal("unaccounted ordinary generation became complete recipe history")
	}
	if err := validateNativeSourceOfferHistory(s, loaded, cursor, r); err != nil {
		t.Fatal("past receipts depend on unrelated newer Latest", err)
	}

	// A later source Peace attempt can follow the earlier rejection once the
	// actual recipe's timeout elapses. Retain both outcomes under distinct IDs.
	third := second
	third.FrameTurn, third.PlayerRound, third.ParticipantInvocation, third.FrameGeneration, third.EventSerial = 34, 33, 4, 12, 12
	s.Phase.Turn, round = 36, 35
	negotiation := *first.Latest
	negotiation.Proposal.ID, negotiation.Proposal.ProtocolGeneration, negotiation.Proposal.CreatedTurn = "dip:1:2:3", 3, third.FrameTurn
	negotiation.ResolvedTurn = &third.FrameTurn
	first.Latest = &negotiation
	loaded.SourceOfferHistory = append(loaded.SourceOfferHistory, nativeSourceOfferReceipt{ProposalID: negotiation.Proposal.ID, Generation: 3, Terms: nativePeaceTerms, Stage: diplomaticSenderRejected, Continued: third})
	if err := validateNativeSourceOfferHistory(s, loaded, cursor, r); err != nil {
		t.Fatal("new generation independently failed the same recipe", err)
	}
	s.NativeDiplomacy.Actors[0] = loaded
	prefix, ok = nativeSourceOfferPrefix(s, ai, human)
	if !ok || len(prefix) != 3 || !nativeSourceProposalTimedOut(prefix, nativePeaceTerms, 40, 25).Value {
		t.Fatal("repeated recipe lost its most recent timeout", prefix)
	}

	fourth := third
	fourth.FrameTurn, fourth.PlayerRound, fourth.FrameGeneration, fourth.EventSerial = 45, 44, 15, 15
	fourth.ParticipantInvocation++
	s.Phase.Turn, round, cursor.Invocation = 47, 46, 5
	negotiation.Proposal.ID, negotiation.Proposal.ProtocolGeneration, negotiation.Proposal.CreatedTurn = "dip:1:2:4", 4, fourth.FrameTurn
	negotiation.Proposal.Kind, negotiation.ResolvedTurn = nativeEndEmbargoTerms.Kind, &fourth.FrameTurn
	first.Generation = 4
	loaded.SourceOfferHistory = append(loaded.SourceOfferHistory, nativeSourceOfferReceipt{ProposalID: negotiation.Proposal.ID, Generation: 4, Terms: nativeEndEmbargoTerms, Stage: diplomaticSenderRejected, Continued: fourth})
	if err := validateNativeSourceOfferHistory(s, loaded, cursor, r); err != nil {
		t.Fatal("later directional End Embargo was coupled to legacy generation one", err)
	}
	if *loaded.EndEmbargoOutcome != legacy.Continued {
		t.Fatal("repeated End Embargo overwrote the legacy receipt")
	}
}

func TestNativeSourceOfferTimeoutUsesOrderedRecipeAndCompletedRound(t *testing.T) {
	prefix := []nativeSourceOfferReceipt{{Terms: nativeEndEmbargoTerms, Continued: NativeSourceCallbackReference{PlayerRound: 4}}, {Terms: nativeMapTerms, Stage: diplomaticSenderRejected, Continued: NativeSourceCallbackReference{PlayerRound: 10}}}
	for _, c := range []struct {
		terms         nativeSourceOfferTerms
		round, window int64
		want          bool
	}{{nativeEndEmbargoTerms, 24, 20, true}, {nativeEndEmbargoTerms, 25, 20, false}, {nativeMapTerms, 35, 25, true}, {nativeMapTerms, 36, 25, false}, {nativePeaceTerms, 35, 25, false}} {
		if got := nativeSourceProposalTimedOut(prefix, c.terms, c.round, c.window); !got.Known || got.Value != c.want {
			t.Fatalf("%+v: timeout = %+v", c, got)
		}
	}
	if got := nativeSourceMapRequestDuration(prefix, 35); got == nil || *got != -1 {
		t.Fatal("rejection invented map duration", got)
	}
	prefix[1].Stage = diplomaticAccepted
	if got := nativeSourceMapRequestDuration(prefix, 35); got == nil || *got != 25 {
		t.Fatal("accepted map duration was not derived", got)
	}
}

func TestNativeSourceOfferEffectAfterOrdinaryResponse(t *testing.T) {
	for _, terms := range []nativeSourceOfferTerms{nativePeaceTerms, nativeMapTerms} {
		for _, accepted := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/accept=%t", terms.Kind, accepted), func(t *testing.T) {
				s, _ := diplomaticProtocolFixture(t)
				s = diplomaticSourceFrameConfiguredFixture(t, s, func(r *rules.RuntimeRules) {
					r.NativeDiplomaticTermsVersion = rules.NativeDiplomaticTermsVersion
					r.NativeInitialCompoundVersion = rules.NativeInitialCompoundVersion
					r.NativeMapSharingVersion = rules.NativeMapSharingVersion
					for i := range r.Units {
						r.Units[i].OriginalClass = &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, VisionStandard: true}
					}
				})
				s, err := InitializeDiplomaticHistoryV3(s)
				if err != nil {
					t.Fatal(err)
				}
				const ai, human = "player-a", "player-b"
				player, _ := playerByID(&s, ai)
				player.Controller = ControllerAI
				ensureRelation(&s, ai, human).Contact = true
				if err := setNativeDiplomaticEmbargo(&s, human, ai, true); err != nil {
					t.Fatal(err)
				}
				for _, command := range []Command{
					{Type: CommandProposeAgreement, ActorPlayerID: ai, Payload: []byte(`{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"request-end-embargo"}`)},
					{Type: CommandRespondAgreement, ActorPlayerID: human, Payload: []byte(`{"proposal_id":"dip:1:2:1","accept":true}`)},
				} {
					if _, _, err := applyNativeDiplomacyCommand(&s, command); err != nil {
						t.Fatal(err)
					}
				}
				s.Fog = []FogObservation{{PlayerID: ai, TileID: "tile-a", Terrain: TerrainForest}, {PlayerID: human, TileID: "tile-b", Terrain: TerrainPlains}}
				var second *DiplomaticTerm
				if terms.SecondKind != "" {
					second = &DiplomaticTerm{Kind: terms.SecondKind}
				}
				const id = "dip:1:2:2"
				payload, err := json.Marshal(proposeAgreementPayload{ProposalID: id, TargetPlayerID: human, Kind: terms.Kind, InitialSecond: second})
				if err != nil {
					t.Fatal(err)
				}
				if _, _, err := applyNativeDiplomacyCommand(&s, Command{Type: CommandProposeAgreement, ActorPlayerID: ai, Payload: payload}); err != nil {
					t.Fatal(err)
				}
				n := &NativeSourceNegotiations{Callback: NativeSourceCallbackReference{Actor: ai, FrameTurn: s.Phase.Turn}}
				cycle := NativeNegotiationCycle{PeerID: human, Offer: &NativeNegotiationOffer{ProposalID: id, Generation: 2, Terms: &terms}}
				if nativeOfferEffectMatches(s, n, cycle) {
					t.Fatal("pending proposal reflected an accepted effect")
				}
				respond := func(actor string, accept bool) {
					t.Helper()
					body := fmt.Appendf(nil, `{"proposal_id":%q,"accept":%t}`, id, accept)
					if _, _, err := applyNativeDiplomacyCommand(&s, Command{Type: CommandRespondAgreement, ActorPlayerID: actor, Payload: body}); err != nil {
						t.Fatal(err)
					}
				}
				respond(human, accepted)
				if !accepted {
					if !nativeReceiverRejected(cycle.liveOffer(s, ai), human) {
						t.Fatal("receiver did not transfer the rejection initiative")
					}
					respond(ai, false)
					cycle.Offer.Rejection = &NativeOfferRejection{Closed: &NativeSourceCallbackReference{}}
				}
				if !nativeOfferTerminal(cycle.liveOffer(s, ai), n, cycle) || !nativeOfferEffectMatches(s, n, cycle) {
					t.Fatal("ordinary outcome did not match the exact source offer")
				}
				if nativeDiplomaticEmbargo(s, human, ai) {
					t.Fatal("newer generation reverted earlier End Embargo")
				}
				if peace := NativeDiplomaticPactActive(s, ai, human, "peace"); peace != (accepted && terms == nativePeaceTerms) {
					t.Fatal("peace effect did not follow the ordinary response", peace)
				}
				shared := 0
				for _, m := range s.Fog {
					if m.PlayerID == ai && m.TileID == "tile-b" || m.PlayerID == human && m.TileID == "tile-a" {
						shared++
					}
				}
				if gotMap := accepted && terms == nativeMapTerms; (gotMap && shared != 2) || (!gotMap && shared != 0) {
					t.Fatal("Map must disclose to both participants only on acceptance", shared)
				}
			})
		}
	}
}
