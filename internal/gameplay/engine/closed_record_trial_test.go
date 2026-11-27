package engine

import (
	"context"
	"reflect"
	"testing"
)

func TestClosedRecordHandlerTrial(t *testing.T) {
	s := phaseTailSession(t)
	s.sources.actorWriter = &LockedActorWriter{}
	s.state.AIObservationTrace = &aiObservationTrace{annualBarbarianBirths: map[uint64]nativeAnnualBarbarianArmyBirth{3: {}}}
	s.sources.PrepareNativePolicyResult = func(State, NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
		panic("unexpected factory")
	}
	records := s.nationRecordSet()
	scope := &aiPhysicalBodyScope{commandID: "closed-move"}
	s.state.AIObservationTrace.physicalRecorder = &aiPhysicalBodyRecorder{scope: scope, referenced: map[string]bool{"u": true}, removed: map[string]bool{}}
	old, check, err := s.recordCallbackTrial(actorNations, records)
	if err != nil {
		t.Fatal(err)
	}
	if err = check(); err != nil {
		t.Fatal(err)
	}
	next, check, err := s.closedRecordHandlerTrial(actorNations, records, readSchedulerSlots)
	if err != nil {
		t.Fatal(err)
	}
	if next.sources.hasNativePolicyFactory() || !reflect.DeepEqual(old.state, next.state) {
		t.Fatal("closed trial retained factory or changed codec image")
	}
	rec := next.state.AIObservationTrace.physicalRecorder
	if rec.scope != scope || rec == s.state.AIObservationTrace.physicalRecorder {
		t.Fatal("lost recorder lineage or retained mutable recorder")
	}
	rec.referenced["u"] = false
	delete(next.state.AIObservationTrace.annualBarbarianBirths, 3)
	if err := check(); err != nil || len(s.state.AIObservationTrace.annualBarbarianBirths) != 1 || !s.state.AIObservationTrace.physicalRecorder.referenced["u"] {
		t.Fatal("trace alias or unexpected refusal", err)
	}
	s.ctx = struct{ context.Context }{context.Background()}
	_, check, err = s.closedRecordHandlerTrial(actorNations, records, readSchedulerSlots)
	if err != nil {
		t.Fatal(err)
	}
	s.state.Revision++
	if err = check(); err != ErrNativeSourceFrameUnavailable {
		t.Fatal("borrowed guard", err)
	}
}

func TestClosedRecordHandlerRejectsNilRoot(t *testing.T) {
	s := phaseTailSession(t)
	s.state = nil
	if _, _, err := s.closedRecordHandlerTrial(0, nil, readSchedulerSlots); err != ErrNativeSourceFrameUnavailable {
		t.Fatal(err)
	}
	if err := s.runOpenInitialCityInterfaceEvent(); err != ErrNativeSourceFrameUnavailable {
		t.Fatal(err)
	}
}
func TestClosedRecordHandlerDoesNotInheritTileLease(t *testing.T) {
	s := phaseTailSession(t)
	s.state.Tiles = scopeTiles()
	warmScopeTiles(t, s)
	trial, _, err := s.closedRecordHandlerTrial(0, nil, readSchedulerSlots)
	if err != nil {
		t.Fatal(err)
	}
	if trial.tileReadLease != nil || trial.tileReadRoot != nil {
		t.Fatal("closed handler inherited caller tile proof")
	}
}
