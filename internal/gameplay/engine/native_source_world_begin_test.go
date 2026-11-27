package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func worldBeginCallbackFixture(t *testing.T) (*nativeSourceResolutionSession, NativeSourceCallbackReference) {
	t.Helper()
	state, r := nativeSourceYearFixture(t, sourceYearWarningScript)
	s, year := nativeSourceYearCallback(t, &state, r, 1)
	if err := s.startNativeSourceYear(year); err != nil {
		t.Fatal(err)
	}
	if err := enterNativeSourceCallback(&state, NativeSourceCallbackEnqueueBegin); err != nil {
		t.Fatal(err)
	}
	if err := s.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventBeginTurn, Actor: "neutral", PlayerRound: 1}); err != nil {
		t.Fatal(err)
	}
	if err := enterNativeSourceCallback(&state, NativeSourceCallbackWorldBegin); err != nil {
		t.Fatal(err)
	}
	ref, err := CurrentNativeSourceCallbackReference(state, "neutral", NativeSourceCallbackWorldBegin)
	if err != nil {
		t.Fatal(err)
	}
	return s, ref
}

func TestWorldBeginOwnedEcologyWriter(t *testing.T) {
	s, ref := worldBeginCallbackFixture(t)
	state := s.state
	// Field copying alone does not sort tiles. The nested canonical trial must.
	state.Tiles = append(state.Tiles, Tile{ID: "a", X: 1, Terrain: "TERRAIN_PLAINS"})
	shared := &Ruin{Profile: VillageRuinProfile, TypeRoll: 3}
	state.Tiles[0].Ruin, state.Tiles[1].Ruin = shared, shared
	state.Tiles = append(state.Tiles, Tile{ID: "spare"})[:2]
	run := func(ctx context.Context, owned bool) (State, float64) {
		var next State
		count := testing.AllocsPerRun(3, func() {
			next = *state
			trial := *s
			trial.state, trial.ctx, trial.ownsEndHandoff = &next, ctx, owned
			trial.sources.actorWriter = new(LockedActorWriter)
			if err := trial.runSourceWorldBegin(ref, 1); err != nil {
				t.Fatal(err)
			}
		})
		return next, count
	}
	custom, cancel := context.WithCancel(context.Background())
	defer cancel()
	cold, c := run(custom, true)
	_, guarded := run(context.Background(), false)
	warm, w := run(context.Background(), true)
	if !sameCodecWorld(cold, warm) || warm.Tiles[0].ID != "a" || state.Tiles[0].ID != "tile" || warm.Pollution.Native.EventTriggerNextRound != -3 || state.Pollution.Native.EventTriggerNextRound != -2 {
		t.Fatal("world begin result or isolation changed")
	}
	if cap(warm.Tiles) != cap(cold.Tiles) || !reflect.DeepEqual(warm.Tiles[len(warm.Tiles):cap(warm.Tiles)], cold.Tiles[len(cold.Tiles):cap(cold.Tiles)]) {
		t.Fatal("world begin published different spare tile storage")
	}
	for _, result := range []State{warm, cold} {
		result.Tiles[0].Ruin.TypeRoll++
		if result.Tiles[1].Ruin.TypeRoll != 3 || shared.TypeRoll != 3 {
			t.Fatal("WorldBegin retained input or sibling ruin alias")
		}
	}
	t.Logf("allocations per WorldBegin: owned %.0f, guarded %.0f, cold %.0f", w, guarded, c)
	if w >= guarded*.95 {
		t.Fatal("closed End handoff still snapshots the caller for a borrowed callback")
	}
	if w >= c*.85 {
		t.Fatal("redundant ecology trial copy")
	}
	s.ownsEndHandoff = true
	s.sources.actorWriter = new(LockedActorWriter)
	// Two simultaneous faults: pre-copy full-world validation must precede
	// the kernel's repeated Begin check, even though the cache itself is valid.
	state.Pollution.Native.BeginActors = append(state.Pollution.Native.BeginActors, "neutral")
	state.Tiles = append(state.Tiles, state.Tiles[0])
	want := ValidateState(*state)
	if want == nil {
		t.Fatal("duplicate tile accepted")
	}
	for _, ctx := range []context.Context{context.Background(), custom} {
		s.ctx = ctx
		if err := s.runSourceWorldBegin(ref, 1); err == nil || err.Error() != want.Error() {
			t.Fatalf("world validation fault order: got %v, want %v", err, want)
		}
	}
	state.NativeSourcePreflight = true
	s.ctx = context.Background()
	if err := s.runSourceWorldBegin(ref, 1); err != ErrNativeSourceFrameUnavailable {
		t.Fatalf("preflight denial: %v", err)
	}
}

func TestWorldBeginNonFixedCodecAndStaleReference(t *testing.T) {
	s, ref := worldBeginCallbackFixture(t)
	s.ownsEndHandoff = true
	s.sources.actorWriter = new(LockedActorWriter)
	s.state.Tiles[0].GoodID = "good-\xff"
	input := s.state.Tiles
	stale := ref
	stale.FrameGeneration++
	if err := s.runSourceWorldBegin(stale, 1); err != ErrNativeSourceFrameUnavailable || s.state.Pollution.Native.EventTriggerNextRound != -2 {
		t.Fatal("accepted stale callback reference", err)
	}
	if err := s.runSourceWorldBegin(ref, 1); err != nil || s.state.Tiles[0].GoodID != "good-\ufffd" || input[0].GoodID != "good-\xff" {
		t.Fatal("WorldBegin UTF-8/atomic copy", err)
	}
}

func TestWorldBeginHandoffBorrowedRebind(t *testing.T) {
	s, ref := worldBeginCallbackFixture(t)
	s.ownsEndHandoff = true
	s.sources.actorWriter = new(LockedActorWriter)
	// The first borrowed poll happens after the guard and the detached field
	// copy. A rebound to Background must not retroactively close this call.
	s.ctx = directorPublicationPoll{context.Background(), func() error {
		s.state.Tiles[0].Pollution = 321
		s.ctx = context.Background()
		return nil
	}}
	if err := s.runSourceWorldBegin(ref, 1); err != ErrNativeSourceFrameUnavailable || s.state.Pollution.Native.EventTriggerNextRound != -2 || s.state.Tiles[0].Pollution != 321 {
		t.Fatal("changed caller accepted after borrowed rebind", err)
	}
}

func TestEndHandoffRunsWorldBegin(t *testing.T) {
	state := nativeSourcePlanningFixture(t, []string{"planner", "peer"}, true, func(r *rules.RuntimeRules) {
		r.PollutionDisabled = false
		r.PollutionTriggers = []rules.RuntimePollutionTriggerDefinition{{ID: "year", TriggerLevels: []int64{1000}, DisasterTypes: []string{"POLLUTION_OZONE_DISASTER"}}}
	})
	runtime := mustNativeBirthRuntime(t, state)
	sources := func() Sources {
		x := fixtureSources()
		x.actorWriter = new(LockedActorWriter)
		return x
	}
	handoff := func(ctx context.Context) State {
		next := state
		if err := runNativeSourceEndHandoff(ctx, &next, "planner", "peer", state.Phase.Turn, runtime, sources()); err != nil {
			t.Fatal(err)
		}
		return next
	}
	warm, cold := handoff(context.Background()), handoff(context.TODO())
	if !sameCodecWorld(warm, cold) || len(warm.Pollution.Native.BeginActors) == 0 || warm.Pollution.Native.BeginActors[len(warm.Pollution.Native.BeginActors)-1] != "peer" {
		t.Fatal("handoff changed")
	}
	// All earlier End callbacks have written their trials when WorldBegin
	// finds that this actor was already visited. No End receipt or queue write
	// may escape the handoff, on either context path.
	state.Pollution.Native.BeginActors = append(state.Pollution.Native.BeginActors, "peer")
	before, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, ctx := range []context.Context{context.Background(), context.TODO()} {
		next := state
		err := runNativeSourceEndHandoff(ctx, &next, "planner", "peer", state.Phase.Turn, runtime, sources())
		if err == nil || err.Error() != "native world pollution begin repeated" {
			t.Fatalf("wrong rejection: %v", err)
		}
		after, err := json.Marshal(next)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("rejected handoff changed world", err)
		}
	}
}

func TestWorldBeginTrialDoesNotReclaimEscapedWriter(t *testing.T) {
	state, r := nativeSourceYearFixture(t, sourceYearWarningScript)
	s, _ := nativeSourceYearCallback(t, &state, r, 1)
	s.ownsEndHandoff = true
	s.sources.actorWriter = new(LockedActorWriter)
	s.sources.disableTileSharing()
	trial, unchanged, err := s.worldBeginTrial()
	if err != nil || unchanged == nil {
		t.Fatal("escaped root lost its guard", err)
	}
	state.Tiles[0].Pollution++
	if trial.state.Tiles[0].Pollution == state.Tiles[0].Pollution || unchanged() != ErrNativeSourceFrameUnavailable {
		t.Fatal("same-pointer map write escaped WorldBegin isolation")
	}
}
