package visibility

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/events"
)

// Canonical bytes already fetched: repeat viewer projection CPU only, not SSE
// authorization, SQL/TOAST/network, changed-revision or whole-AI-turn latency.
func BenchmarkSnapshotMemo9800(b *testing.B) {
	state, err := Update(requestWorkCanonicalWorld(b))
	if err != nil {
		b.Fatal(err)
	}
	raw, err := engine.CanonicalStateJSON(state)
	if err != nil {
		b.Fatal(err)
	}
	p := NewProjector("a")
	viewer := events.Viewer{GameID: 9, PlayerID: 1}
	b.Run("uncached_projection", func(b *testing.B) {
		if _, err := p.projectSnapshotUncached(viewer, raw); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			if _, err := p.projectSnapshotUncached(viewer, raw); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("exact_admitted_memo", func(b *testing.B) {
		memo := newSnapshotMemo(4, 8<<20)
		if _, err := p.projectSnapshotWithMemo(viewer, raw, memo); err != nil {
			b.Fatal(err)
		}
		if len(memo.entries) != 1 {
			b.Fatal("fixture not cached")
		}
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			if _, err := p.projectSnapshotWithMemo(viewer, raw, memo); err != nil {
				b.Fatal(err)
			}
		}
	})
}
