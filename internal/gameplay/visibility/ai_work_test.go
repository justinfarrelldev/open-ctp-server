package visibility

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/events"
)

func TestPrivateAIWorkCannotInfluencePublicSnapshotOrSSE(t *testing.T) {
	// Review invariant (already green): the existing explicit viewer DTO is the
	// only public read authority. Work is not intelligence or public game facts.
	baseline := fixtureState()
	baseline.Players[0].Controller = engine.ControllerAI
	private := baseline
	data, _ := json.Marshal(map[string]any{"schema": engine.AIControllerVersion, "secret": "AI_PRIVATE_MEMORY_CANARY"})
	work, err := engine.NewAIPlayerWork("a", baseline.Phase.Turn, 1, data)
	if err != nil {
		t.Fatal(err)
	}
	private.AIControl = &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 1, RulesHash: private.Rules.ContentHash, CatalogHash: strings.Repeat("a", 64), Players: []engine.AIPlayerWork{work}}
	for _, viewer := range []string{"a", "b"} {
		t.Run(viewer, func(t *testing.T) {
			ordinary, err := AIInput(baseline, viewer)
			if err != nil {
				t.Fatal(err)
			}
			withWork, err := AIInput(private, viewer)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(ordinary, withWork) {
				t.Fatal("private AI work changed player-facing projection")
			}
			encoded, err := engine.CanonicalStateJSON(private)
			if err != nil {
				t.Fatal(err)
			}
			projector := NewProjector(viewer)
			snapshot, err := projector.ProjectSnapshot(events.Viewer{}, encoded)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(snapshot, ordinary) {
				t.Fatal("SSE snapshot included private work")
			}
			event, err := projector.ProjectEvent(events.Viewer{}, events.Event{Type: "command.accepted", Sequence: 1, Revision: 1, PayloadJSON: encoded})
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(event, []byte(work.ContentHash)) || bytes.Contains(event, []byte("ai_control")) || bytes.Contains(event, []byte("CANARY")) {
				t.Fatal("SSE event leaked private work")
			}
		})
	}
}
