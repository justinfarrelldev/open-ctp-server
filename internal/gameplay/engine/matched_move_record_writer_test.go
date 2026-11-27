package engine

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// Real MoveOrder includes thousands of live position goals and archived passes.
// The entered MoveArmy is an observable rollback root even on a late refusal.
func TestMatchedMoveRecordWriter(t *testing.T) {
	s := capturedMoveOrderSession(t)
	trial, _, err := s.ownedCallbackTrial()
	if err != nil {
		t.Fatal(err)
	}
	codec := trial.state.NativeSourceTurn.Scheduler
	if err = trial.applyMatchedMoveEvent(); err != nil {
		t.Fatal(err)
	}
	if err = trial.beginJustFinishedPrivateEvent(); err != nil {
		t.Fatal(err)
	}
	prior := *trial.state
	p, _ := playerByIDValue(prior, s.actor)
	i := *p.NativeIndex
	cold, err := copyOwnedSourceTurnFields(prior.NativeSourceTurn)
	if err != nil {
		t.Fatal(err)
	}
	images := matchedMoveRecordWriter{selected: i, input: s.state.NativeSourceTurn.Scheduler, codec: codec, writer: prior.NativeSourceTurn.Scheduler}
	if !images.renew(trial) {
		t.Fatal("captured positive goals missed record fork")
	}
	got := trial.state.NativeSourceTurn
	t.Logf("slot capacities: source codec=%d, cold=%d, record=%d", cap(codec.Slots), cap(cold.Scheduler.Slots), cap(got.Scheduler.Slots))
	if !sameActorStorage(reflect.ValueOf(cold), reflect.ValueOf(got)) || len(codec.Slots[i].Goals) == 0 || &codec.Slots[i].Goals[0] != &got.Scheduler.Slots[i].Goals[0] {
		t.Fatal("codec goals copied or changed")
	}
	if err = trial.applyMatchedMoveEventWithWriter(images.writeTurn); err != nil {
		t.Fatal(err)
	}
	before, _ := nativeSourceMoveRecord(&prior, s.actor)
	after, _ := nativeSourceMoveRecord(trial.state, s.actor)
	if len(before.Steps) != 1 || len(after.Steps) != 2 || before == after || &prior.NativeSourceTurn.Scheduler.Slots[i].Goals[0] != &trial.state.NativeSourceTurn.Scheduler.Slots[i].Goals[0] {
		t.Fatal("wrong write set")
	}
}

func TestMatchedMoveRecordWriterFallbacks(t *testing.T) {
	for _, why := range []string{"borrowed", "changed idle", "spare codec slots", "oversize", "missing checkpoint"} {
		t.Run(why, func(t *testing.T) {
			h := &NativeSourceTurnState{Scheduler: newNativeSourceScheduler()}
			pass := &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte{}), Move: &NativeSourceMatchedMove{Steps: []NativeSourceCallbackReference{}, BeforeCheckpoint: freezePassCheckpoint([]byte{})}}
			h.Scheduler.Slots[1].Work.Matching = pass
			codec, err := copyOwnedSourceTurnFields(h)
			if err != nil {
				t.Fatal(err)
			}
			writer := privateEventWriterTurn(codec)
			images := matchedMoveRecordWriter{1, h.Scheduler, codec.Scheduler, writer.Scheduler}
			trial := &nativeSourceResolutionSession{ctx: context.Background(), state: &State{NativeSourceTurn: writer}}
			switch why {
			case "borrowed":
				trial.ctx = context.WithValue(trial.ctx, struct{}{}, 1)
			case "changed idle":
				writer.Scheduler.Slots[31].Goals = []NativeSourceGoal{{TypeID: "GOAL_EXPLORE"}}
			case "spare codec slots":
				slots := make([]NativeSourceSchedulerSlot, len(codec.Scheduler.Slots), len(codec.Scheduler.Slots)+1)
				copy(slots, codec.Scheduler.Slots)
				codec.Scheduler.Slots = slots
			case "oversize":
				writer.Scheduler.Slots[1].Work.Matching.Move.TaskID = strings.Repeat("x", maxNativeSchedulerWorkBytes)
			case "missing checkpoint":
				writer.Scheduler.Slots[1].Work.Matching.Move.BeforeCheckpoint = passCheckpoint{}
			}
			if images.renew(trial) || trial.state.NativeSourceTurn != writer {
				t.Fatal("installed ineligible record fork")
			}
		})
	}
}

func TestMatchedMoveArmyLateRefusal(t *testing.T) {
	prepare := func() *nativeSourceResolutionSession {
		s := capturedMoveOrderSession(t)
		h := s.state.NativeSourceTurn
		h.Generation = ^uint64(0) - 2
		h.Events.Current.CallbackFrameGeneration = h.Generation
		return s
	}
	cold, group := prepare(), prepare()
	if err := cold.runNativeSourceMoveEvent(); err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(cold.state, cold); err != nil {
		t.Fatal(err)
	}
	want := cold.runNativeSourceMoveEvent()
	got := group.runNativeSourceMovePrefix(true)
	if want == nil || got == nil || got.Error() != want.Error() || !reflect.DeepEqual(cold.state, group.state) {
		t.Fatalf("MoveArmy refusal: got %v want %v with identical entered root", got, want)
	}
	move, err := nativeSourceMoveRecord(group.state, group.actor)
	if err != nil || len(move.Steps) != 1 || move.UnitsSerial != 0 {
		t.Fatal("failed receipt escaped", err)
	}
}

func BenchmarkMatchedMoveOrderAndArmy(b *testing.B) {
	s := capturedMoveOrderSession(b)
	start := *s.state
	b.ResetTimer()
	b.ReportAllocs()
	for range b.N {
		world := start
		run := *s
		run.state = &world
		if err := run.runNativeSourceMovePrefix(true); err != nil {
			b.Fatal(err)
		}
	}
}

// The accepted matching task changed only its own work before inserting at
// global tail. MoveOrder may normalize that slot; foreign goals stay private.
func TestMatchedMoveOrderAfterTask(t *testing.T) {
	s := capturedMoveOrderSession(t)
	s, _, err := s.ownedCallbackTrial()
	if err != nil {
		t.Fatal(err)
	}
	s.state.AIObservationTrace = nil
	p, _ := playerByIDValue(*s.state, s.actor)
	i := *p.NativeIndex
	codec := s.state.NativeSourceTurn.Scheduler
	s.state.NativeSourceTurn = privateEventWriterTurn(s.state.NativeSourceTurn)
	cold := s.forkSchedulerSuccessor(moveOrderWrites)
	fast := s.forkSchedulerSuccessorWithMoveCodec(moveOrderWrites, codec)
	if cold == nil || fast == nil || !reflect.DeepEqual(cold.state, fast.state) {
		t.Fatal("task successor codec mismatch")
	}
	j := 1
	if j == i {
		j = 2
	}
	if fast.state.NativeSourceTurn.Scheduler.Slots[j].Work != codec.Slots[j].Work || fast.state.NativeSourceTurn.Scheduler.Slots[i].Work == codec.Slots[i].Work {
		t.Fatal("did not isolate task slot")
	}
}

func TestMatchedMoveTaskTraceKeepsGuard(t *testing.T) {
	s := capturedMoveOrderSession(t)
	s, _, err := s.ownedCallbackTrial()
	if err != nil {
		t.Fatal(err)
	}
	s.state.AIObservationTrace = &aiObservationTrace{}
	p, _ := playerByIDValue(*s.state, s.actor)
	i := *p.NativeIndex
	codec := s.state.NativeSourceTurn.Scheduler
	s.state.NativeSourceTurn = privateEventWriterTurn(s.state.NativeSourceTurn)
	trial, guard, err := s.moveOrderCallbackTrial(codec)
	if err != nil || guard == nil {
		t.Fatal("missing traced guard", err)
	}
	cold, _, err := s.actorCallbackTrial(actorArmies)
	if err != nil || !reflect.DeepEqual(cold.state, trial.state) {
		t.Fatal("traced savepoint diverged", err)
	}
	j := 1
	if j == i {
		j = 2
	}
	if codec.Slots[j].Work != trial.state.NativeSourceTurn.Scheduler.Slots[j].Work {
		t.Fatal("trace forced a whole scheduler copy")
	}
	s.state.Revision++
	if err = guard(); err == nil {
		t.Fatal("lost original world guard")
	}
}
