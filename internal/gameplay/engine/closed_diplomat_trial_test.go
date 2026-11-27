package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func capturedDiplomatSession(t *testing.T, name string) *nativeSourceResolutionSession {
	t.Helper()
	dir := os.Getenv("CTP_CLOSED_DIPLOMAT_CAPTURES")
	if dir == "" {
		t.Skip("requires PG97 diplomat and Director frontiers")
	}
	raw, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err = json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	r, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	return &nativeSourceResolutionSession{state: &state, runtime: r, ctx: context.Background(), actor: state.NativeSourceTurn.Events.SelectedActor, purpose: nativeParticipantExecute, processing: true}
}

func TestClosedDiplomatTrialCaptured(t *testing.T) {
	for _, name := range []string{"runMotivationTrial", "runClosedNegotiationsEvent", "dispatchSourceDirector"} {
		t.Run(name, func(t *testing.T) {
			base := capturedDiplomatSession(t, name)
			for _, mode := range []string{"complete", "late refusal", "borrowed", "escaped"} {
				t.Run(mode, func(t *testing.T) {
					cold, werr := replayDiplomatTrial(t, base, name, mode, false)
					got, gerr := replayDiplomatTrial(t, base, name, mode, true)
					if !reflect.DeepEqual(got, cold) || werr != nil && werr.Error() != gerr.Error() {
						t.Fatal("guarded and locked outcomes differ", gerr, werr)
					}
					if mode == "complete" {
						assertPublishedSliceStorage(t, "State", reflect.ValueOf(got), reflect.ValueOf(cold))
					}
				})
			}
		})
	}
}

func replayDiplomatTrial(t *testing.T, base *nativeSourceResolutionSession, name, mode string, locked bool) (State, error) {
	t.Helper()
	s := *base
	root := *base.state
	s.state = &root
	// Copy only the test-mutated clocks; keep the original world reachable
	// to detect writes through a predecessor's participants or Director.
	turn := *root.NativeSourceTurn
	root.NativeSourceTurn = &turn
	events := *turn.Events
	turn.Events = &events
	if mode == "late refusal" {
		switch name {
		case "dispatchSourceDirector":
			events.NextSerial = math.MaxUint64
		default:
			turn.Generation = math.MaxUint64
			if name == "runMotivationTrial" {
				turn.Generation -= 21
			}
			cur := *events.Current
			events.Current = &cur
			cur.CallbackFrameGeneration = turn.Generation
		}
	}
	if mode == "borrowed" {
		s.ctx = struct{ context.Context }{context.Background()}
	}
	w := new(LockedActorWriter)
	w.tiles.escaped = mode == "escaped"
	if locked {
		s.sources.actorWriter = w
	}
	prior := root
	before, err := json.Marshal(prior)
	if err != nil {
		t.Fatal(err)
	}
	var fork phasePolicyFork
	switch name {
	case "runMotivationTrial":
		err = s.runMotivationTrial(s.ctx == context.Background(), callbackNeedsAdmission, &fork)
	case "runClosedNegotiationsEvent":
		err = s.runClosedNegotiationsEvent(callbackNeedsAdmission, &fork)
	default:
		err = s.dispatchSourceDirector()
	}
	if (err != nil) != (mode == "late refusal") {
		t.Fatalf("unexpected outcome: %v", err)
	}
	after, e := json.Marshal(prior)
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("wrote through predecessor", e)
	}
	if locked {
		wantLocal := mode == "complete" || mode == "late refusal"
		if (w.slotImages[0] != nil) != wantLocal {
			t.Errorf("wrong local record path; expected %t", wantLocal)
		}
		if wantLocal && fork.publishedCopy {
			t.Error("record savepoint certified unrelated successor")
		}
	}
	if err == nil && (mode == "borrowed" || mode == "escaped") && &prior.Tiles[0] == &root.Tiles[0] {
		t.Fatal("retained prior tile storage after a borrow")
	}
	return root, err
}

func TestClosedDiplomatTrialRequiresExclusiveBoundInputs(t *testing.T) {
	for _, mode := range []string{"local", "same hash different rules", "active trace", "lossy trace", "borrowed rebound", "prior phase proof"} {
		t.Run(mode, func(t *testing.T) {
			s := phaseTailSession(t)
			s.sources.actorWriter = new(LockedActorWriter)
			s.command = &Command{}
			var fork phasePolicyFork
			switch mode {
			case "same hash different rules":
				changed := *s.runtime
				changed.NetworkGame = !changed.NetworkGame
				s.runtime = &changed
			case "active trace":
				s.state.AIObservationTrace.physicalRecorder = &aiPhysicalBodyRecorder{}
			case "lossy trace":
				s.state.AIObservationTrace.production = []AIProductionObservation{}
			case "borrowed rebound":
				s.ctx = directorPublicationPoll{context.Background(), func() error { s.ctx = context.Background(); return nil }}
				if err := s.check(); err != nil {
					t.Fatal(err)
				}
			case "prior phase proof":
				fork.fixed = true
			}
			trial := s.closedDiplomatTrial(actorDiplomacy, &fork)
			if mode != "local" {
				if trial != nil {
					t.Fatal("lent a guarded or previously borrowed trial")
				}
				return
			}
			if trial == nil || trial.command != nil || !reflect.DeepEqual(trial.sources, Sources{}) || trial.state == s.state || trial.state.NativeSourceTurn == s.state.NativeSourceTurn || trial.state.AIObservationTrace == s.state.AIObservationTrace {
				t.Fatal("trial lost private writer boundary")
			}
		})
	}
}

func TestClosedDiplomatTrialDirectorRetry(t *testing.T) {
	cold := capturedDiplomatSession(t, "dispatchSourceDirector")
	locked := capturedDiplomatSession(t, "dispatchSourceDirector")
	writer := new(LockedActorWriter)
	locked.sources.actorWriter = writer

	prior := *locked.state
	turn := prior.NativeSourceTurn
	events, director := turn.Events, turn.Director
	if len(director.Queue) != 1 || director.Held != nil || len(events.Queue) != 0 || events.Current != nil {
		t.Fatal("capture is not a single deferred Director action at quiescence")
	}
	priorAction := &director.Queue[0]
	queued := *priorAction
	serial := events.NextSerial
	events.NextSerial = math.MaxUint64
	if err := locked.dispatchSourceDirector(); err == nil || err.Error() != "native source queue capacity exhausted" {
		t.Fatalf("expected refusal at serial allocation, got %v", err)
	}
	if writer.slotImages[0] == nil {
		t.Fatal("serial refusal did not reach the locked savepoint")
	}
	if locked.state.NativeSourceTurn != turn || turn.Events != events || turn.Director != director || events.NextSerial != math.MaxUint64 {
		t.Fatal("serial refusal replaced or advanced the live frontier")
	}
	events.NextSerial = serial
	if !reflect.DeepEqual(locked.state, cold.state) {
		t.Fatal("restoring the serial did not restore the cold input")
	}

	// Do not reconstruct the session or writer for the retry. The guarded
	// control dispatches directly from its independently decoded input.
	if err := cold.dispatchSourceDirector(); err != nil {
		t.Fatal("guarded dispatch:", err)
	}
	if err := locked.dispatchSourceDirector(); err != nil {
		t.Fatal("retry:", err)
	}
	next := locked.state.NativeSourceTurn
	held := queued
	held.SchedulerEventSerial = serial
	if next.Director.Held == nil || *next.Director.Held != held || len(next.Director.Queue) != 0 {
		t.Fatal("retry did not move the single deferred action into Held")
	}
	event := NativeSourceEvent{Kind: NativeSourceEventBeginScheduler, Actor: queued.Actor, Serial: serial, Turn: prior.Phase.Turn, PlayerRound: queued.Cause.PlayerRound}
	if next.Events.Current != nil || next.Events.NextSerial != serial+1 || !reflect.DeepEqual(next.Events.Queue, []NativeSourceEvent{event}) {
		t.Fatal("retry did not enqueue exactly the held action's TAIL BeginScheduler")
	}
	if !reflect.DeepEqual(locked.state, cold.state) {
		t.Fatal("retry differs from guarded dispatch")
	}

	// The held sequence and its pending GEV make a second dispatch illegal.
	// Check the cold outcome and retain its success as the unchanged oracle.
	if err := locked.dispatchSourceDirector(); err != ErrNativeSourceTurnCallbacksUnavailable || locked.state.NativeSourceTurn != next || !reflect.DeepEqual(locked.state, cold.state) {
		t.Fatal("duplicate retry changed the published frontier", err)
	}
	if err := cold.dispatchSourceDirector(); err != ErrNativeSourceTurnCallbacksUnavailable || !reflect.DeepEqual(cold.state, locked.state) {
		t.Fatal("unexpected guarded duplicate outcome", err)
	}
	if next == turn || next.Director == director || next.Events == events || next.Director.Held == priorAction {
		t.Fatal("published Director or event frontier aliases its predecessor")
	}
	if director.Held != nil || len(director.Queue) != 1 || &director.Queue[0] != priorAction || *priorAction != queued {
		t.Fatal("changed the retained deferred action")
	}
	if events.Current != nil || len(events.Queue) != 0 || events.NextSerial != serial {
		t.Fatal("changed the retained event frontier")
	}
	if locked.command != nil || locked.state.Revision != prior.Revision || locked.state.EventSequence != prior.EventSequence {
		t.Fatal("Director retry produced an additional command or advanced its clocks")
	}
}

func TestClosedDiplomatTrialDirectorLeavesTraversalGuarded(t *testing.T) {
	s := capturedDiplomatSession(t, "dispatchSourceDirector")
	// Even a completed positive route with no cycles can have a Start cause.
	// Its traversal, not just the event kind, distinguishes it from closed Start.
	row := nativeDiplomaticParticipantFor(s.state, s.actor)
	n := row.Negotiations
	visits, err := nativeNegotiationVisitCohort(s.ctx, *s.state, row, n.Callback.PlayerRound, s.runtime)
	if err != nil {
		t.Fatal(err)
	}
	n.Traversal = &NativeNegotiationTraversal{Complete: true, Visits: visits, Cycles: []NativeNegotiationCycle{}, Motivation: row.BeginCaches.MotivationEvaluation.Callback}
	if err := validateNativeDiplomaticParticipants(*s.state); err != nil {
		t.Fatal(err)
	}
	if err := validateNativeSourceDirector(*s.state, s.runtime); err != nil {
		t.Fatal(err)
	}
	cold := *s
	root := *s.state
	cold.state = &root
	want := cold.dispatchSourceDirector()
	w := new(LockedActorWriter)
	s.sources.actorWriter = w
	got := s.dispatchSourceDirector()
	if got != nil || want != nil || !reflect.DeepEqual(s.state, cold.state) {
		t.Fatal("traversal result changed", got, want)
	}
	if w.fixed == 0 || w.slotImages[0] != nil {
		t.Fatal("expected ordinary guarded Director actor fork")
	}
}

func TestClosedDiplomatTrialRejectsLateBorrowedDirectorEdit(t *testing.T) {
	base := capturedDiplomatSession(t, "dispatchSourceDirector")
	exercise := func(editAt int) (int, error) {
		s := *base
		root := *base.state
		s.state = &root
		prior := root.NativeSourceTurn
		w := new(LockedActorWriter)
		s.sources.actorWriter = w
		polls := 0
		s.ctx = directorPublicationPoll{context.Background(), func() error {
			polls++
			if polls == editAt {
				root.Revision++
			}
			return nil
		}}
		err := s.dispatchSourceDirector()
		if editAt > 0 && (root.NativeSourceTurn != prior || root.Revision != base.state.Revision+1 || w.slotImages[0] != nil) {
			t.Fatal("published over final borrowed edit")
		}
		return polls, err
	}
	n, err := exercise(0)
	if err != nil || n == 0 {
		t.Fatal(n, err)
	}
	if _, err = exercise(n); err != ErrNativeSourceFrameUnavailable {
		t.Fatal("missed intervening Director mutation", err)
	}
}
