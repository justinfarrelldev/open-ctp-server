package engine

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"sync/atomic"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Established turns alternate the previous and current Sort during replay.
// Contending games can evict either immutable result; a miss is always safe.
var recentHumanSortBids atomic.Pointer[[2]*humanSortObservedBids]

type humanSortObservedBids struct {
	exploration historicalExploreProjection
	inputs      humanSortBidInputs
	bids        []retail.AllocationBid
	strengths   []retail.AllocationStrength
}

// routeObservation reads only the Rules pin and Players from the live world.
// The remaining bid arguments (including goal policy, strategy, and visible
// cells) are deterministic projections of these exact, ordered input values.
// Content hashes alone do not bind a mutable Go runtime or historical map.
type humanSortBidInputs struct {
	actor      string
	pin        RulesPin
	players    []Player
	provenance *NativeSourceHumanSortProvenance
	runtime    *rules.RuntimeRules
	squads     []retail.AllocationSquad
}

type historicalBidRead struct {
	cached      *humanSortObservedBids
	observation State
	visible     map[string]bool
}

// The live fields used to project this historical map are part of the exact
// key. A successful replay already validated the projection; never build it
// speculatively on a hit or retain the mutable projected world.
func (k humanSortBidInputs) prepareObservation(ctx context.Context) (historicalBidRead, error) {
	if ctx == context.Background() {
		if e := k.lookup(); e != nil {
			return historicalBidRead{cached: e}, nil
		}
	}
	observation, visible, err := k.provenance.routeObservation(State{Rules: k.pin, Players: k.players}, k.actor)
	return historicalBidRead{observation: observation, visible: visible}, err
}

func (k humanSortBidInputs) lookup() *humanSortObservedBids {
	if entries := recentHumanSortBids.Load(); entries != nil {
		for _, e := range entries {
			if e != nil && e.inputs.provenance.Callback == k.provenance.Callback && e.inputs.equal(k) {
				return e
			}
		}
	}
	return nil
}

// Rule graphs are large and closed; the generated comparison follows every
// field without reflect's per-map allocations. Leave new key fields inside
// the residual comparison rather than maintaining a second field list.
func (k humanSortBidInputs) equal(other humanSortBidInputs) bool {
	if !rules.EqualRuntimeRules(k.runtime, other.runtime) {
		return false
	}
	k.runtime, other.runtime = nil, nil
	a, b := *k.provenance, *other.provenance
	if !a.Geometry.equal(b.Geometry) || !equalHistoricalGoals(a.Goals, b.Goals) {
		return false
	}
	a.Geometry, b.Geometry, a.Goals, b.Goals = frozenSortGeometry{}, frozenSortGeometry{}, nil, nil
	k.provenance, other.provenance = &a, &b
	return reflect.DeepEqual(k, other)
}

type historicalExploreProjection struct {
	start int
	goals []retail.AllocationGoal
}

// Extract the longest consecutive Explore run from a successful full replay.
// Match the projected rows by sequence: unranked rows consume no allocation
// index. Never retain supplied checkpoint goals in lieu of computed output.
func projectedExploreRun(rows []NativeSourceGoal, output []retail.AllocationGoal) historicalExploreProjection {
	start, length, run := 0, 0, 0
	for i := range rows {
		if rows[i].Evaluation == nil || rows[i].Evaluation.Explore == nil {
			run = 0
			continue
		}
		run++
		if run > length {
			start, length = i+1-run, run
		}
	}
	if length >= 2 {
		for i := range output {
			if output[i].Sequence != rows[start].Sequence {
				continue
			}
			if len(output)-i < length {
				break
			}
			span := output[i : i+length]
			for j := range span {
				if span[j].Sequence != rows[start+j].Sequence {
					return historicalExploreProjection{}
				}
			}
			return historicalExploreProjection{start, slices.Clone(span)}
		}
	}
	return historicalExploreProjection{}
}

// Only geometry has sealed compact bytes. Everything else, including mutable
// historical goals and their nested observations, is measured from this call.
func marshalBoundedSortProvenanceRemainder(p *NativeSourceHumanSortProvenance, limit int) []byte {
	limit = p.Geometry.data.remainingWireLimit(limit)
	if limit < 0 {
		return nil
	}
	rest := *p
	rest.Geometry = emptySortGeometry
	raw, err := json.Marshal(&rest)
	if err != nil || len(raw) > limit {
		return nil
	}
	return raw
}

func (k humanSortBidInputs) remember(bids []retail.AllocationBid, strengths []retail.AllocationStrength, goals []retail.AllocationGoal) {
	// Provenance includes nested historical sight pointers. The writer's
	// normalization clone is neither an exact copy nor an ownership oracle.
	// Admit a detached codec copy only when it is lossless for this Go value.
	raw := marshalBoundedSortProvenanceRemainder(k.provenance, 8<<20)
	if raw == nil {
		return
	}
	// Geometry contains only public scalar coordinates and immutable strings.
	// Keep the size bound above on the full key, but don't parse each point
	// through its strict external-input decoder to own this in-memory value.
	packed, indices := packHistoricalExploreRows(k.provenance.Goals)
	if indices != nil {
		rest := *k.provenance
		rest.Geometry, rest.Goals = emptySortGeometry, packed
		var err error
		raw, err = json.Marshal(&rest)
		if err != nil {
			return
		}
	}
	var p NativeSourceHumanSortProvenance
	if json.Unmarshal(raw, &p) != nil {
		return
	}
	p.Geometry = k.provenance.Geometry
	p.Goals = unpackHistoricalExploreRows(p.Goals, k.provenance.Goals, indices)
	a, b := p, *k.provenance
	if !equalHistoricalGoals(a.Goals, b.Goals) {
		return
	}
	a.Goals, b.Goals = nil, nil
	if !reflect.DeepEqual(&a, &b) {
		return
	}
	k.provenance = &p
	k.pin.Definitions = slices.Clone(k.pin.Definitions)
	k.players = slices.Clone(k.players)
	for i := range k.players {
		v := &k.players[i]
		v.NativeIndex = copyMapValue(v.NativeIndex)
		v.ColorIndex = copyMapValue(v.ColorIndex)
	}
	// Prefer the engine-owned graph, but compare the entire runtime. Callers
	// may supply modified rules under an unchanged pin. The pin itself is
	// independently copied and compared above; interning is not admission.
	if entry := recentValidationRules.Load(); entry != nil && rules.EqualRuntimeRules(entry.graph, k.runtime) {
		k.runtime = entry.graph
	} else {
		runtime := rules.CloneRuntimeRules(*k.runtime)
		k.runtime = &runtime
	}
	k.squads = slices.Clone(k.squads)
	for i := range k.squads {
		k.squads[i].Agents = slices.Clone(k.squads[i].Agents)
	}
	// Both result slices were computed locally; callers only compare their contents.
	entries := [2]*humanSortObservedBids{{inputs: k, bids: bids, strengths: strengths, exploration: projectedExploreRun(p.Goals, goals)}, nil}
	if old := recentHumanSortBids.Load(); old != nil {
		entries[1] = old[0]
	}
	recentHumanSortBids.Store(&entries)
}
