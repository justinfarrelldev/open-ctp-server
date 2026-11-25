package ai

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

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
