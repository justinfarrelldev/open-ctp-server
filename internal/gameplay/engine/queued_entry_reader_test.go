package engine

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestCapturedQueuedEntryDoesNotAdmitFromItsCandidate(t *testing.T) {
	path := os.Getenv("CTP_QUEUED_ENTRY_CAPTURE")
	if path == "" {
		t.Skip("set a captured raw FIFO ingress")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var input State
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []bool{false, true} {
		hot, err := copyOwnedStateFields(input)
		if err != nil {
			t.Fatal(err)
		}
		r, err := runtimeRulesForState(hot)
		if err != nil {
			t.Fatal(err)
		}
		s := nativeSourceResolutionSession{state: &hot, runtime: r, ctx: context.Background(), actor: hot.NativeSourceTurn.Actor, purpose: nativeParticipantExecute, processing: true}
		s.sources.actorWriter = new(LockedActorWriter)
		s.dispatchAdmission = openClosedDispatchAdmission(s.ctx, &s)
		if err := s.dispatchAdmission.validateChangedWorld(hot, r); err != nil || s.sources.actorWriter.slots.world == nil {
			t.Fatalf("valid capture not seeded: %v", err)
		}
		if invalid {
			// Entry would overwrite this value; reject it before that write.
			hot.NativeSourceTurn.EnteredRevision = hot.Revision + 1
		}
		cold, err := copyOwnedStateFields(hot)
		if err != nil {
			t.Fatal(err)
		}
		head := hot.NativeSourceTurn
		want := beginNativeSourceEvent(&cold)
		got := s.beginAfterPrivateWriter(&hot, s.ctx, nil)
		if reflect.TypeOf(got) != reflect.TypeOf(want) || got != nil && got.Error() != want.Error() || !sameActorStorage(reflect.ValueOf(hot), reflect.ValueOf(cold)) {
			t.Fatalf("candidate diverged: invalid=%t cold=%v owned=%v", invalid, want, got)
		}
		if (got != nil) != invalid || invalid && hot.NativeSourceTurn != head {
			t.Fatalf("incorrect raw refusal or partial publication: %v", got)
		}
	}
}

func TestQueuedEntryRechecksRawWorldWithOwnedSlotReader(t *testing.T) {
	for _, name := range []string{"closed", "escaped", "borrowed dispatch", "changed idle work"} {
		t.Run(name, func(t *testing.T) {
			world, r := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
			s, _ := nativeSourceYearCallback(t, &world, r, 1)
			s.sources.actorWriter = new(LockedActorWriter)
			a := openClosedDispatchAdmission(context.Background(), s)
			s.dispatchAdmission = a
			if a == nil || !a.ownsSlotRead() {
				t.Fatal("missing owned slot reader")
			}
			read := participantValidationRead{state: &world, runtime: r}
			if err := a.validateRead(&read); err != nil {
				t.Fatal(err)
			}
			c := &s.sources.actorWriter.slots
			if c.world == nil {
				t.Fatal("unseeded input")
			}
			old := c.world
			// There is already a Current callback. A *valid* raw read stops at the
			// queue precondition without validating/publishing any candidate; this
			// distinguishes genuine ingress-reader use from a later candidate hit.
			world.Revision++
			dispatchContext := context.Background()
			switch name {
			case "escaped":
				s.sources.disableTileSharing()
			case "borrowed dispatch":
				dispatchContext = context.WithValue(dispatchContext, struct{}{}, 1)
			case "changed idle work":
				world.NativeSourceTurn.Scheduler.Slots[31].Work.ExecCounts = nil
			}
			want := beginNativeSourceEvent(&world)
			if name == "changed idle work" && (want == nil || want == ErrNativeSourceFrameUnavailable) {
				t.Fatalf("fixture did not reach the corrupt quota: %v", want)
			}
			head := world.NativeSourceTurn
			got := s.beginAfterPrivateWriter(&world, dispatchContext, nil)
			if got == nil || want == nil || got.Error() != want.Error() || world.NativeSourceTurn != head {
				t.Fatalf("queue entry: cold=%v owned=%v", want, got)
			}
			if name == "closed" {
				if c.world == old || c.world.Revision != world.Revision {
					t.Fatal("queued entry ignored the owned scheduler reader at raw ingress")
				}
			} else if c.world != old {
				t.Fatal("invalid or borrowed queue entry replaced the certificate")
			}
		})
	}
}
