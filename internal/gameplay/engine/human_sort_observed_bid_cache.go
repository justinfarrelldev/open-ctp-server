package engine

import (
	"encoding/json"
	"reflect"
	"slices"
	"sync/atomic"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// One immutable entry, not a scheduler receipt. Contending games can only
// evict a result. No locks span live validation or the cold bid computation.
var lastHumanSortBids atomic.Pointer[humanSortObservedBids]

type humanSortObservedBids struct {
	inputs    humanSortBidInputs
	bids      []retail.AllocationBid
	strengths []retail.AllocationStrength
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

func (k humanSortBidInputs) lookup() *humanSortObservedBids {
	e := lastHumanSortBids.Load()
	if e != nil && e.inputs.provenance.Callback == k.provenance.Callback && reflect.DeepEqual(e.inputs, k) {
		return e
	}
	return nil
}

func (k humanSortBidInputs) remember(bids []retail.AllocationBid, strengths []retail.AllocationStrength) {
	// Provenance includes nested historical sight pointers. The writer's
	// normalization clone is neither an exact copy nor an ownership oracle.
	// Admit a detached codec copy only when it is lossless for this Go value.
	raw, err := json.Marshal(k.provenance)
	if err != nil || len(raw) > 8<<20 {
		return
	}
	var p NativeSourceHumanSortProvenance
	if json.Unmarshal(raw, &p) != nil || !reflect.DeepEqual(&p, k.provenance) {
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
	runtime := rules.CloneRuntimeRules(*k.runtime)
	k.runtime = &runtime
	k.squads = slices.Clone(k.squads)
	for i := range k.squads {
		k.squads[i].Agents = slices.Clone(k.squads[i].Agents)
	}
	// Both result slices were computed locally; callers only compare their contents.
	lastHumanSortBids.Store(&humanSortObservedBids{inputs: k, bids: bids, strengths: strengths})
}
