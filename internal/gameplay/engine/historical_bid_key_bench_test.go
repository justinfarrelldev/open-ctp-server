package engine

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Uses the actual archived producer and its detached replay key, not two
// references to one world (which reflect would immediately consider equal).
func BenchmarkCapturedHistoricalBidKey(b *testing.B) {
	s := capturedBatchState(b)
	r, err := runtimeRulesForState(s)
	if err != nil {
		b.Fatal(err)
	}
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		if slot.Work == nil || slot.Work.HumanSort == nil {
			continue
		}
		h := slot.Work.HumanSort
		var cp nativeSourceHumanAllocation
		if err := json.Unmarshal(h.Checkpoint.bytes(), &cp); err != nil {
			b.Fatal(err)
		}
		k := humanSortBidInputs{actor: h.Callback.Actor, pin: s.Rules, players: s.Players, provenance: h.Provenance, runtime: r, squads: cp.Input.Squads}
		k.remember(nil, nil, nil)
		hit := k.lookup()
		if hit == nil {
			b.Fatal("missing exact hit")
		}
		for _, v := range []struct {
			name    string
			matches func() bool
		}{
			{"lookup", func() bool { return k.lookup() == hit }},
			{"runtime", func() bool { return rules.EqualRuntimeRules(k.runtime, hit.inputs.runtime) }},
			{"runtime-oracle", func() bool { return reflect.DeepEqual(k.runtime, hit.inputs.runtime) }},
			{"geometry", func() bool { return reflect.DeepEqual(k.provenance.Geometry, hit.inputs.provenance.Geometry) }},
			{"goals", func() bool { return reflect.DeepEqual(k.provenance.Goals, hit.inputs.provenance.Goals) }},
		} {
			b.Run(v.name, func(b *testing.B) {
				b.ReportAllocs()
				for range b.N {
					if !v.matches() {
						b.Fatal("changed key")
					}
				}
			})
		}
		return
	}
	b.Fatal("missing human sort")
}

func BenchmarkCapturedHistoricalBidOwnership(b *testing.B) {
	s := capturedBatchState(b)
	r, err := runtimeRulesForState(s)
	if err != nil {
		b.Fatal(err)
	}
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		if slot.Work == nil || slot.Work.HumanSort == nil {
			continue
		}
		h := slot.Work.HumanSort
		var cp nativeSourceHumanAllocation
		if err := json.Unmarshal(h.Checkpoint.bytes(), &cp); err != nil {
			b.Fatal(err)
		}
		k := humanSortBidInputs{actor: h.Callback.Actor, pin: s.Rules, players: s.Players, provenance: h.Provenance, runtime: r, squads: cp.Input.Squads}
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			k.remember(nil, nil, nil)
		}
		b.StopTimer()
		if k.lookup() == nil {
			b.Fatal("not retained")
		}
		return
	}
	b.Fatal("missing retained Sort")
}
