package engine

import (
	"context"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSchedulerWorkCapture(tb testing.TB) (State, *rules.RuntimeRules) {
	tb.Helper()
	dir := os.Getenv("CTP_NATIVE_SCHEDULER_VALIDATION_STATES")
	if dir == "" {
		tb.Skip("requires authentic scheduler validation captures")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "before-account-8-command-3.json"))
	if err != nil {
		tb.Fatal(err)
	}
	state, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		tb.Fatal(err)
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		tb.Fatal(err)
	}
	return state, runtime
}

func TestNativeSourceSchedulerWorkCaptureAllocations(t *testing.T) {
	state, runtime := nativeSchedulerWorkCapture(t)
	validate := func() {
		if err := validateNativeSourceSchedulerWork(state, runtime); err != nil {
			t.Fatal(err)
		}
	}
	const runs = 3
	allocs := testing.AllocsPerRun(runs, validate)
	// ca3990b5 uses about 396,000 allocations on this exact capture. Allow
	// headroom for dependency/runtime variation while requiring material reuse.
	t.Logf("allocations per validation: %.0f", allocs)
	if allocs > 360_000 {
		t.Fatalf("allocations %.0f exceed 360,000 on the populated scheduler capture", allocs)
	}
	var before, after goruntime.MemStats
	goruntime.ReadMemStats(&before)
	for range runs {
		validate()
	}
	goruntime.ReadMemStats(&after)
	allocated := (after.TotalAlloc - before.TotalAlloc) / runs
	// Full movement preference during a boolean-only archived bid costs over
	// 19 MiB here even with local geometry reuse.
	t.Logf("bytes allocated per validation: %d", allocated)
	if allocated > 18<<20 {
		t.Fatalf("allocated %d bytes per validation, want at most 18 MiB", allocated)
	}
}

func TestNativeSourceHumanSortRoutePreparationIsLocalToOneReplay(t *testing.T) {
	state := State{Tiles: []Tile{{ID: "tile"}}}
	var replay nativeHumanSortRoutePreparation
	first := replay.spatialIndex(state, "own", nil)
	if first == nil || replay.spatialIndex(state, "own", nil) != first {
		t.Fatal("same replay rebuilt its immutable spatial facts")
	}
	var outsideReplay *nativeHumanSortRoutePreparation
	if outsideReplay.spatialIndex(state, "own", nil) == outsideReplay.spatialIndex(state, "own", nil) {
		t.Fatal("caller-controlled replay received shared mutable preparation")
	}
}

func TestCancellableHistoricalRouteSharesOnlyGeometry(t *testing.T) {
	s := State{Tiles: []Tile{{ID: "a"}, {ID: "b", X: 1}}, Cities: []City{{TileID: "a", OwnerID: "old"}}}
	prep := nativeHumanSortRoutePreparation{geometryOnly: true}
	a := prep.spatialIndex(s, "own", nil)
	s.Cities[0].OwnerID = "new"
	b := prep.spatialIndex(s, "own", nil)
	if a == b || a.geometry != b.geometry || a.cityOwners["a"] != "old" || b.cityOwners["a"] != "new" {
		t.Fatal("must reuse only detached coordinates")
	}
	s.Tiles = slices.Clone(s.Tiles)
	s.Tiles[0].ID = "replacement"
	c := prep.spatialIndex(s, "own", nil)
	if c.geometry == b.geometry || c.tiles[c.byID["replacement"]].ID != "replacement" {
		t.Fatal("reused different projection geometry")
	}
}

func TestNativeSourceHumanSortProvenanceReplayErrors(t *testing.T) {
	state, runtime := nativeSchedulerWorkCapture(t)
	var slot *NativeSourceSchedulerSlot
	for i := range state.NativeSourceTurn.Scheduler.Slots {
		s := &state.NativeSourceTurn.Scheduler.Slots[i]
		if s.Work != nil && s.Work.HumanSort != nil && s.Work.LastGoalChanges != nil && s.Work.HumanSort.Callback == *s.Work.LastGoalChanges {
			slot = s
			break
		}
	}
	if slot == nil {
		t.Fatal("expected a current human Sort with a bound goal projection")
	}
	sorted := slot.Work.HumanSort
	p := sorted.Provenance
	var cp nativeSourceHumanAllocation
	if err := decodeNativeGenesisObject(sorted.Checkpoint.bytes(), &cp); err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, want string) {
		t.Helper()
		for _, ctx := range []context.Context{context.TODO(), context.Background()} {
			err := validateNativeSourceHumanSortProvenance(ctx, state, sorted.Callback.Actor, p, sorted.Callback, cp.Input, runtime)
			if (err == nil && want != "") || (err != nil && err.Error() != want) {
				t.Fatalf("%v: got %v, want %q", ctx, err, want)
			}
		}
	}
	check(t, "")
	// Mutate a late goal, after earlier goals exercised the same strategy.
	index := -1
	for i, goal := range p.Goals {
		if goal.Evaluation != nil && goal.Evaluation.Explore != nil {
			index = i
		}
	}
	if index < 1 {
		t.Fatal("expected repeated exploration in human Sort")
	}
	for _, test := range []struct {
		name   string
		mutate func(*NativeSourceGoal)
		want   string
	}{
		{"knowledge before invalid Map", func(g *NativeSourceGoal) {
			g.Evaluation.RawPriority = new(int64)
			g.Evaluation.Explore.MapCallback.EventSerial = 0
		}, "exploration decision masquerades as source knowledge"},
		{"invalid coordinate before invalid strategy", func(g *NativeSourceGoal) {
			g.Evaluation.Explore.HomeX = -1
			g.Evaluation.Explore.Strategy.CatalogHash = "foreign"
		}, ErrNativeSourceFrameUnavailable.Error()},
		{"same-revision foreign strategy", func(g *NativeSourceGoal) {
			g.Evaluation.Explore.Strategy.CatalogHash = "foreign"
		}, "foreign retained source strategy catalog"},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := p.Goals[index]
			live := slot.Goals[index]
			defer func() { p.Goals[index], slot.Goals[index] = before, live }()
			goal := before
			goal.Evaluation = cloneNativeSourceGoalEvaluation(goal.Evaluation)
			test.mutate(&goal)
			p.Goals[index], slot.Goals[index] = goal, goal
			check(t, test.want)
		})
	}
	player, _ := playerByIDValue(state, sorted.Callback.Actor)
	cursor := nationForID(&state, player.NationID).NativeParticipant
	contacts := uint32(1) << uint(*player.NativeIndex)
	t.Run("caller context changes cursor after initial validation", func(t *testing.T) {
		before := cursor.ContactedPlayers
		defer func() { cursor.ContactedPlayers = before }()
		ctx := &humanSortReplayCheckContext{Context: context.Background(), change: func() { cursor.ContactedPlayers = &contacts }}
		err := validateNativeSourceHumanSortProvenance(ctx, state, sorted.Callback.Actor, p, sorted.Callback, cp.Input, runtime)
		if err == nil || err.Error() != "unbound/self source contact bits" {
			t.Fatalf("fresh goal validation did not see changed cursor: %v", err)
		}
	})
	cursor.ContactedPlayers = &contacts
	check(t, "unbound/self source contact bits")
}

type humanSortReplayCheckContext struct {
	context.Context
	checks int
	change func()
}

func (c *humanSortReplayCheckContext) Err() error {
	c.checks++
	if c.checks == 2 { // policy compilation, after the initial cursor check
		c.change()
	}
	return c.Context.Err()
}

func BenchmarkNativeSourceSchedulerWorkCapture(b *testing.B) {
	state, runtime := nativeSchedulerWorkCapture(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := validateNativeSourceSchedulerWork(state, runtime); err != nil {
			b.Fatal(err)
		}
	}
}

func TestNativeSourceSchedulerWorkExploreScan(t *testing.T) {
	state, runtime := nativeSchedulerWorkCapture(t)
	var slot *NativeSourceSchedulerSlot
	var goal NativeSourceGoal
	for i := range state.NativeSourceTurn.Scheduler.Slots {
		s := &state.NativeSourceTurn.Scheduler.Slots[i]
		for _, g := range s.Goals {
			if g.Evaluation != nil && g.Evaluation.Explore != nil && s.Work != nil && s.Work.LastGoalChanges != nil && *s.Work.LastGoalChanges == g.Evaluation.Callback {
				slot, goal = s, g
				break
			}
		}
		if slot != nil {
			break
		}
	}
	if slot == nil {
		t.Fatal("capture lacks a bound exploration decision")
	}
	validate := func() {
		if err := validateNativeSourceSchedulerWork(state, runtime); err != nil {
			t.Fatal(err)
		}
	}
	baseline := testing.AllocsPerRun(3, validate)
	for range 32 {
		slot.NewGoals = append(slot.NewGoals, goal)
	}
	additional := testing.AllocsPerRun(3, validate) - baseline
	t.Logf("32 additional exploration evaluations: %.0f allocations", additional)
	// Allow the per-goal reference and witness checks, including race instrumentation, but not a second replay.
	if additional > 32*2 {
		t.Errorf("repeated exploration evaluations added %.0f allocations", additional)
	}
	last := &slot.NewGoals[len(slot.NewGoals)-1]
	last.Evaluation = cloneNativeSourceGoalEvaluation(goal.Evaluation)
	// A plausible historical callback is not necessarily the slot's writer.
	last.Evaluation.Callback.EventSerial--
	work := slot.Work
	slot.Work = nil
	validate()
	slot.Work = work
	if err := validateNativeSourceSchedulerWork(state, runtime); err == nil || err.Error() != "unsupported source goal evaluation" {
		t.Fatalf("mismatched work writer: got %v", err)
	}
	last.Evaluation.Callback = goal.Evaluation.Callback
	last.Evaluation.Explore.Priority++
	for _, w := range []*NativeSourceSchedulerWork{work, nil} {
		slot.Work = w
		if validateNativeSourceSchedulerWork(state, runtime) == nil {
			t.Fatal("accepted changed exploration priority")
		}
	}
}

func TestMatchingExploreAfterSchedulerAdmission(t *testing.T) {
	s, r := nativeSchedulerWorkCapture(t)
	if err := validateNativeSourceSchedulerState(s, r); err != nil {
		t.Fatal(err)
	}
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		for _, g := range slot.Goals {
			if e := g.Evaluation; e != nil && e.Explore != nil {
				actor := e.Callback.Actor
				n := testing.AllocsPerRun(3, func() {
					if err := checkAdmittedMatchGoal(s, actor, r, g, slot.Work); err != nil {
						t.Fatal(err)
					}
				})
				if n != 0 {
					t.Fatalf("already validated exploration allocated %.0f times", n)
				}
				if checkAdmittedMatchGoal(s, "other", r, g, slot.Work) == nil {
					t.Fatal("wrong actor admitted")
				}
				g.Evaluation = nil
				if checkAdmittedMatchGoal(s, actor, r, g, slot.Work) == nil {
					t.Fatal("missing evaluation admitted")
				}
				return
			}
		}
	}
	t.Fatal("no explore decision in capture")
}

func TestNativeSourceSchedulerWorkExploreStrategyGoals(t *testing.T) {
	state, runtime := nativeSourceSettleTargetsFixture(t)
	program, err := runtime.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	scan := nativeExploreStaticPreparation{runtime: runtime, rulesHash: state.Rules.ContentHash, scanProgram: program}
	for _, base := range []string{"STRATEGY_DIPLOMATIC_DEFAULT", "STRATEGY_BARBARIAN", "STRATEGY_DIPLOMATIC_DEFAULT"} {
		key, err := program.NewRetainedStrategy(base)
		if err != nil {
			t.Fatal(err)
		}
		strategy, err := scan.strategy(program, key)
		if err != nil {
			t.Fatal(err)
		}
		goals, err := scan.strategyGoals(strategy)
		if err != nil {
			t.Fatal(err)
		}
		want, err := strategy.Goals()
		if err != nil || !slices.Equal(goals, want) {
			t.Fatalf("%s: prepared goals %+v, exact read %+v (%v)", base, goals, want, err)
		}
	}
	// Keeping the hash but replacing the catalog between scans must fail.
	runtime.NativeController.Catalog = []byte(`{}`)
	if validateNativeSourceSchedulerWork(state, runtime) == nil {
		t.Fatal("reused previously checked program for a changed catalog")
	}
}
