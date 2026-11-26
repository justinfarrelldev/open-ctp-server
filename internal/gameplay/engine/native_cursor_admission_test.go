package engine

import "testing"

func BenchmarkNativeCursorAndTerrainAdmissions(b *testing.B) {
	state, r := nativeSchedulerWorkCapture(b)
	actor := "account-8"
	nation := nationForID(&state, nationForPlayer(state, actor))
	if nation == nil || nation.NativeParticipant == nil || nation.NativeParticipant.MapAnalysis == nil || nation.NativeEconomy == nil || nation.NativeEconomy.TerrainWork == nil {
		b.Fatal("capture lacks populated cursor and terrain work")
	}
	b.Run("cursor", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := nativeParticipantCursorFor(state, actor, r); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("terrain", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if err := validateNativeTerrainWork(state, *nation); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func TestNativeCursorAdmissionRejectsChangedCatalog(t *testing.T) {
	s := nativeProgressFixture(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	if cursor, err := nativeParticipantCursorFor(s, "robot", r); err != nil || cursor == nil {
		t.Fatalf("cursor unavailable: %v", err)
	}
	r.NativeController.Catalog[len(r.NativeController.Catalog)/2] ^= 1
	if _, err := nativeParticipantCursorFor(s, "robot", r); err == nil {
		t.Fatal("accepted changed catalog on next cursor admission")
	}
	if cursor, err := OwnNativeParticipantCursor(s, "robot"); err != nil || cursor == nil {
		t.Fatalf("mutable admission poisoned state pin: %v", err)
	}
}

func TestNativeCursorAndTerrainAdmissionsFreshPins(t *testing.T) {
	s, r := nativeSchedulerWorkCapture(t)
	actor := "account-8"
	n := nationForID(&s, nationForPlayer(s, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.TerrainWork == nil || n.NativeParticipant == nil || n.NativeParticipant.MapAnalysis == nil {
		t.Fatal("missing captured terrain work")
	}
	if _, err := nativeParticipantCursorFor(s, actor, r); err != nil {
		t.Fatal(err)
	}
	boundHash := n.NativeParticipant.MapAnalysis.Callback.ProgramHash
	n.NativeParticipant.MapAnalysis.Callback.ProgramHash = s.Rules.ContentHash
	if _, err := nativeParticipantCursorFor(s, actor, r); err == nil {
		t.Fatal("accepted rebound map history under valid catalog")
	}
	n.NativeParticipant.MapAnalysis.Callback.ProgramHash = boundHash
	if _, err := nativeParticipantCursorFor(s, actor, r); err != nil {
		t.Fatal(err)
	}
	alloc := testing.AllocsPerRun(3, func() {
		if err := validateNativeTerrainWork(s, *n); err != nil {
			t.Fatal(err)
		}
	})
	if alloc > 2 {
		t.Errorf("terrain selector cloned runtime: %.0f allocations", alloc)
	}
	s.Rules.Definitions[len(s.Rules.Definitions)/2] ^= 1
	if err := validateNativeTerrainWork(s, *n); err == nil {
		t.Fatal("accepted changed definitions under original pin")
	}
}
