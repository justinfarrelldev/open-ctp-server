package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"testing"
)

func fullNativeTermsFixture(t *testing.T) State {
	t.Helper()
	s, _ := diplomaticProtocolFixture(t)
	s = diplomaticSourceFrameConfiguredFixture(t, s, func(r *rules.RuntimeRules) {
		r.NativeDiplomaticTermsVersion = rules.NativeDiplomaticTermsVersion
		r.ResearchStopsVersion = rules.OriginalResearchStopsVersion
	})
	s.Phase.Mode = turns.ModeSimultaneous
	var err error
	s, err = InitializeResearchStops(s)
	if err != nil {
		t.Fatal(err)
	}
	return applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
}
func TestNativeFullTermsPollutionPactRequiresExplicitTargetAndRetainsKnownZero(t *testing.T) {
	s := fullNativeTermsFixture(t)
	c := fixtureCommand()
	c.ActorPlayerID = "player-a"
	c.Type = CommandProposeAgreement
	c.Payload = []byte(`{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"pollution-pact"}`)
	if _, _, _, err := Apply(s, c, s.Rules, fixtureSources()); err == nil {
		t.Fatal("fresh missing pollution target became zero")
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"pollution-pact","argument":{"pollution":0}}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"dip:1:2:1","accept":true}`)
	level, active, err := NativePollutionPactTarget(s, "player-a", "player-b")
	if err != nil || !active || level != 0 {
		t.Fatal("explicit zero target not retained", level, active, err)
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	s, err = DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandSetWar, `{"target_player_id":"player-b","at_war":true}`)
	level, active, err = NativePollutionPactTarget(s, "player-b", "player-a")
	if err != nil || !active || level != 0 {
		t.Fatal("source environmental pact incorrectly cancelled by war", level, active, err)
	}
}

// Execute_Proposal REQUEST_HONOR_POLLUTION falls through into OFFER_END_EMBARGO.
// AI085 deliberately excludes that unrelated side effect, preserving the actual
// typed accepted promise and explicit end-embargo's separate direction.
func TestNativeFullTermsHonorPollutionDoesNotEndUnrelatedEmbargo(t *testing.T) {
	s := fullNativeTermsFixture(t)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandSetEmbargo, `{"target_player_id":"player-b","embargo":true}`)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"request-honor-pollution-agreement","argument":{"pollution":37}}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"dip:1:2:1","accept":true}`)
	if !nativeDiplomaticEmbargo(s, "player-a", "player-b") {
		t.Fatal("honor pollution mutated unrelated embargo")
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:2","target_player_id":"player-b","kind":"offer-end-embargo"}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"dip:1:2:2","accept":true}`)
	if nativeDiplomaticEmbargo(s, "player-a", "player-b") {
		t.Fatal("explicit end embargo not enacted")
	}
}

func TestNativeFullTermsWarKeepsEnvironmentalAndResearchPromisesButEndsWithdraw(t *testing.T) {
	s := fullNativeTermsFixture(t)
	runtime, _ := runtimeRulesForState(s)
	advance := runtime.Advances[0].ID
	kinds := []string{"offer-withdraw-troops", "request-withdraw-troops", "offer-reduce-pollution", "request-honor-pollution-agreement", "offer-stop-research", "request-stop-research"}
	for n, kind := range kinds {
		id, _ := NativeDiplomaticProposalID(1, 2, uint64(n+1))
		extra := ""
		if kind == "offer-reduce-pollution" || kind == "request-honor-pollution-agreement" {
			extra = `,"argument":{"pollution":37}`
		} else if isResearchStopKind(kind) {
			extra = `,"advance_id":"` + advance + `"`
		}
		s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"player-b","kind":"`+kind+`"`+extra+`}`)
		s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":true}`)
	}
	before := cloneResearchStops(relationForPlayers(s, "player-a", "player-b").ResearchStops)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandSetWar, `{"target_player_id":"player-b","at_war":true}`)
	after := relationForPlayers(s, "player-a", "player-b").ResearchStops
	if !reflect.DeepEqual(before, after) || len(after) != 2 {
		t.Fatal("source war cancelled research promises", before, after)
	}
	rows, err := OwnNativeDiplomaticCommitments(s, "player-b")
	if err != nil || len(rows) != 4 {
		t.Fatal(rows, err)
	}
	for _, row := range rows {
		withdraw := nativeCommitmentKind(row.Term.Kind) == "withdraw-troops"
		if (row.EndedTurn != nil) != withdraw {
			t.Fatal("war retired wrong source commitment", row)
		}
	}
}

// The inspector must not turn a malformed stored promise into an authoritative
// compliance input merely because its outer profile and owner still match.
func TestNativeFullTermsCommitmentGetterRejectsReboundSourceAndOwnsArguments(t *testing.T) {
	s := fullNativeTermsFixture(t)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"dip:1:2:1","target_player_id":"player-b","kind":"request-reduce-pollution","argument":{"pollution":0}}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"dip:1:2:1","accept":true}`)
	rows, err := OwnNativeDiplomaticCommitments(s, "player-a")
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	if rows[0].PromisorID != "player-b" || rows[0].BeneficiaryID != "player-a" || *rows[0].Term.Argument.Pollution != 0 {
		t.Fatal(rows)
	}
	*rows[0].Term.Argument.Pollution = 99
	rows, err = OwnNativeDiplomaticCommitments(s, "player-b")
	if err != nil || *rows[0].Term.Argument.Pollution != 0 {
		t.Fatal("getter aliases canonical promise", rows, err)
	}
	s.DiplomaticProtocol.Commitments.Rows[0].ProposalID = "dip:2:1:1"
	if rows, err := OwnNativeDiplomaticCommitments(s, "player-a"); err == nil || rows != nil {
		t.Fatal("rebound promise became authorized fact", rows, err)
	}
}
