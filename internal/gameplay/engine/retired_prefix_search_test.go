package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"testing"
)

func TestRetiredPrefixSearchAvoidsShorterExactChecks(t *testing.T) {
	var entries, one [32]*retiredFoundingReplay
	prefix := make([]*NativeSourceMatchingPass, 8)
	for i := range prefix {
		prefix[i] = &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte("wire")), Digest: "digest", Completion: &NativeSourceMatchingCompletion{RemovedSquadIDs: []string{"retired"}}}
		if i > 0 {
			p := make([]*NativeSourceMatchingPass, i+1)
			for j := range p {
				p[j] = cloneNativeSourceMatchingPass(prefix[j])
			}
			entries[i] = &retiredFoundingReplay{passes: p}
		}
	}
	one[7] = entries[7]
	var id retail.ScheduleIdentity
	check := func(set [32]*retiredFoundingReplay) float64 {
		return testing.AllocsPerRun(30, func() {
			if longestRetiredPrefix(set, id, prefix, nil, nil) != entries[7] {
				t.Fatal("wrong longest prefix")
			}
		})
	}
	a, b := check(entries), check(one)
	if a > b+1 {
		t.Fatalf("accumulated receipts %.0f allocations, only longest %.0f", a, b)
	}
	entries[7].passes[0].Completion.RemovedSquadIDs[0] = "bad"
	if longestRetiredPrefix(entries, id, prefix, nil, nil) != entries[6] {
		t.Fatal("corrupt long record hid valid shorter prefix")
	}
	entries[6].deaths = []NativeSourceAgentDeath{}
	if longestRetiredPrefix(entries, id, prefix, nil, nil) != entries[5] {
		t.Fatal("aliased nil/empty deaths")
	}
}
