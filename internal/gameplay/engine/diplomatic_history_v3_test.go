package engine

import (
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestDiplomaticV3ActualCounterEvidenceHasOriginalBirthAndEnactedTerms(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	for n := range s.Players {
		s.Players[n].Controller = ControllerAI
	}
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s, err = InitializeDiplomaticHistoryV3(s)
	if err != nil {
		t.Fatal(err)
	}
	apply := func(actor, kind, body string) []AIDiplomaticObservation {
		t.Helper()
		c := fixtureCommand()
		c.ActorPlayerID = actor
		c.Type = kind
		c.Payload = json.RawMessage(body)
		next, events, _, err := Apply(s, c, s.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		s = next
		if events[0].AIObservations == nil || events[0].AIObservations.DiplomacySchema != AIDiplomaticObservationVersion3 {
			t.Fatal("actual native owner journal missing", events)
		}
		return events[0].AIObservations.Diplomacy
	}
	apply("player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	id, _ := NativeDiplomaticProposalID(1, 2, 1)
	proposed := apply("player-a", CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"player-b","kind":"peace"}`)
	if len(proposed) != 2 || proposed[0].Native == nil || proposed[0].Native.Negotiation == nil || proposed[0].Native.Negotiation.Generation != 1 || len(proposed[0].Native.Negotiation.Enacted) != 0 {
		t.Fatal("proposal intent credited actual effect", proposed)
	}
	counter := apply("player-b", CommandCounterAgreement, `{"proposal_id":"`+id+`","second":{"kind":"trade"}}`)
	proof := counter[0].Native.Negotiation
	if proof.Second == nil || proof.Second.Kind != "trade" || proof.First.Kind != "peace" || counter[0].FromPlayerID != "player-a" || counter[0].ToPlayerID != "player-b" || proof.ActorPlayerID != "player-b" || len(proof.Enacted) != 0 {
		t.Fatal("counter source orientation/intent", counter)
	}
	accepted := apply("player-a", CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":true}`)
	proof = accepted[0].Native.Negotiation
	if len(proof.Enacted) != 2 || proof.Enacted[0].Kind != "peace" || proof.Enacted[1].Kind != "trade" || len(proof.Pacts) != 2 || proof.Stage != diplomaticAccepted {
		t.Fatal("actual first THEN second receipts", accepted)
	}
	for _, f := range accepted {
		if err := ValidateAIDiplomaticObservationV3(f, f.PlayerID, 1); err != nil {
			t.Fatal(err)
		}
		if err := ValidateAIDiplomaticObservationV2(f, f.PlayerID, 1); err == nil {
			t.Fatal("V3 loosened V2 schema")
		}
	}
}

func TestDiplomaticV3ResearchStopEvidenceClosesBilateralScopeAndDates(t *testing.T) {
	f := AIDiplomaticObservation{PlayerID: "own", Turn: 3, Kind: "native-protocol", FromPlayerID: "own", ToPlayerID: "peer", ProposalID: "dip:1:2:2", Term: "peace", CreatedTurn: 3, Native: &AIDiplomaticProtocolObservation{Version: rules.OriginalDiplomaticCommandsVersion, Negotiation: &NativeNegotiationEvidence{ActorPlayerID: "own", Generation: 2, Stage: diplomaticAwaitReceiver, First: DiplomaticTerm{Kind: "peace"}, Enacted: []DiplomaticTerm{}, Pacts: []DiplomaticPact{}, ResearchStops: []ResearchStopAgreement{{Version: rules.OriginalResearchStopsVersion, ResearcherID: "peer", PartnerID: "own", AdvanceID: "A", StartedTurn: 1}}}}}
	if err := ValidateAIDiplomaticObservationV3(f, "own", 3); err != nil {
		t.Fatal(err)
	}
	for _, malformed := range []string{"foreign-researcher", "foreign-partner", "duplicate-direction", "missing-advance", "future-start", "future-end", "wrong-version"} {
		t.Run(malformed, func(t *testing.T) {
			raw, _ := json.Marshal(f)
			var bad AIDiplomaticObservation
			if err := json.Unmarshal(raw, &bad); err != nil {
				t.Fatal(err)
			}
			stop := &bad.Native.Negotiation.ResearchStops[0]
			switch malformed {
			case "foreign-researcher":
				stop.ResearcherID = "foreign"
			case "foreign-partner":
				stop.PartnerID = "foreign"
			case "duplicate-direction":
				bad.Native.Negotiation.ResearchStops = append(bad.Native.Negotiation.ResearchStops, *stop)
			case "missing-advance":
				stop.AdvanceID = ""
			case "future-start":
				stop.StartedTurn = 4
			case "future-end":
				future := 4
				stop.EndedTurn = &future
			case "wrong-version":
				stop.Version = "future"
			}
			if err := ValidateAIDiplomaticObservationV3(bad, "own", 3); err == nil {
				t.Fatal("native receipt admitted malformed/foreign research promise", malformed)
			}
		})
	}
}

func TestDiplomaticV3FollowThroughEvidenceRetainsSourceKindsAndUnconditionalRemoval(t *testing.T) {
	ref := NativeDiplomaticThreatReference{ID: "dip:1:2:1:threat:trade-embargo", ProposalID: "dip:1:2:1", Generation: 1, FromPlayerID: "own", ToPlayerID: "peer", Kind: "trade-embargo", CreatedTurn: 1}
	f := AIDiplomaticObservation{PlayerID: "own", Turn: 1, Kind: "native-protocol", FromPlayerID: "own", ToPlayerID: "peer", Native: &AIDiplomaticProtocolObservation{Version: rules.OriginalDiplomaticCommandsVersion, FollowThrough: &NativeDiplomaticFollowThroughEvidence{PhaseGeneration: 1, Threats: []NativeDiplomaticThreatReference{ref}, Removed: []string{ref.ID}}}}
	if err := ValidateAIDiplomaticObservationV3(f, "own", 1); err != nil {
		t.Fatal(err)
	}
	for _, malformed := range []string{"duplicate-kind", "missing-embargo-retirement"} {
		t.Run(malformed, func(t *testing.T) {
			raw, _ := json.Marshal(f)
			var bad AIDiplomaticObservation
			if err := json.Unmarshal(raw, &bad); err != nil {
				t.Fatal(err)
			}
			if malformed == "duplicate-kind" {
				second := ref
				second.Generation = 2
				second.ProposalID = "dip:1:2:2"
				second.ID = second.ProposalID + ":threat:trade-embargo"
				bad.Native.FollowThrough.Threats = append(bad.Native.FollowThrough.Threats, second)
			} else {
				bad.Native.FollowThrough.Removed = []string{}
			}
			if err := ValidateAIDiplomaticObservationV3(bad, "own", 1); err == nil {
				t.Fatal("source-impossible follow-through evidence accepted", malformed)
			}
		})
	}
}
