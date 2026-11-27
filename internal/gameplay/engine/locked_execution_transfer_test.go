package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestLockedExecutionTransferRequiresAdmittedRouteAndExactOrder(t *testing.T) {
	s := phaseTailSession(t)
	type attempt struct {
		p       NativeCommandPrefix
		cmd     Command
		root    commandRootAdmission
		ctx     context.Context
		runtime *rules.RuntimeRules
	}
	for _, tt := range []struct {
		name   string
		change func(*attempt)
	}{
		{"ready", nil},
		{"borrowed", func(a *attempt) { a.root = borrowedCommandRoot }},
		{"changed fog", func(a *attempt) { a.root = changedLockedRoot }},
		{"different order", func(a *attempt) { a.cmd.ID = "later" }},
		{"legacy projected chooser", func(a *attempt) { a.p.intentOffer = nil }},
		{"unadmitted route", func(a *attempt) { a.p.directEntry = false }},
		{"public prefix", func(a *attempt) { a.p.owned = false }},
		{"State-taking fallback", func(a *attempt) { a.p.intentResumeBlocked = true }},
		{"borrowed poll", func(a *attempt) { a.ctx = struct{ context.Context }{a.ctx} }},
		{"mismatched runtime", func(a *attempt) { r := *a.runtime; r.ContentHash = "other"; a.runtime = &r }},
		{"diplomatic response", func(a *attempt) { a.cmd.Type = CommandRespondAgreement; a.p.expected = a.cmd }},
		{"missing work", func(a *attempt) { a.cmd.AI = nil; a.p.expected = a.cmd }},
		{"alternate exit", func(a *attempt) { a.p.after.Policy.Stage = turns.StageSourceReplay }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			state := *s.state
			state.Phase.Mode = turns.ModeSequential
			cmd := Command{Type: CommandPass, ActorPlayerID: s.actor, AI: &AIWorkTransition{}}
			a := attempt{p: NativeCommandPrefix{after: &state, runtime: s.runtime, owned: true, directEntry: true, expected: cmd, intentOffer: &lockedNativeIntentOffer{command: cmd}}, cmd: cmd, root: unchangedLockedRoot, ctx: context.Background(), runtime: s.runtime}
			if tt.change != nil {
				tt.change(&a)
			}
			next := a.p.directExecution(a.ctx, a.root, a.cmd, a.runtime)
			if tt.change != nil {
				if next != nil || a.p.after != &state {
					t.Fatal("ineligible transfer consumed the planning writer")
				}
				return
			}
			if next != &state || a.p.after != nil || !a.p.resumed || a.p.directExecution(a.ctx, a.root, a.cmd, a.runtime) != nil {
				t.Fatal("not a single transfer of the actual planning writer")
			}
		})
	}
}
