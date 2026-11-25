package visibility

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestPublicParticipantCursorOmitsPrivateActorEventHeads(t *testing.T) {
	c := &engine.NativeParticipantCursor{PlayerID: "owner", ActorEvents: &engine.NativeActorEvents{}}
	public := publicParticipantCursor(c)
	if public.ActorEvents != nil || public.PlayerID != c.PlayerID || c.ActorEvents == nil {
		t.Fatal("public projection published private heads or mutated controller input")
	}
}
