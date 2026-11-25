package ai

import (
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestNativeSourceProposalResponseUsesRecipientWorkAndShownReceipt(t *testing.T) {
	old, err := engine.NewAIPlayerWork("recipient", 1, 3, []byte(`{"schema":"`+engine.AIControllerVersion+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	in := ControllerInput{GameID: 1, RulesHash: strings.Repeat("a", 64), CatalogHash: strings.Repeat("b", 64), Version: engine.AIControllerVersion,
		Projection: visibility.Projection{ViewerPlayerID: "recipient", Turn: 2}, Work: &old, NativeSourceEventsVersion: rules.NativeSourceEventsVersion}
	task := &engine.NativeSourceProposalResponseTask{ReceiverID: "recipient", ProposalID: "dip:1:2:2", Generation: 2, ShownSerial: 8, Accept: false}
	step, err := planNativeSourceProposalResponse(context.Background(), in, task)
	if err != nil {
		t.Fatal(err)
	}
	if step.Command == nil || step.Command.Type != engine.CommandRespondAgreement || string(step.Command.Payload) != `{"accept":false,"proposal_id":"dip:1:2:2"}` || step.CommandID != "native-proposal-response:dip:1:2:2:8" {
		t.Fatalf("ordinary response differs from actual Shown outcome: %+v", step)
	}
	if step.Work == nil || step.Work.ExpectedHash != old.ContentHash || step.Work.ExpectedSequence != old.Sequence || step.Work.Next.PlayerID != "recipient" || step.Work.Next.Turn != 2 || step.Work.Next.Sequence != 4 {
		t.Fatalf("response is not bound to original recipient work: %+v", step.Work)
	}
	in.Projection.ViewerPlayerID = "sender"
	if _, err := planNativeSourceProposalResponse(context.Background(), in, task); err == nil {
		t.Fatal("foreign planner obtained a body")
	}
}

func TestNativeSourceProposalPayloadKeepsOrderedInitialMapTerms(t *testing.T) {
	for _, c := range []struct {
		kind, second, want string
	}{
		{"peace", "", `{"kind":"peace","proposal_id":"dip:1:2:2","target_player_id":"human"}`},
		{"request-end-embargo", "", `{"kind":"request-end-embargo","proposal_id":"dip:1:2:2","target_player_id":"human"}`},
		{"request-map", "offer-map", `{"initial_second":{"kind":"offer-map"},"kind":"request-map","proposal_id":"dip:1:2:2","target_player_id":"human"}`},
	} {
		t.Run(c.kind, func(t *testing.T) {
			task := engine.NativeSourceProposalTask{ProposalID: "dip:1:2:2", ReceiverID: "human", Kind: c.kind, SecondKind: c.second, Generation: 2}
			raw, err := nativeSourceProposalPayload(task)
			if err != nil || string(raw) != c.want {
				t.Fatalf("payload = %s, %v; want %s", raw, err, c.want)
			}
			canonical, err := engine.NormalizeNativeSourceBodyPayload(engine.CommandProposeAgreement, raw)
			if err != nil || string(canonical) != c.want {
				t.Fatalf("locked body = %s, %v; want %s", canonical, err, c.want)
			}
		})
	}
}
