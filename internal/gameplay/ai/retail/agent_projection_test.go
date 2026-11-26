package retail

import (
	"reflect"
	"testing"
)

func TestScheduleAgentProjectionsExcludeUnrelatedWork(t *testing.T) {
	input := allocationFixture()
	input.FreshStrengths = []AllocationStrength{{AgentID: "a", Strength: Strength{Agents: 1, Attack: 7}}}
	s := newTestSchedule(t, input)
	s, _ = nextTask(t, s)
	cp := s.Checkpoint()
	squads, writes := s.SquadInputs(), s.StrengthWrites()
	if !reflect.DeepEqual(squads, cp.Input.Squads) || !reflect.DeepEqual(writes, cp.Allocation.StrengthWrites) || len(writes) == 0 {
		t.Fatal("wrong projections")
	}
	squads[0].Agents[0].ID = "changed"
	writes[0].AgentID = "changed"
	if !reflect.DeepEqual(s.Checkpoint(), cp) {
		t.Fatal("borrowed matching replay storage")
	}
	cold := testing.AllocsPerRun(15, func() { _ = s.Checkpoint() })
	hot := testing.AllocsPerRun(15, func() { _ = s.SquadInputs(); _ = s.StrengthWrites() })
	if hot >= cold {
		t.Fatalf("projected %.0f vs %.0f", hot, cold)
	}
	var absent *Schedule
	if absent.SquadInputs() != nil || absent.StrengthWrites() != nil {
		t.Fatal("invented absent projection")
	}
}
