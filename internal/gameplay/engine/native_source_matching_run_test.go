package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func matchingRunCapture(t testing.TB) *nativeSourceResolutionSession {
	t.Helper()
	path := os.Getenv("CTP_NATIVE_GOODY_HUT_STATE")
	if path == "" {
		t.Skip("requires BeginScheduler capture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	r, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	s := &nativeSourceResolutionSession{ctx: context.Background(), state: &state, runtime: r, processing: true, actor: "account-8", purpose: nativeParticipantReadPlan}
	for _, f := range []func() error{s.runUnrankedSchedulerPrimary, s.releaseDirectorSchedulerPost, func() error { return beginNativeSourceEvent(s.state, s) }} {
		if err := f(); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestMatchingRunPositiveMatchesSeparateWorldTrials(t *testing.T) {
	s := matchingRunCapture(t)
	ref := *s
	state := *s.state
	ref.state = &state
	if err := ref.runSeparateSquadChanges(); err != nil {
		t.Fatal(err)
	}
	positive, err := ref.prepareNativeSourceMatchingPass()
	if err != nil || !positive {
		t.Fatal(positive, err)
	}
	decision, err := s.runMatchingPrefix()
	if err != nil || decision == nil || !decision.positive || s.clearOnlyPrepared != ref.clearOnlyPrepared || !reflect.DeepEqual(*s.state, *ref.state) {
		t.Fatal("positive callback or state differs", err)
	}
}

func TestMatchingRunBorrowedMutation(t *testing.T) {
	s := unrankedMatchingFixture(t)
	h := s.state.NativeSourceTurn
	s.ctx = &controllerRuleMutationContext{Context: context.Background(), mutate: func() { s.state.Tiles[0].Pollution++ }}
	_, err := s.runMatchingPrefix()
	if !errors.Is(err, ErrNativeSourceFrameUnavailable) || s.state.NativeSourceTurn != h {
		t.Fatal("published across changed borrowed world", err)
	}
}

func TestMatchingRunCancellation(t *testing.T) {
	s := unrankedMatchingFixture(t)
	h := s.state.NativeSourceTurn
	s.ctx = &nativeCancelAfterChecks{Context: context.Background(), limit: 40}
	_, err := s.runMatchingPrefix()
	if !errors.Is(err, context.Canceled) || s.state.NativeSourceTurn != h {
		t.Fatal("published cancelled trial", err)
	}
}

// Isolate no-ranked-goal allocation on the same admitted physical roster and
// scheduler clock. Both sides must still pass all real scheduler validators.
func unrankedMatchingCapture(t testing.TB) *nativeSourceResolutionSession {
	t.Helper()
	s := matchingRunCapture(t)
	p, _ := playerByIDValue(*s.state, s.actor)
	slot := &s.state.NativeSourceTurn.Scheduler.Slots[*p.NativeIndex]
	slot.Goals = []NativeSourceGoal{}
	return s
}

func separateMatchingRun(t testing.TB, s *nativeSourceResolutionSession) *nativeMatchingDispatch {
	t.Helper()
	for {
		if err := s.runSeparateSquadChanges(); err != nil {
			t.Fatal(err)
		}
		positive, err := s.prepareNativeSourceMatchingPass()
		if err != nil {
			t.Fatal(err)
		}
		d, err := s.matchingDispatch(positive)
		if err != nil {
			t.Fatal(err)
		}
		cycles, err := nativeSourceMatchingCycles(s.runtime)
		if err != nil {
			t.Fatal(err)
		}
		if positive || d.task != nil || d.ref.MatchCycle+1 == cycles {
			return d
		}
		if admitted, err := s.runUnrankedMatchingCycle(); admitted != nil || err != nil {
			t.Fatal(err)
		}
		p := s.state.NativeSourceTurn.Events
		if len(p.Queue) == 0 || p.Queue[0].Kind != NativeSourceEventProcessMatches {
			return nil
		}
		if err := beginNativeSourceEvent(s.state, s); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMatchingRunMatchesAllSeparateCycles(t *testing.T) {
	s := unrankedMatchingFixture(t)
	ref := *s
	state := *s.state
	ref.state = &state
	want := separateMatchingRun(t, &ref)
	got, err := s.runMatchingPrefix()
	if err != nil || got == nil || got.ref.MatchCycle < 5 || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(*s.state, *ref.state) {
		t.Fatal("cycles differ", got, want, err)
	}
}

// A component benchmark: keep the authentic scheduler/player inputs, but
// expand the cold cell inventory to the huge-map size for the copy boundary.
func matchingRun9800(b *testing.B) *nativeSourceResolutionSession {
	b.Helper()
	base := unrankedMatchingCapture(b)
	tiles := append([]Tile(nil), base.state.Tiles...)
	for len(tiles) < 9800 {
		tile := base.state.Tiles[len(tiles)%len(base.state.Tiles)]
		tile.ID, tile.X = fmt.Sprintf("padding-%d", len(tiles)), len(tiles)
		tiles = append(tiles, tile)
	}
	base.state.Tiles = tiles
	return base
}

func BenchmarkMatchingRun9800(b *testing.B) {
	base := matchingRun9800(b)
	for _, name := range []string{"separate-world-trials", "owned-run"} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				s := *base
				root := *base.state
				s.state = &root
				var d *nativeMatchingDispatch
				if name == "owned-run" {
					var err error
					d, err = s.runMatchingPrefix()
					if err != nil {
						b.Fatal(err)
					}
				} else {
					d = separateMatchingRun(b, &s)
				}
				if d == nil || d.ref.MatchCycle < 5 {
					b.Fatal("not a full matching prefix")
				}
			}
		})
	}
}

func unrankedMatchingFixture(t *testing.T) *nativeSourceResolutionSession {
	t.Helper()
	state, r := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) {
		r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion
		r.NativeArmyRosterVersion = rules.NativeArmyRosterVersion
	})
	state.Cities = nil
	if err := InitializeNativeArmyRoster(&state); err != nil {
		t.Fatal(err)
	}
	h := state.NativeSourceTurn
	actor := "normal"
	round := int32(1)
	cursor := nationForID(&state, "nation-normal").NativeParticipant
	cursor.SourceRound = &round
	h.Generation, h.Stage, h.Actor = 3, NativeSourceStageDispatch, actor
	p := h.Events
	p.SelectedActor = actor
	p.NextSerial = 3
	p.Consumed = 1
	p.Queue = []NativeSourceEvent{{Kind: NativeSourceEventProcessMatches, Actor: actor, PlayerRound: round, Turn: 1, Serial: 2}}
	state.Phase.ActivePlayerIndex = 0
	w := h.Scheduler.Slots[1].Work
	max := int64(retail.BadUtility)
	w.MaxUndercommitted = &max
	w.LastGoalChanges = &NativeSourceCallbackReference{
		Version: rules.NativeSourceEventsVersion, RulesHash: r.ContentHash, ProgramHash: r.NativeController.CatalogHash,
		NativeIdentityHash: cursor.NativeIdentityHash, ParticipantInvocation: cursor.Invocation,
		Actor: actor, EventActor: actor, EventKind: NativeSourceEventBeginScheduler, Callback: NativeSourceCallbackBeginScheduler, CallbackOrdinal: 1,
		PlayerRound: 1, FrameTurn: 1, FrameGeneration: 2, FrameStage: NativeSourceStageCallback, EventSerial: 1,
	}
	s := &nativeSourceResolutionSession{state: &state, runtime: r, ctx: context.Background(), actor: actor, processing: true}
	if err := beginNativeSourceEvent(&state, s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *nativeSourceResolutionSession) runSeparateSquadChanges() error {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if err = trial.runUnrankedSquadChangesInTrial(); err != nil {
		return err
	}
	if err = unchanged(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

// Observe the graph at the original context checkpoint between enqueue and
// consumption. The test owns the trial; no gameplay factory receives it.
type matchingInsertProbe struct {
	context.Context
	trial    *nativeSourceResolutionSession
	inserted *NativeSourceTurnState
}

func (p *matchingInsertProbe) Err() error {
	h := p.trial.state.NativeSourceTurn
	if h.Events.Current != nil && len(h.Events.Queue) == 1 && h.Events.Queue[0].MatchCycle == 1 {
		p.inserted = h
	}
	return nil
}
func TestMatchingCycleTransfersInsertedScheduler(t *testing.T) {
	s := unrankedMatchingFixture(t)
	if err := s.runSeparateSquadChanges(); err != nil {
		t.Fatal(err)
	}
	if pos, err := s.prepareNativeSourceMatchingPass(); err != nil || pos {
		t.Fatal(pos, err)
	}
	probe := &matchingInsertProbe{Context: context.Background(), trial: s}
	s.ctx = probe
	before := s.state.NativeSourceTurn
	offer, err := s.runUnrankedMatchingCycleInTrial()
	if offer || err != nil {
		t.Fatal(offer, err)
	}
	after := s.state.NativeSourceTurn
	mid := probe.inserted
	if mid == nil || mid.Scheduler == before.Scheduler || mid.Scheduler != after.Scheduler || mid.Events.Current == nil || after.Events.Current != nil {
		t.Fatal("private nonfinal cycle failed scheduler transfer or FIFO isolation")
	}
}

func TestMatchingRunOlderQueueHeadWins(t *testing.T) {
	s := unrankedMatchingFixture(t)
	p := s.state.NativeSourceTurn.Events
	p.Queue = append(p.Queue, NativeSourceEvent{Serial: p.NextSerial, Actor: s.actor, Turn: 1, PlayerRound: 1, Kind: NativeSourceEventBeginAgreements})
	p.NextSerial++
	d, err := s.runMatchingPrefix()
	p = s.state.NativeSourceTurn.Events
	if err != nil || d != nil || p.Current != nil || len(p.Queue) != 2 || p.Queue[0].Kind != NativeSourceEventBeginAgreements || p.Queue[1].MatchCycle != 1 {
		t.Fatal("skipped older tail", d, p, err)
	}
}

func TestMatchingRunReturnsToFactoryAfterPublication(t *testing.T) {
	for _, tc := range []struct {
		name    string
		capture func(testing.TB) *nativeSourceResolutionSession
	}{{"ProcessMatches", matchingRunCapture}, {"BeginScheduler", beginSchedulerCapture}} {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.capture(t)
			s.processing = false
			want := errors.New("factory denied")
			calls := 0
			s.sources.PrepareNativeParticipantProgress = func(st State, req NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
				calls++
				if st.NativeSourceTurn != s.state.NativeSourceTurn || req.SourceCallback == nil || req.SourceCallback.Callback != NativeSourceCallbackMatchResources {
					t.Fatal("factory called inside trial or outside MatchResources")
				}
				return nil, want
			}
			a, err := s.runInline()
			if a != nil || !errors.Is(err, want) || calls != 1 {
				t.Fatal(a, err, calls)
			}
		})
	}
}

func TestMatchingRunStopsAtBoundBodyNotItsOldSerial(t *testing.T) {
	for _, same := range []bool{false, true} {
		s := unrankedMatchingFixture(t)
		serial := s.state.NativeSourceTurn.Events.Current.Serial
		if !same {
			serial--
		}
		s.matchedBody = &nativeSourceMatchedBody{ref: NativeSourceCallbackReference{EventSerial: serial}}
		d, err := s.runMatchingPrefix()
		p := s.state.NativeSourceTurn.Events
		if err != nil {
			t.Fatal(err)
		}
		if same {
			if d != nil || p.Current == nil || p.Current.MatchCycle != 0 || p.Current.Callback != NativeSourceCallbackMatchResources {
				t.Fatal("consumed bound body", d, p.Current)
			}
			continue
		}
		if d == nil || d.ref.MatchCycle != 5 {
			t.Fatalf("old serial prevented later matching: %+v", d)
		}
	}
}

// Isolate the ownership component (not event validation or actual allocation)
// for the same six cycles: six squads, six preparations, five non-final
// cycle completions. The final opportunity is outside both measured prefixes.
func BenchmarkMatchingOwnership9800(b *testing.B) {
	base := matchingRun9800(b)
	for _, grouped := range []bool{false, true} {
		name := "separate-world-trials"
		if grouped {
			name = "owned-run"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				s := *base
				state := *base.state
				s.state = &state
				var trial *nativeSourceResolutionSession
				var unchanged func() error
				const callbacks = 6*3 - 1 // final opportunity runs outside both prefixes
				for i := 0; i < callbacks; i++ {
					if !grouped || i == 0 {
						var err error
						trial, unchanged, err = s.ownedCallbackTrial()
						if err != nil {
							b.Fatal(err)
						}
					} else if i%3 != 0 {
						if err := trial.renewMatchingWrites(); err != nil {
							b.Fatal(err)
						}
					} else if err := trial.renewOwnedSourceTurn(); err != nil {
						b.Fatal(err)
					}
					if !grouped || i+1 == callbacks {
						if err := unchanged(); err != nil {
							b.Fatal(err)
						}
						*s.state = *trial.state
					}
				}
			}
		})
	}
}

func TestMatchingWritesOwnOnlyActiveSlotAndEvents(t *testing.T) {
	s := unrankedMatchingFixture(t)
	h := s.state.NativeSourceTurn
	other, active := h.Scheduler.Slots[0].Work, h.Scheduler.Slots[1].Work
	frontier := h.Events
	if err := s.renewMatchingWrites(); err != nil {
		t.Fatal(err)
	}
	after := s.state.NativeSourceTurn
	if after.Scheduler.Slots[0].Work != other || after.Scheduler.Slots[1].Work == active || after.Events.Current == frontier.Current || after.Events == frontier {
		t.Fatal("did not isolate only the written branches")
	}
	*after.Scheduler.Slots[1].Work.MaxUndercommitted = 2
	if *active.MaxUndercommitted == 2 {
		t.Fatal("mutable active slot alias")
	}
}

// Restoring a borrowed input before the final exact comparison must not let
// its temporary value influence the run. This poisons the actual source
// scheduler history across several inner callback and cancellation points.
type matchingHistoryMutationContext struct {
	context.Context
	calls   int
	history *int64
	saved   int64
}

func (c *matchingHistoryMutationContext) Err() error {
	c.calls++
	switch c.calls {
	case 2:
		*c.history = 123
	case 35:
		*c.history = c.saved
	}
	return c.Context.Err()
}

func TestMatchingRunIgnoresTransientBorrowedHistory(t *testing.T) {
	s := unrankedMatchingFixture(t)
	history := s.state.NativeSourceTurn.Scheduler.Slots[1].Work.MaxUndercommitted
	c := &matchingHistoryMutationContext{Context: context.Background(), history: history, saved: *history}
	s.ctx = c
	d, err := s.runMatchingPrefix()
	if err != nil || c.calls <= 35 || d == nil || d.ref.MatchCycle != 5 || *s.state.NativeSourceTurn.Scheduler.Slots[1].Work.MaxUndercommitted != c.saved {
		t.Fatal("borrowed history influenced private run", err, c.calls)
	}
}

func TestMatchingRunRejectsInvalidSchedulerHistory(t *testing.T) {
	s := unrankedMatchingFixture(t)
	h := s.state.NativeSourceTurn
	h.Scheduler.Slots[1].Work.LastGoalChanges.NativeIdentityHash = "foreign"
	if d, err := s.runMatchingPrefix(); err == nil || d != nil || s.state.NativeSourceTurn != h {
		t.Fatal("rebound stored BeginScheduler writer", err)
	}
}

func TestMatchingSuccessorKeepsOnlyOwnedColdRows(t *testing.T) {
	s := unrankedMatchingFixture(t)
	// Not a codec fixed point. Merely running in Background cannot authorize sharing at ingress.
	s.state.AchievedFeatIDs = []string{}
	raw := s.state.Tiles
	d, err := s.runMatchingPrefix()
	if err != nil || d == nil || d.positive || d.task != nil || d.ref.MatchCycle != 5 {
		t.Fatal(d, err)
	}
	cold := s.state.Tiles
	if &raw[0] == &cold[0] || s.state.AchievedFeatIDs != nil {
		t.Fatal("unowned or unnormalized ingress")
	}
	raw[0].Pollution++
	if raw[0].Pollution == cold[0].Pollution {
		t.Fatal("escaped input alias")
	}
	ref := *s
	world := *s.state
	ref.state = &world
	if a, err := ref.runUnrankedMatchingCycle(); a != nil || err != nil {
		t.Fatal(a, err)
	}
	old := s.state.NativeSourceTurn
	if a, err := s.finishOwnedMatchingDecision(); a != nil || err != nil {
		t.Fatal(a, err)
	}
	if &cold[0] != &s.state.Tiles[0] || s.state.NativeSourceTurn == old || !reflect.DeepEqual(s.state, ref.state) {
		t.Fatal("expected only a turn fork and identical committed result")
	}
}

func TestProcessSquadRenewalTransfersNormalizedGoalHistory(t *testing.T) {
	s := unrankedMatchingFixture(t)
	trial, _, err := s.ownedCallbackTrial()
	if err != nil {
		t.Fatal(err)
	}
	if err := trial.runUnrankedSquadChangesInTrial(); err != nil {
		t.Fatal(err)
	}
	slot := &trial.state.NativeSourceTurn.Scheduler.Slots[1]
	ref := slot.Work.LastGoalChanges
	want, err := copyOwnedSourceTurnFields(trial.state.NativeSourceTurn)
	if err != nil {
		t.Fatal(err)
	}
	if err := trial.renewProcessedSquads(); err != nil || !reflect.DeepEqual(trial.state.NativeSourceTurn, want) || slot.Work.LastGoalChanges != ref {
		t.Fatal("changed codec or recopied immutable history", err)
	}
}

// Sharing is a property of an uninterrupted owned producer, not of field
// values which happen to compare equal. Do not share across arbitrary polls
// or any mutable private observation trace.
func TestSchedulerSuccessorFallback(t *testing.T) {
	s := unrankedMatchingFixture(t)
	s, _, err := s.ownedCallbackTrial()
	if err != nil {
		t.Fatal(err)
	}
	s.ctx = context.WithValue(context.Background(), struct{}{}, true)
	if s.forkSchedulerSuccessor(finalMatchingWrites) != nil {
		t.Fatal("borrowed poll allowed branch sharing")
	}
	s.ctx = context.Background()
	s.state.AIObservationTrace = &aiObservationTrace{}
	if s.forkSchedulerSuccessor(finalMatchingWrites) != nil {
		t.Fatal("mutable trace allowed branch sharing")
	}
	s.state.AIObservationTrace = nil
	s.state.NativeSourceTurn.Scheduler.Slots[0].Goals = nil
	if s.forkSchedulerSuccessor(finalMatchingWrites) != nil {
		t.Fatal("malformed scheduler allowed branch sharing")
	}
}
