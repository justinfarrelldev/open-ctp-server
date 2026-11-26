package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"reflect"
	"testing"
)

func TestPopulatedExploreRunReusesOnlyWriterRoster(t *testing.T) {
	s := establishedSlotState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := r.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	policies, err := goalpolicy.CompileOriginalGoalPolicies(context.Background(), pr, goalpolicy.OrderPin{ContentHash: s.Rules.ContentHash, OrderSchemaVersion: r.OrderSchemaVersion, OrderSourceSHA256: r.OrderSourceSHA256, Orders: r.Orders})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range s.Players {
		if p.Controller != ControllerAI || p.NativeIndex == nil {
			continue
		}
		for _, g := range s.NativeSourceTurn.Scheduler.Slots[*p.NativeIndex].Goals {
			if g.Evaluation == nil || g.Evaluation.Explore == nil {
				continue
			}
			d, _ := policies.Goal(g.TypeID)
			ss := nativeSourceResolutionSession{state: &s, runtime: r, ctx: context.Background(), actor: p.ID, processing: true}
			coldRead := func(g NativeSourceGoal, d goalpolicy.OriginalGoalPolicy) (*NativeSourceExploreDecision, error) {
				read, err := ss.beginAIExploreRun()
				if err != nil {
					return nil, err
				}
				return read(g, d)
			}
			want, err := coldRead(g, d)
			if err != nil {
				t.Fatal(err)
			}
			if want == nil {
				break
			}
			read, err := ss.beginAIExploreRun()
			if err != nil {
				t.Fatal(err)
			}
			got, err := read(g, d)
			if err != nil || !reflect.DeepEqual(want, got) {
				t.Fatal("different decision", err)
			}
			measure := func(run exploreWriterRead) float64 {
				return testing.AllocsPerRun(3, func() {
					if _, err := run(g, d); err != nil {
						t.Fatal(err)
					}
				})
			}
			cold := measure(coldRead)
			warm := measure(read)
			if warm >= cold*.9 {
				t.Fatalf("%.0f vs %.0f allocations", warm, cold)
			}
			t.Logf("%.0f vs %.0f", warm, cold)
			for i := range s.Units {
				if s.Units[i].OwnerID != p.ID {
					continue
				}
				s.Units[i].TransportID = "new-carrier"
				fresh, err := ss.beginAIExploreRun()
				if err == nil {
					decision, err := fresh(g, d)
					if err == nil && decision != nil {
						t.Fatal("new run admitted transported settler")
					}
				}
				s.Units[i].TransportID = ""
				break
			}
			s.NativePhysicalOrder = nil
			if _, err := ss.beginAIExploreRun(); err == nil {
				t.Fatal("new run ignored broken roster")
			}
			return
		}
	}
	t.Fatal("missing populated explorer")
}
