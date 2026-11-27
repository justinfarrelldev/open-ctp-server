package engine

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func rev97PlayerBegin(t *testing.T) *nativeSourceResolutionSession {
	t.Helper()
	path := os.Getenv("CTP_PLAYER_BEGIN_CAPTURE")
	if path == "" {
		t.Skip("set CTP_PLAYER_BEGIN_CAPTURE to rev97")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state, err := decodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := readOnlyRuntimeForState(state)
	if err != nil {
		t.Fatal(err)
	}
	s := &nativeSourceResolutionSession{state: &state, actor: state.NativeSourceTurn.Actor, ctx: context.Background(), runtime: rt, purpose: nativeParticipantReadPlan, processing: true}
	if err := beginNativeSourceEvent(&state, s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPlayerBeginWriteSetMatchesCold(t *testing.T) {
	hot, cold := rev97PlayerBegin(t), rev97PlayerBegin(t)
	ref, err := CurrentNativeSourceCallbackReference(*hot.state, hot.actor, NativeSourceCallbackPlayerBegin)
	if err != nil {
		t.Fatal(err)
	}
	measure := func(check playerBeginReferenceCheck) float64 {
		return testing.AllocsPerRun(3, func() {
			if err := check(*hot.state, ref); err != nil {
				t.Fatal(err)
			}
		})
	}
	scoped, full := measure(checkPlayerBeginResetReference), measure(coldPlayerBeginReference)
	if scoped >= full*.9 {
		t.Fatalf("archive replay: scoped %.0f cold %.0f", scoped, full)
	}
	var cancel context.CancelFunc
	cold.ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	run := func(s *nativeSourceResolutionSession) float64 {
		before := *s.state
		return testing.AllocsPerRun(2, func() {
			*s.state = before
			if err := runNativeSourcePlayerBegin(s, callbackNeedsAdmission); err != nil {
				t.Fatal(err)
			}
		})
	}
	a, b := run(hot), run(cold)
	if !reflect.DeepEqual(*hot.state, *cold.state) {
		t.Fatal("different PlayerStrengths frontier")
	}
	if a >= b*.95 {
		t.Fatalf("inactive history replayed: private %.0f cold %.0f", a, b)
	}
}

// Faults belong to live inputs, not fabricated archive revisions. The full
// validator remains the error-order oracle even with two faults in one image.
func TestPlayerBeginChangedDependencyDiagnostics(t *testing.T) {
	state := nativeReadinessSourceEventState(t, func(rt *rules.RuntimeRules) { rt.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	if err := beginNativeSourceEvent(&state); err != nil {
		t.Fatal(err)
	}
	ref, err := CurrentNativeSourceCallbackReference(state, "human", NativeSourceCallbackPlayerBegin)
	if err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*State){
		"selected work before fifo": func(s *State) {
			s.NativeSourceTurn.Scheduler.Slots[1].Work.PrunedCounts["invalid"] = 1
			s.NativeSourceTurn.Events.NextSerial = 1
		},
		"foreign pending work before fifo": func(s *State) {
			s.NativeSourceTurn.Scheduler.Slots[31].Work.Matching = &NativeSourceMatchingPass{Batch: &NativeSourceMoveBatch{}}
			s.NativeSourceTurn.Events.NextSerial = 1
		},
		"army reset": func(s *State) {
			nationForID(s, "nation-human").NativeParticipant.ArmyBegin = &NativePlayerArmyBegin{Reset: ref, CargoCapacity: -1}
		},
		"pending country phase": func(s *State) { nationForID(s, "nation-human").NativeParticipant.Pending = &NativeParticipantPending{} },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := cloneStateForNormalization(state)
			edit(&candidate)
			want := coldPlayerBeginReference(candidate, ref)
			got := checkPlayerBeginResetReference(candidate, ref)
			if want == nil || got == nil || want.Error() != got.Error() {
				t.Fatalf("cold=%v scoped=%v", want, got)
			}
		})
	}
}

func TestPlayerBeginPublicResetsReopenBorrowedWorld(t *testing.T) {
	state := nativeReadinessSourceEventState(t, func(rt *rules.RuntimeRules) { rt.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	if err := beginNativeSourceEvent(&state); err != nil {
		t.Fatal(err)
	}
	ref, err := CurrentNativeSourceCallbackReference(state, "human", NativeSourceCallbackPlayerBegin)
	if err != nil {
		t.Fatal(err)
	}
	for name, reset := range map[string]func(context.Context, *State, NativeSourceCallbackReference) error{"vision": BeginNativeMapUnitVisionAtCallback, "requests": ResetNativeDiplomaticPlayerRequests, "gold": ClearNativeEconomyPlayerGoldStats} {
		t.Run(name, func(t *testing.T) {
			candidate := cloneStateForNormalization(state)
			ctx := directorPublicationPoll{context.Background(), func() error {
				candidate.NativeSourceTurn.Scheduler.Slots[31].Work.PrunedCounts["stale"] = 1
				return nil
			}}
			got := reset(ctx, &candidate, ref)
			want := coldPlayerBeginReference(candidate, ref)
			if want == nil || got == nil || want.Error() != got.Error() {
				t.Fatalf("cold=%v got=%v", want, got)
			}
			ctx.poll = func() error { return context.Canceled }
			if err := reset(ctx, &candidate, ref); err != context.Canceled {
				t.Fatalf("did not cancel before admission: %v", err)
			}
		})
	}
}

func TestPlayerBeginFlagWriterLosesInvocationWitness(t *testing.T) {
	s := rev97PlayerBegin(t)
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackPlayerBegin)
	if err != nil {
		t.Fatal(err)
	}
	if err := beginNativePlayerTurnFlags(s.state, ref); err != nil {
		t.Fatal(err)
	}
	flags := nationForID(s.state, nationForPlayer(*s.state, s.actor)).NativeEconomy.TurnFlags
	// Same revision and scheduler. The actor no longer has the transient
	// IsTurnOver witness, so an older LastBegin cannot bind any goal writer.
	flags.LastBegin.ParticipantInvocation--
	want := coldPlayerBeginReference(*s.state, ref)
	got := checkPlayerBeginResetReference(*s.state, ref)
	if want == nil || got == nil || got.Error() != want.Error() {
		t.Fatalf("cold=%v scoped=%v", want, got)
	}
}

func TestPlayerBeginLegacyBatchSlotVisit(t *testing.T) {
	state := nativeReadinessSourceEventState(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	rt := mustNativeBirthRuntime(t, state)
	// A deliberately unreadable checkpoint is a tripwire for entering the slot
	// validator. This tests selection after admission, not public ingress.
	const foreign = 31
	batch := &NativeSourceMoveBatch{}
	state.NativeSourceTurn.Scheduler.Slots[foreign].Work.Matching = &NativeSourceMatchingPass{Batch: batch, Checkpoint: freezePassCheckpoint([]byte("unreadable"))}
	for _, tc := range []struct {
		name     string
		selected int
		work     *NativeSourceBatchWork
		visit    bool
	}{
		{"foreign legacy", 1, nil, false},
		{"selected legacy", foreign, nil, true},
		{"FIFO only", -1, nil, true},
		{"foreign work head", 1, &NativeSourceBatchWork{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			batch.WorkBase = tc.work
			err := validateParticipantAndFIFOSlots(state, rt, tc.selected)
			if (err != nil) != tc.visit {
				t.Fatalf("expected foreign slot visit=%v, got error %v", tc.visit, err)
			}
		})
	}
}

func TestPlayerBeginSuccessfulPublicationMatchesCold(t *testing.T) {
	state := nativeReadinessSourceEventState(t, func(r *rules.RuntimeRules) {
		r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion
		r.NativeEconomy.GoldStatsVersion = rules.NativeGoldStatsVersion
		configureGovernorDiplomacyCatalog(t, r)
		r.NativeEconomy.PipelineVersion = rules.NativeEconomicPipelineV1
		for _, g := range r.NativeEconomy.Governments {
			r.NativeEconomy.PipelineGovernments = append(r.NativeEconomy.PipelineGovernments, rules.NativeEconomicPipelineGovernment{ID: g.ID, PollutionCoefficient: 1})
		}
		r.NativeEconomy.PipelineConstants = &rules.NativeEconomicPipelineConstants{AveragePollutionTurns: 5}
		r.DiplomaticCommandsVersion = rules.OriginalDiplomaticCommandsVersion
		r.NativeDiplomaticParticipantVersion = rules.NativeDiplomaticParticipantVersion
		r.NativeArmyRosterVersion = rules.NativeArmyRosterVersion
	})
	r := mustNativeBirthRuntime(t, state)
	program, err := r.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	state, err = InitializeDiplomaticProtocol(state, program)
	if err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeDiplomaticParticipants(context.Background(), &state, program); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeArmyRoster(&state); err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(&state); err != nil {
		t.Fatal(err)
	}
	run := func(ctx context.Context) State {
		candidate := cloneStateForNormalization(state)
		s := nativeSourceResolutionSession{ctx: ctx, state: &candidate, actor: "human", runtime: r, processing: true, purpose: nativeParticipantReadPlan}
		if err := runNativeSourcePlayerBegin(&s, callbackNeedsAdmission); err != nil {
			t.Fatal(err)
		}
		return candidate
	}
	coldCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	hot, cold := run(context.Background()), run(coldCtx)
	if hot.NativeSourceTurn.Events.Current.Callback != NativeSourceCallbackPlayerStrengths || !reflect.DeepEqual(hot, cold) {
		t.Fatal("different PlayerStrengths frontier")
	}
}
