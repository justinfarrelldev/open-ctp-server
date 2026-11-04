package visibility

import (
	"bytes"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/events"
)

func TestSnapshotMemoReusesOnlyExactAdmittedViewerBytesAndOwnsOutputs(t *testing.T) {
	state, err := Update(fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	memo := newSnapshotMemo(4, 8<<20)
	p := NewProjector("a")
	viewer := events.Viewer{GameID: 9, PlayerID: 1, AccountID: 4}
	want, err := p.projectSnapshotUncached(viewer, raw)
	if err != nil {
		t.Fatal(err)
	}
	first, err := p.projectSnapshotWithMemo(viewer, raw, memo)
	if err != nil || !bytes.Equal(first, want) {
		t.Fatal("admitted projection changed", err)
	}
	first[0] = '!'
	second, err := p.projectSnapshotWithMemo(viewer, raw, memo)
	if err != nil || !bytes.Equal(second, want) {
		t.Fatal("caller modified memo output", err)
	}
	allocations := testing.AllocsPerRun(5, func() {
		if _, err := p.projectSnapshotWithMemo(viewer, raw, memo); err != nil {
			t.Fatal(err)
		}
	})
	if allocations > 2 {
		t.Fatal("unchanged snapshot was decoded/projected again", allocations)
	}
	original := append([]byte(nil), raw...)
	raw[0] = '['
	if _, err := p.projectSnapshotWithMemo(viewer, raw, memo); err == nil {
		t.Fatal("changed malformed input reused an admitted revision")
	}
	got, err := p.projectSnapshotWithMemo(viewer, original, memo)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("input buffer mutation changed cached authority", err)
	}
	// The same revision/identity with changed actual bytes must use new admission.
	state.Cities[0].Name = "new own name"
	changed, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	got, err = p.projectSnapshotWithMemo(viewer, changed, memo)
	fresh, refErr := p.projectSnapshotUncached(viewer, changed)
	if err != nil || refErr != nil || !bytes.Equal(got, fresh) || bytes.Equal(got, want) {
		t.Fatal("same-revision changed world reused stale DTO", err, refErr)
	}
}
func TestSnapshotMemoKeysFullViewerAndOverrideWithoutSharingPrivateState(t *testing.T) {
	state, err := Update(fixtureState())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	memo := newSnapshotMemo(8, 8<<20)
	for _, v := range []events.Viewer{{GameID: 9, PlayerID: 1}, {GameID: 10, PlayerID: 1}, {GameID: 9, PlayerID: 2}, {GameID: 9, PlayerID: 1, AccountID: 4}} {
		for _, actor := range []string{"a", "b"} {
			p := NewProjector(actor)
			got, err := p.projectSnapshotWithMemo(v, raw, memo)
			want, refErr := p.projectSnapshotUncached(v, raw)
			if err != nil || refErr != nil || !bytes.Equal(got, want) {
				t.Fatal("cross-viewer/override memo", v, actor, err, refErr)
			}
		}
	}
	if len(memo.entries) != 8 {
		t.Fatal("viewer/account/game/override scopes were collapsed", len(memo.entries))
	}
}
