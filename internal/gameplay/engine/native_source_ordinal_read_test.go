package engine

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestPrivateTurnOrdinalDelta(t *testing.T) {
	for _, pair := range []struct {
		kind     NativeSourceEventKind
		from, to NativeSourceCallbackKind
	}{
		{NativeSourceEventBeginTurn, NativeSourceCallbackNextStrategic, NativeSourceCallbackNextDiplomatic},
		{NativeSourceEventEndTurn, NativeSourceCallbackChooseNextPlayer, NativeSourceCallbackStartNewYear},
		{NativeSourceEventBeginTurn, NativeSourceCallbackPublicWorks, NativeSourceCallbackScience},
	} {
		b := NativeSourceEventFrontier{Current: &NativeSourceEvent{Kind: pair.kind, Callback: pair.from, CallbackOrdinal: 2, CallbackFrameGeneration: 4}}
		a := b
		e := *b.Current
		a.Current = &e
		e.Callback, e.CallbackOrdinal, e.CallbackFrameGeneration = pair.to, 3, 5
		if !privateTurnOrdinal(&b, &a) {
			t.Fatal("closed ordinal took cold path", pair)
		}
		a.Queue = []NativeSourceEvent{}
		if privateTurnOrdinal(&b, &a) {
			t.Fatal("queue normalization inherited")
		}
		a.Queue = nil
		e.Actor = "other"
		if privateTurnOrdinal(&b, &a) {
			t.Fatal("changed actor inherited")
		}
	}
}

func TestEndOrdinalSuccessAndFailure(t *testing.T) {
	state, r := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	session, _ := nativeSourceYearCallback(t, &state, r, 1)
	var writer privateOrdinalStep
	kind := NativeSourceCallbackEnqueueBegin
	if err := writer.enter(&state, kind); err != nil {
		t.Fatal(err)
	}
	if writer.written == nil {
		t.Fatal("no completed ordinal")
	}
	read := func(hot bool) (NativeSourceCallbackReference, error) {
		var input *privateOrdinalStep
		if hot {
			input = &privateOrdinalStep{prior: writer.written}
		}
		return input.reference(&state, session.actor, kind)
	}
	want, err := read(false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := read(true)
	if err != nil || got != want {
		t.Fatal(got, err, want)
	}
	measure := func(hot bool) float64 {
		return testing.AllocsPerRun(5, func() {
			if _, err := read(hot); err != nil {
				t.Fatal(err)
			}
		})
	}
	warm, cold := measure(true), measure(false)
	t.Logf("private End ordinal %.0f allocations, cold %.0f", warm, cold)
	if warm >= cold*.8 {
		t.Fatalf("scope replayed full scheduler: %.0f vs %.0f allocations", warm, cold)
	}
	// Replacing the root loses all private admission, even with identical
	// event fields, actor and revision. A plain borrowed read is always cold.
	original := state.NativeSourceTurn
	replaced := *original
	scheduler := *original.Scheduler
	scheduler.Version = "invalid"
	replaced.Scheduler = &scheduler
	state.NativeSourceTurn = &replaced
	_, replacementErr := read(true)
	_, borrowedErr := read(false)
	if borrowedErr == nil || replacementErr == nil || borrowedErr.Error() != replacementErr.Error() {
		t.Fatalf("replacement hot=%v cold=%v", replacementErr, borrowedErr)
	}
	state.NativeSourceTurn = original
	// A pending move batch observes the live frame. The private reader checks
	// its slot even though neither event actor nor the scheduler root changed.
	row := &state.NativeSourceTurn.Scheduler.Slots[1]
	row.Work.Matching = &NativeSourceMatchingPass{Batch: &NativeSourceMoveBatch{}}
	_, warmErr := read(true)
	_, coldErr := read(false)
	if warmErr == nil || coldErr == nil || coldErr.Error() != warmErr.Error() {
		t.Fatalf("matching diagnostic hot=%v cold=%v", warmErr, coldErr)
	}
	var rejected privateOrdinalStep
	if err := rejected.enter(&state, NativeSourceCallbackWorldBegin); err == nil || rejected.written != nil {
		t.Fatal("failed frame offered an ordinal", err)
	}
}

func closedEndOrdinalFixture(t *testing.T) (*nativeSourceResolutionSession, *privateOrdinalStep) {
	t.Helper()
	state, r := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	s, _ := nativeSourceYearCallback(t, &state, r, 1)
	s.sources.actorWriter = new(LockedActorWriter)
	a := openClosedDispatchAdmission(context.Background(), s)
	if !a.ownsSlotRead() {
		t.Fatal("fixture does not own its slot reader")
	}
	return s, &privateOrdinalStep{dispatch: a}
}

func TestClosedEndOrdinalDoesNotFreezeOneUseWorld(t *testing.T) {
	cold, _ := closedEndOrdinalFixture(t)
	s, step := closedEndOrdinalFixture(t)
	if err := enterNativeSourceCallback(cold.state, NativeSourceCallbackEnqueueBegin); err != nil {
		t.Fatal(err)
	}
	if err := step.enter(s.state, NativeSourceCallbackEnqueueBegin); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cold.state.NativeSourceTurn, s.state.NativeSourceTurn) || step.written == nil {
		t.Fatal("entered header differs from cold writer")
	}
	if s.sources.actorWriter.slots.world != nil {
		t.Fatal("one-use End frame retained a frozen world")
	}
}

func TestClosedEndOrdinalRefusesForeignWorkBeforeBadFIFO(t *testing.T) {
	s, step := closedEndOrdinalFixture(t)
	if err := step.dispatch.validateChangedWorld(*s.state, s.runtime); err != nil {
		t.Fatal(err)
	}
	if s.sources.actorWriter.slots.world == nil {
		t.Fatal("no prior slot certificate")
	}
	h := s.state.NativeSourceTurn
	h.Scheduler.Slots[31].Work.Squads = nil
	h.Events.NextSerial = 0
	want := validateNativeSourceTurn(*s.state, s.runtime)
	if want == nil || want.Error() != "unsupported/unknown source scheduler work" {
		t.Fatalf("cold diagnostic: %v", want)
	}
	for _, tc := range []struct {
		kind NativeSourceCallbackKind
		want error
	}{{"unknown ordinal", ErrNativeSourceTurnCallbacksUnavailable}, {NativeSourceCallbackEnqueueBegin, want}} {
		if got := step.enter(s.state, tc.kind); got == nil || got.Error() != tc.want.Error() || s.state.NativeSourceTurn != h || step.written != nil {
			t.Fatalf("%s: got %v, want %v; header or receipt published on failure", tc.kind, got, tc.want)
		}
	}
}

func TestClosedEndOrdinalRevokesReboundSlotOwner(t *testing.T) {
	for _, change := range []string{"root", "writer", "escape"} {
		t.Run(change, func(t *testing.T) {
			s, step := closedEndOrdinalFixture(t)
			switch change {
			case "root":
				next := *s.state
				s.state = &next
			case "writer":
				s.sources.actorWriter = new(LockedActorWriter)
			case "escape":
				s.sources.disableTileSharing()
			}
			if err := step.enter(s.state, NativeSourceCallbackEnqueueBegin); err != nil {
				t.Fatal(err)
			}
			if step.dispatch.slotRoot != nil || step.dispatch.slots != nil {
				t.Fatal("one-use scan kept the prior owner live for later callbacks")
			}
		})
	}
}
