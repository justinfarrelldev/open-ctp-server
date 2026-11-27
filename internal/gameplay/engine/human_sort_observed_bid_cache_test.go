package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func bidInputsFixture(index *int, river *bool) humanSortBidInputs {
	return humanSortBidInputs{
		actor:   "viewer",
		players: []Player{{NativeIndex: index}},
		pin:     RulesPin{Definitions: []byte("original")},
		runtime: &rules.RuntimeRules{Units: []rules.RuntimeUnitDefinition{{Movement: 3}}},
		squads:  []retail.AllocationSquad{{Agents: []retail.AllocationAgent{{Executable: true}}}},
		provenance: &NativeSourceHumanSortProvenance{
			Map:      &NativeParticipantMapAnalysis{Cells: []NativeObservedAnalysisCell{}, Missing: []string{}},
			Strategy: rules.OriginalAIRetainedStrategy{Overlays: []string{}},
			Goals:    []NativeSourceGoal{}, CityIDs: []string{}, Geometry: emptySortGeometry,
			Cells: []nativeHumanSortCell{}, Units: []nativeHumanSortUnit{}, Armies: []nativeHumanSortArmy{},
			Cities: []nativeHumanSortCity{}, Blockers: []nativeHumanSortBlocker{}, Overlays: []nativeHumanSortOverlay{},
			Explored: []nativeHumanSortFog{{River: river}}, Advances: []string{},
		},
	}
}

func TestHumanSortBidInputsOwnMutableDependencies(t *testing.T) {
	index, river := 2, false
	k := bidInputsFixture(&index, &river)
	k.remember([]retail.AllocationBid{{Value: 7}}, nil, nil)
	hit := k.lookup()
	if hit == nil || hit.bids[0].Value != 7 {
		t.Fatal("no exact replay")
	}
	for _, tt := range []struct {
		name   string
		toggle func()
	}{
		{"historical sight", func() { river = !river }},
		{"player index", func() { index ^= 1 }},
		{"runtime movement", func() { k.runtime.Units[0].Movement ^= 1 }},
		{"pin definitions", func() { k.pin.Definitions[0] ^= 1 }},
		{"executable squad", func() { a := &k.squads[0].Agents[0]; a.Executable = !a.Executable }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.toggle()
			defer tt.toggle()
			if k.lookup() != nil {
				t.Fatal("same identity, different inputs reused a bid")
			}
		})
	}
	if k.lookup() != hit {
		t.Fatal("restore did not match the original immutable inputs")
	}
}

func TestBidReplaySharesOnlyVerifiedImmutableRules(t *testing.T) {
	state, _ := nativeSourceYearFixture(t, sourceYearWarningScript)
	r, err := readOnlyRuntimeForState(state)
	if err != nil {
		t.Fatal(err)
	}
	k := bidInputsFixture(nil, nil)
	k.runtime, k.pin = r, state.Rules
	k.remember(nil, nil, nil)
	hit := k.lookup()
	if hit == nil || hit.inputs.runtime != r {
		t.Fatal("verified graph copied into each historical key")
	}
	mutable := rules.CloneRuntimeRules(*r)
	k.runtime = &mutable
	k.remember(nil, nil, nil)
	if hit = k.lookup(); hit == nil || hit.inputs.runtime != r {
		t.Fatal("equal caller graph not interned by value")
	}
	mutable.ContentHash += "wrong"
	if k.lookup() != nil {
		t.Fatal("mutable runtime admitted after write")
	}
	k.remember(nil, nil, nil)
	if hit = k.lookup(); hit == nil || hit.inputs.runtime == k.runtime || hit.inputs.runtime == r {
		t.Fatal("different graph not privately owned")
	}
}

func TestObservedBidReplayAcrossAdjacentSorts(t *testing.T) {
	first := bidInputsFixture(nil, nil)
	first.provenance.Callback.EventSerial = 540
	first.remember(nil, nil, nil)
	second := bidInputsFixture(nil, nil)
	second.provenance.Callback.EventSerial = 1009
	second.remember(nil, nil, nil)
	if first.lookup() == nil || second.lookup() == nil {
		t.Fatal("alternating retained sorts evicted each other")
	}
	first.provenance.Gold++
	if first.lookup() != nil {
		t.Fatal("callback alone admitted edited input")
	}
}

func TestHugeHumanSortBidGeometryDetachesInBulk(t *testing.T) {
	k := bidInputsFixture(nil, nil)
	points := make([]nativeHumanSortPoint, 9800)
	for i := range points {
		points[i] = nativeHumanSortPoint{ID: "tile", X: i % 140, Y: i / 140}
	}
	k.provenance.Geometry = sealSortGeometry(points)
	n := testing.AllocsPerRun(2, func() { k.remember(nil, nil, nil) })
	if k.lookup() == nil {
		t.Fatal("lossless key not retained")
	}
	points[99].X++
	k.provenance.Geometry = sealSortGeometry(points)
	if k.lookup() != nil {
		t.Fatal("borrowed coordinates")
	}
	t.Logf("%.0f allocations", n)
	if n > 2000 {
		t.Fatal("decoded scalar geometry point-by-point")
	}
}

// Use the established-year capture, not a mock policy or generated map.
func TestCapturedHumanSortObservedBidReuse(t *testing.T) {
	path := os.Getenv("CTP_VALIDATION_CAPTURE")
	if path == "" {
		t.Skip("requires established-year state76 capture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s State
	if err = json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	var slot *NativeSourceSchedulerSlot
	for i := range s.NativeSourceTurn.Scheduler.Slots {
		candidate := &s.NativeSourceTurn.Scheduler.Slots[i]
		if candidate.Work != nil && candidate.Work.HumanSort != nil {
			slot = candidate
			break
		}
	}
	if slot == nil {
		t.Fatal("missing retained sort")
	}
	h := slot.Work.HumanSort
	p := h.Provenance
	var cp nativeSourceHumanAllocation
	if err = json.Unmarshal(h.Checkpoint.bytes(), &cp); err != nil {
		t.Fatal(err)
	}
	validate := func(ctx context.Context) error {
		return validateNativeSourceHumanSortProvenance(ctx, s, h.Callback.Actor, p, h.Callback, cp.Input, r)
	}
	if err := validate(context.Background()); err != nil {
		t.Fatal(err)
	}
	key := humanSortBidInputs{actor: h.Callback.Actor, pin: s.Rules, players: s.Players, provenance: p, runtime: r, squads: cp.Input.Squads}
	if key.lookup() == nil {
		t.Fatal("no successful bid replay retained")
	}
	t.Run("reuse slot cursor only during synchronous replay", func(t *testing.T) {
		refs := newNativeSchedulerReferenceValidator(s, h.Callback.Actor, r)
		if _, err := refs.readActorCursor(); err != nil {
			t.Fatal(err)
		}
		run := func(v *nativeSchedulerReferenceValidator) {
			if err := v.humanSortProvenance(context.Background(), p, h.Callback, cp.Input); err != nil {
				t.Fatal(err)
			}
		}
		fresh := testing.AllocsPerRun(4, func() { run(newNativeSchedulerReferenceValidator(s, h.Callback.Actor, r)) })
		warm := testing.AllocsPerRun(4, func() { run(refs) })
		if warm >= fresh {
			t.Fatalf("cursor not reused: %.0f vs %.0f", warm, fresh)
		}
		t.Logf("fresh %.0f prepared %.0f", fresh, warm)
		player, _ := playerByIDValue(s, h.Callback.Actor)
		nation := nationForID(&s, player.NationID)
		before := nation.NativeParticipant
		defer func() { nation.NativeParticipant = before }()
		bad := *before
		bad.Invocation = 0
		nation.NativeParticipant = &bad
		if err := refs.humanSortProvenance(context.TODO(), p, h.Callback, cp.Input); err == nil {
			t.Fatal("cancellable replay reused old cursor")
		}
	})
	t.Run("project only on miss", func(t *testing.T) {
		read, err := key.prepareObservation(context.Background())
		if err != nil || read.cached == nil || read.observation.Tiles != nil || read.visible != nil {
			t.Fatal("rebuilt tile projection on exact hit", err)
		}
		fresh, err := key.prepareObservation(context.TODO())
		if err != nil || fresh.cached != nil || len(fresh.observation.Tiles) != p.Geometry.len() {
			t.Fatal("lost fresh projection", err)
		}
		old := p.Geometry
		points := old.copyPoints()
		points[0] = points[1]
		p.Geometry = sealSortGeometry(points)
		defer func() { p.Geometry = old }()
		if _, err := key.prepareObservation(context.Background()); err == nil {
			t.Fatal("accepted duplicate geometry")
		}
	})
	t.Run("retained contiguous exploration", func(t *testing.T) {
		entry := key.lookup()
		if entry == nil || len(entry.exploration.goals) < 380 {
			t.Fatal("missing verified explore run")
		}
		start := entry.exploration.start
		for i, g := range entry.exploration.goals {
			if p.Goals[start+i].Sequence != g.Sequence || p.Goals[start+i].Evaluation.Explore == nil {
				t.Fatal("changed historical order")
			}
		}
	})
	check := func(t *testing.T) {
		t.Helper()
		warm, cold := validate(context.Background()), validate(context.TODO())
		if cold == nil || warm == nil || cold.Error() != warm.Error() {
			t.Fatalf("warm %v, cold %v", warm, cold)
		}
	}
	t.Run("bid shape", func(t *testing.T) {
		before := cp.Input.Squads[0].Agents
		defer func() { cp.Input.Squads[0].Agents = before }()
		cp.Input.Squads[0].Agents = nil
		check(t)
	})
	t.Run("observed movement", func(t *testing.T) {
		u := p.Units[0].NativeMovement
		before := u.Current
		defer func() { u.Current = before }()
		u.Current = -1
		check(t)
	})
	t.Run("runtime unit policy", func(t *testing.T) {
		for i := range r.Units {
			u := &r.Units[i]
			if u.ID == p.Units[0].TypeID {
				before := u.TacticalClass
				defer func() { u.TacticalClass = before }()
				u.TacticalClass = nil
				check(t)
				return
			}
		}
		t.Fatal("missing unit policy")
	})
	t.Run("original live goals", func(t *testing.T) {
		slot.Goals[0].X++
		defer func() { slot.Goals[0].X-- }()
		check(t)
		if key.lookup() == nil {
			t.Fatal("live goals should be checked independently of the bid key")
		}
	})
	t.Run("live frame generation", func(t *testing.T) {
		save := s.NativeSourceTurn.Generation
		defer func() { s.NativeSourceTurn.Generation = save }()
		s.NativeSourceTurn.Generation = h.Callback.FrameGeneration - 1
		check(t)
	})
	t.Run("claimed projected goal", func(t *testing.T) {
		i := len(cp.Input.Goals) - 1
		cp.Input.Goals[i].Priority++
		defer func() { cp.Input.Goals[i].Priority-- }()
		check(t)
	})
	t.Run("claimed result", func(t *testing.T) {
		cp.Input.Bids[0].Value++
		defer func() { cp.Input.Bids[0].Value-- }()
		check(t)
	})
	t.Run("archived decision order", func(t *testing.T) {
		// With the original-goal join expired, compare replay errors for two invalid goals.
		slot.Work.LastGoalChanges = nil
		var bad []*NativeSourceGoal
		for i := range p.Goals {
			if p.Goals[i].Evaluation.Explore != nil {
				bad = append(bad, &p.Goals[i])
				if len(bad) == 2 {
					break
				}
			}
		}
		if len(bad) != 2 {
			t.Fatal("missing exploration decisions")
		}
		bad[0].Evaluation.RawPriority = new(int64)
		bad[1].Sequence = 0
		check(t)
		if err := validate(context.Background()); err.Error() != "exploration decision masquerades as source knowledge" {
			t.Fatal(err)
		}
	})
}

func TestHumanSortOwnsRepeatedExploreProducerOnce(t *testing.T) {
	k := bidInputsFixture(nil, nil)
	const n = 392
	k.provenance.Goals = make([]NativeSourceGoal, n)
	for i := range k.provenance.Goals {
		k.provenance.Goals[i] = NativeSourceGoal{Sequence: uint64(i + 1), X: i, Evaluation: &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{Priority: int64(i), Strategy: rules.OriginalAIRetainedStrategy{Overlays: []string{"saved"}}}}}
	}
	allocs := testing.AllocsPerRun(2, func() { k.remember(nil, nil, nil) })
	t.Logf("retain %d historical rows: %.0f allocations", n, allocs)
	if k.lookup() == nil {
		t.Fatal("failed exact retention")
	}
	k.provenance.Goals[n-1].Evaluation.Explore.Strategy.Overlays[0] = "live"
	if k.lookup() != nil {
		t.Fatal("shared caller overlay")
	}
	if allocs > 500 {
		t.Fatal("allocated independent producer storage per historical row")
	}
}

func TestHistoricalExploreOwnershipMixedRuns(t *testing.T) {
	k := bidInputsFixture(nil, nil)
	for i, id := range []string{"a", "a", "b", "b", "a", "c", "c"} {
		k.provenance.Goals = append(k.provenance.Goals, NativeSourceGoal{TypeID: id, Sequence: uint64(i + 1), X: i, Y: 2 * i, Evaluation: &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{Priority: int64(-i), Strategy: rules.OriginalAIRetainedStrategy{Overlays: []string{"overlay"}}}}})
	}
	k.provenance.Goals[4].Evaluation = nil
	packed, _ := packHistoricalExploreRows(k.provenance.Goals)
	if len(packed) != 4 {
		t.Fatalf("%d representatives", len(packed))
	}
	k.remember(nil, nil, nil)
	hit := k.lookup()
	if hit == nil || !reflect.DeepEqual(hit.inputs.provenance.Goals, k.provenance.Goals) {
		t.Fatal("lost order or historical row")
	}
	k.provenance.Goals[3].Evaluation.Explore.MapCallback.Actor = "other"
	if k.lookup() != nil {
		t.Fatal("matched changed second producer")
	}
}

func TestSortProvenanceWireBound(t *testing.T) {
	for _, points := range [][]nativeHumanSortPoint{nil, {}, {{ID: "\xff<>&\u2028"}}} {
		g, err := ownSortGeometry(points)
		if err != nil {
			t.Fatal(err)
		}
		p := &NativeSourceHumanSortProvenance{Geometry: g, CityIDs: []string{"<&>"}}
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		rest := *p
		rest.Geometry = emptySortGeometry
		want, err := json.Marshal(&rest)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range []int{-1, 0, 1} {
			got := marshalBoundedSortProvenanceRemainder(p, len(raw)+d)
			if (got != nil) != (d >= 0) || (d >= 0 && !bytes.Equal(got, want)) {
				t.Fatal(len(raw), d)
			}
		}
		p.Goals = []NativeSourceGoal{{SettlementValue: new(float64)}}
		*p.Goals[0].SettlementValue = math.Inf(1)
		if marshalBoundedSortProvenanceRemainder(p, 8<<20) != nil {
			t.Fatal("accepted malformed residual")
		}
	}
}

func BenchmarkPG97SortProvenanceWireBound(b *testing.B) {
	s := capturedBatchState(b)
	if s.Revision != 97 {
		b.Fatal(s.Revision)
	}
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		if slot.Work == nil || slot.Work.HumanSort == nil || slot.Work.HumanSort.Provenance == nil {
			continue
		}
		p := slot.Work.HumanSort.Provenance
		for _, mode := range []string{"cold", "owned"} {
			b.Run(mode, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if mode == "cold" {
						raw, err := json.Marshal(p)
						if err != nil || len(raw) > 8<<20 {
							b.Fatal(err)
						}
					} else if marshalBoundedSortProvenanceRemainder(p, 8<<20) == nil {
						b.Fatal("rejected provenance")
					}
				}
			})
		}
		return
	}
	b.Fatal("missing retained sort")
}
