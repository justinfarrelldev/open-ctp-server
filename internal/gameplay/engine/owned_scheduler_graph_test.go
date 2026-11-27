package engine

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestOwnedSchedulerGraph(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*NativeSourceSchedulerSlot)
	}{
		{"empty optional and required", func(s *NativeSourceSchedulerSlot) {
			s.Work.AgentDeaths = []NativeSourceAgentDeath{}
			s.Work.ExecCounts["<&"] = math.MinInt32
			s.Work.PrunedCounts["max"] = math.MaxInt32
		}},
		{"checkpoint histories", func(s *NativeSourceSchedulerSlot) {
			s.Work.HumanSortHistory = []*ArchivedHumanSort{nil, mustArchiveSort(t, &NativeSourceHumanSort{Checkpoint: freezePassCheckpoint([]byte{})})}
			s.Work.MatchingHistory = fixtureMatchingHistory(&NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte{1, 2, 3})}, nil)
			s.FieldObjective = &s.Goals[0]
		}},
		{"missing human checkpoint", func(s *NativeSourceSchedulerSlot) { s.Work.HumanSortHistory = []*ArchivedHumanSort{{}} }},
		{"missing matching checkpoint", func(s *NativeSourceSchedulerSlot) { s.Work.Matching = &NativeSourceMatchingPass{} }},
		{"missing sort checkpoint", func(s *NativeSourceSchedulerSlot) { s.Work.Sort = &NativeSourceMatchSort{} }},
		{"repairable count key", func(s *NativeSourceSchedulerSlot) { s.Work.ExecCounts["\xff"] = 2 }},
		{"missing goals", func(s *NativeSourceSchedulerSlot) { s.Goals = nil }},
		{"missing counts", func(s *NativeSourceSchedulerSlot) { s.Work.ExecCounts = nil }},
		{"colliding json keys", func(s *NativeSourceSchedulerSlot) { s.Work.ExecCounts["\xff"] = 1; s.Work.ExecCounts["�"] = 2 }},
		{"escaped work bound", func(s *NativeSourceSchedulerSlot) { s.Work.PrunedCounts[strings.Repeat("<", (8<<20)/6)] = 2 }},
		{"reversed interval", func(s *NativeSourceSchedulerSlot) {
			s.Goals[0].Evaluation.PriorityBounds = &NativeSourcePriorityBounds{Min: 1}
		}},
		{"marshal before decode", func(s *NativeSourceSchedulerSlot) {
			s.Goals[0].Evaluation.PriorityBounds = &NativeSourcePriorityBounds{Min: 1}
			nan := math.NaN()
			s.NewGoals = []NativeSourceGoal{{SettlementValue: &nan}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			turn := nativeSourceCallbackCopyFixture().NativeSourceTurn
			tc.change(&turn.Scheduler.Slots[0])
			v := reflect.ValueOf(turn)
			want, oracle := jsonCodecCopy(v)
			got, err := copyJSONValue(v)
			if oracle != nil {
				if err == nil || err.Error() != oracle.Error() {
					t.Fatalf("copy %v, JSON %v", err, oracle)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got.Interface(), want.Interface()) {
				t.Fatalf("copy differs from JSON: %v", err)
			}
			slot := &got.Interface().(*NativeSourceTurnState).Scheduler.Slots[0]
			if slot.FieldObjective != nil {
				p, err := slot.Work.MatchingHistory[0].Read()
				if err != nil {
					t.Fatal(err)
				}
				setPassByte(&p.Checkpoint, 0, 9)
				*slot.Work.MatchingHistory[0] = *archiveMatchingWriter(p)
				*slot.FieldObjective.SettlementValue = 99
				original := turn.Scheduler.Slots[0]
				if original.Work.MatchingHistory[0].borrow().Checkpoint.bytes()[0] != 1 || *original.FieldObjective.SettlementValue == 99 || *slot.Goals[0].SettlementValue == 99 {
					t.Fatal("checkpoint or field objective not independently owned")
				}
			}
			slot.Work.ExecCounts["changed"] = 1
			slot.Goals[0].Evaluation.Unavailable = "changed"
			if turn.Scheduler.Slots[0].Work.ExecCounts["changed"] != 0 || turn.Scheduler.Slots[0].Goals[0].Evaluation.Unavailable == "changed" {
				t.Fatal("aliased source")
			}
		})
	}
}

func TestOwnedSchedulerGraphAvoidsTurnCodec(t *testing.T) {
	turn := nativeSourceCallbackCopyFixture().NativeSourceTurn
	v := reflect.ValueOf(turn)
	codec := testing.AllocsPerRun(5, func() {
		if _, e := jsonCodecCopy(v); e != nil {
			t.Fatal(e)
		}
	})
	typed := testing.AllocsPerRun(5, func() {
		if _, e := copyJSONValue(v); e != nil {
			t.Fatal(e)
		}
	})
	if typed >= codec/2 {
		t.Fatalf("owned copy %.0f allocations vs codec %.0f", typed, codec)
	}
}

func BenchmarkOwnedSchedulerGraphCapture(b *testing.B) {
	path := os.Getenv("CTP_SCHEDULER_CAPTURE")
	if path == "" {
		b.Skip("set CTP_SCHEDULER_CAPTURE to a captured state JSON file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	var state struct {
		Turn *NativeSourceTurnState `json:"native_source_turn"`
	}
	if err = json.Unmarshal(raw, &state); err != nil || state.Turn == nil || state.Turn.Scheduler == nil {
		b.Fatalf("missing captured scheduler: %v", err)
	}
	v := reflect.ValueOf(state.Turn)
	oracle, err := jsonCodecCopy(v)
	if err != nil {
		b.Fatal(err)
	}
	for _, c := range []struct {
		name string
		copy func(reflect.Value) (reflect.Value, error)
	}{{"generic", copyJSONValue}, {"canonical_fields", func(v reflect.Value) (reflect.Value, error) {
		p, err := copyOwnedSourceTurnFields(v.Interface().(*NativeSourceTurnState))
		return reflect.ValueOf(p), err
	}}} {
		b.Run(c.name, func(b *testing.B) {
			out, err := c.copy(v)
			if err != nil || !reflect.DeepEqual(out.Interface(), oracle.Interface()) {
				b.Fatalf("capture differs from codec: %v", err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if _, err := c.copy(v); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
