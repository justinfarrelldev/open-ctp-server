package engine

import (
	"reflect"
	"testing"
)

func BenchmarkPreRenewal(b *testing.B) {
	s := beginSchedulerCapture(b)
	trial, _, err := s.ownedCallbackTrial()
	if err != nil {
		b.Fatal(err)
	}
	for _, v := range []struct {
		name string
		run  func() error
	}{{"full", trial.renewOwnedSourceTurn}, {"transfer", trial.renewAfterSchedulerPre}} {
		b.Run(v.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if err := v.run(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestPreRenewalTransfersPrivateScheduler(t *testing.T) {
	s := beginSchedulerCapture(t)
	trial, _, err := s.ownedCallbackTrial()
	if err != nil {
		t.Fatal(err)
	}
	before := trial.state.NativeSourceTurn
	oracle, err := copyOwnedSourceTurnFields(before)
	if err != nil {
		t.Fatal(err)
	}
	if err = trial.renewAfterSchedulerPre(); err != nil {
		t.Fatal(err)
	}
	next := trial.state.NativeSourceTurn
	if !reflect.DeepEqual(oracle, next) {
		t.Fatal("changed normalized state")
	}
	if next.Scheduler != before.Scheduler || next.Scheduler == s.state.NativeSourceTurn.Scheduler {
		t.Fatal("did not transfer private scheduler")
	}
	if next.Events == before.Events || next.Events.Current == before.Events.Current {
		t.Fatal("aliased renewed callback")
	}
	next.Scheduler.NextGoalSequence++
	if reflect.DeepEqual(next.Scheduler, s.state.NativeSourceTurn.Scheduler) {
		t.Fatal("trial write reached original")
	}
}
