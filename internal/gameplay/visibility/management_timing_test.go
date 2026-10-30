package visibility

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Source country/city management remains available during the actor's open
// planning phase even when an unrelated physical order is already queued. The
// explicit new timing pin must not advertise additional physical commands.
func TestManagementTimingQueuedProjectionIncludesOnlyActualManagement(t *testing.T) {
	for _, mode := range []string{"simultaneous", "hybrid"} {
		for _, enabled := range []bool{false, true} {
			state := productionOptionsState(t)
			science := 50
			state.Nations = []engine.Nation{{ID: "a", SciencePercent: &science}, {ID: "b"}}
			runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
			if err != nil {
				t.Fatal(err)
			}
			if enabled {
				runtime.ManagementTimingVersion = rules.OriginalManagementTimingVersion
			}
			raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
			if err != nil {
				t.Fatal(err)
			}
			state.Rules.Definitions = raw
			state.Rules.ContentHash = hash
			state.Phase.Mode = mode
			state.Policy.Queue = []engine.TurnPolicyCommand{{Kind: "action", ActorID: "a", CommandID: "queued-physical", IdempotencyKey: "queued-physical", Payload: []byte(`{}`)}}
			p, err := Project(state, "a")
			if err != nil {
				t.Fatal(err)
			}
			if p.Rules.ManagementTimingVersion != runtime.ManagementTimingVersion {
				t.Fatal("public timing pin lost")
			}
			if !enabled {
				if len(p.LegalActions) != 1 || p.LegalActions[0].Command != engine.CommandRoundComplete {
					t.Fatal("legacy queued actions changed")
				}
				continue
			}
			if !hasAction(p.LegalActions, engine.CommandSetScienceRate) || !hasAction(p.LegalActions, engine.CommandQueueProduction) || !hasAction(p.LegalActions, engine.CommandEditProduction) {
				t.Fatalf("ordinary management missing while queued: %+v", p.LegalActions)
			}
			for _, a := range p.LegalActions {
				if a.Command != engine.CommandRoundComplete && !engine.IsManagementCommand(runtime.ManagementTimingVersion, a.Command, a.Payload) {
					t.Fatal("unapproved physical action exposed while queued", a.Command)
				}
			}
			if p.Cities[0].ProductionOptions == nil || p.Cities[0].ProductionOptions.Status != "complete" {
				t.Fatal("management production eligibility unavailable")
			}
			state.Policy.EarlyEnds = []string{"a"}
			closed, err := Project(state, "a")
			if err != nil || len(closed.LegalActions) != 0 {
				t.Fatal("closed planning gained actions", err)
			}
		}
	}
}
