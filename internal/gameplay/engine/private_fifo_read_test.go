package engine

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestFinishedPrivateFIFODoesNotReadmitInput(t *testing.T) {
	base := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	if err := base.appendPrivateTailAndFinish(NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: base.actor}, nil); err != nil {
		t.Fatal(err)
	}
	run := func(ctx context.Context) (State, float64) {
		var result State
		n := testing.AllocsPerRun(5, func() {
			s := *base
			w := *base.state
			s.state = &w
			s.ctx = ctx
			if err := s.beginJustFinishedPrivateEvent(); err != nil {
				t.Fatal(err)
			}
			result = w
		})
		return result, n
	}
	a, n := run(context.Background())
	b, m := run(context.WithValue(context.Background(), struct{}{}, 1))
	if !reflect.DeepEqual(a, b) || n >= m {
		t.Fatalf("FIFO entry differs or repeated admission: %.0f vs %.0f", n, m)
	}
	t.Logf("%.0f vs %.0f allocations", n, m)
	// Public-facing entry shares only validation, not mutable scheduler rows.
	root := base.state.NativeSourceTurn
	if err := base.beginAdmittedFIFOEvent(cloneNativeSourceTurn); err != nil {
		t.Fatal(err)
	}
	if base.state.NativeSourceTurn.Scheduler == root.Scheduler {
		t.Fatal("public entry transferred a borrowed scheduler")
	}
}
