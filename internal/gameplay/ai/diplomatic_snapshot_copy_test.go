package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"math"
	"reflect"
	"testing"
)

// Frozen original full snapshot, including its existing error fallback behavior.
func originalDiplomaticSnapshot(m PersistentDiplomacy) PersistentDiplomaticState {
	raw, _ := json.Marshal(m.state)
	var out PersistentDiplomaticState
	_ = json.Unmarshal(raw, &out)
	return out
}
func diplomaticSnapshotCopyFixture() PersistentDiplomacy {
	state := PersistentDiplomaticState{Version: PersistentDiplomacyVersion, RegardPolicy: ObserverDiplomaticRegardPolicy, PersonalityID: "personality", Participants: []string{"own", "other"}, ResponseCount: 9007199254740993}
	bonus := int64(23)
	state.Source.Default.NoWarTrustBonus = &bonus
	state.Source.Friend.PeaceViolation.Regard = &bonus
	state.Strategy.Composition.Overlays = []string{"overlay"}
	state.InitialStrategy.Composition.Overlays = []string{"initial"}
	for n := 0; n < 16; n++ {
		incursion := int64(n)
		end := n + 1
		state.Peers = append(state.Peers, PersistentDiplomaticPeer{PlayerID: fmt.Sprint("peer-", n), WarInitiator: "own", DiplomacyState: "peace", LastIncursion: &incursion, OwnStop: &DiplomaticPromiseSummary{AdvanceID: "advance", Start: n, End: &end}, LastNegotiations: []DiplomaticNegotiationSummary{{FromPlayerID: "own", ToPlayerID: "other", Term: "peace", Turn: 1}}})
	}
	return PersistentDiplomacy{state: state}
}
func TestDiplomaticSnapshotCopyPreservesInvalidAndCanonicalEdgeSemantics(t *testing.T) {
	for _, change := range []func(*PersistentDiplomaticState){func(s *PersistentDiplomaticState) { s.PersonalityID = "bad-\xff" }, func(s *PersistentDiplomaticState) {
		s.Participants = []string{}
		s.Peers = []PersistentDiplomaticPeer{}
	}, func(s *PersistentDiplomaticState) { s.Source.Default.Decays[0].Positive = math.NaN() }, func(s *PersistentDiplomaticState) { s.Source.Default.Decays[0].Negative = math.Inf(1) }, func(s *PersistentDiplomaticState) {
		s.Strategy.Composition.Overlays = []string{}
		s.InitialStrategy.Composition.Overlays = nil
	}} {
		m := diplomaticSnapshotCopyFixture()
		change(&m.state)
		want, got := originalDiplomaticSnapshot(m), m.Snapshot()
		if !reflect.DeepEqual(got, want) {
			t.Fatal("invalid/UTF8/omission/nil-empty fallback semantics changed")
		}
	}
	// Actual source constructor and retained phase also use the complete copy.
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = engine.AIDiplomaticObservationVersion2
	m, err := NewPersistentDiplomacy(context.Background(), in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	m, err = AdvanceDiplomaticAttributesAndRegard(context.Background(), in, p, m, newDiplomaticAttributesBoundary(in))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m.Snapshot(), originalDiplomaticSnapshot(m)) {
		t.Fatal("actual retained source constructor snapshot changed")
	}
}
func FuzzDiplomaticSnapshotCopyWholeJSON(f *testing.F) {
	raw, _ := json.Marshal(diplomaticSnapshotCopyFixture().state)
	f.Add(raw)
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 65536 {
			return
		}
		var state PersistentDiplomaticState
		_ = json.Unmarshal(raw, &state)
		m := PersistentDiplomacy{state: state}
		if !reflect.DeepEqual(m.Snapshot(), originalDiplomaticSnapshot(m)) {
			t.Fatal("snapshot differs from original whole JSON roundtrip")
		}
	})
}

var diplomaticSnapshotCopySink PersistentDiplomaticState

func BenchmarkDiplomaticSnapshotCopy(b *testing.B) {
	m := diplomaticSnapshotCopyFixture()
	b.Run("original-whole-JSON", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			diplomaticSnapshotCopySink = originalDiplomaticSnapshot(m)
		}
	})
	b.Run("owned-JSON-fields", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			diplomaticSnapshotCopySink = m.Snapshot()
		}
	})
}
func TestDiplomaticSnapshotCopyAvoidsCompleteJSONReparse(t *testing.T) {
	m := diplomaticSnapshotCopyFixture()
	old := testing.AllocsPerRun(64, func() { originalDiplomaticSnapshot(m) })
	actual := testing.AllocsPerRun(64, func() { m.Snapshot() })
	t.Logf("old snapshot %.0f allocations; actual %.0f", old, actual)
	if actual+16 > old {
		t.Fatal("snapshot still reparses entire typed state", actual, old)
	}
}
func TestDiplomaticSnapshotCopyMatchesFullOriginalAndOwnsPeerGraph(t *testing.T) {
	m := diplomaticSnapshotCopyFixture()
	want, got := originalDiplomaticSnapshot(m), m.Snapshot()
	if !reflect.DeepEqual(got, want) {
		t.Fatal("full snapshot codec semantics changed")
	}
	*got.Source.Default.NoWarTrustBonus = 99
	*got.Source.Friend.PeaceViolation.Regard = 98
	got.Strategy.Composition.Overlays[0] = "changed"
	got.Participants[0] = "changed"
	got.Peers[0].PlayerID = "changed"
	*got.Peers[0].LastIncursion = 99
	*got.Peers[0].OwnStop.End = 99
	got.Peers[0].LastNegotiations[0].Term = "changed"
	if !reflect.DeepEqual(m.Snapshot(), want) {
		t.Fatal("snapshot borrowed original graph")
	}
}
