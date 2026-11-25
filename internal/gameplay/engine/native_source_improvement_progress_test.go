package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestSourceImprovementCompletesAtItsRetainedTail(t *testing.T) {
	s, r := nativeSourceTradeCitiesFixture(t, func(r *rules.RuntimeRules) {
		r.NativeTerrainWorkVersion = rules.NativeTerrainWorkVersion
		for i := range r.TerrainImprovements {
			if d := &r.TerrainImprovements[i]; d.ID == "ROAD" {
				d.PublicWorksCost, d.BuildTurns = 1, 1
			}
		}
		for i := range r.NativePublicWorks.Records {
			record := &r.NativePublicWorks.Records[i]
			if record.ID == "ROAD" {
				record.Default.Cost = 1
				record.Default.Turns = 1
			}
		}
	})
	actor := "source-owner"
	ctx := context.Background()
	n := nationForID(&s, "nation-"+actor)
	n.PublicWorks = 2
	if _, _, err := buildTerrainImprovement(&s, actor, BuildImprovementPayload{TileID: "t0", ImprovementID: "ROAD"}, r); err != nil {
		t.Fatal(err)
	}
	if n.PublicWorks != 1 || len(s.Overlays) != 1 || s.Overlays[0].Remaining != 1 {
		t.Fatal("ordinary body did not queue and fund the road")
	}
	session := nativeSourceResolutionSession{state: &s, runtime: r, actor: actor, ctx: ctx, processing: true, purpose: nativeParticipantExecute}
	if err := beginNativeSourceEvent(&s); err != nil {
		t.Fatal(err)
	}
	if err := session.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventBeginImprovements, Actor: actor}); err != nil {
		t.Fatal(err)
	}
	if err := session.finishCurrentSourceEvent(); err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(&s); err != nil {
		t.Fatal(err)
	}
	if err := session.runNativeSourceImprovements(); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []NativeSourceEventKind{NativeSourceEventImprovementAddTurn, NativeSourceEventImprovementComplete} {
		if len(s.NativeSourceTurn.Events.Queue) != 1 || s.NativeSourceTurn.Events.Queue[0].Kind != kind || !s.Overlays[0].NativeWork.Pending {
			t.Fatalf("lost pending work or %s before its actual tail", kind)
		}
		if kind == NativeSourceEventImprovementComplete {
			raw, err := CanonicalStateJSON(s)
			if err != nil {
				t.Fatal(err)
			}
			s, err = DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := beginNativeSourceEvent(&s); err != nil {
			t.Fatal(err)
		}
		if err := session.runNativeSourceImprovementProgress(); err != nil {
			t.Fatal(err)
		}
	}
	if s.Overlays[0].NativeWork.Pending || s.Overlays[0].Remaining != 0 || len(s.NativeSourceTurn.Events.Queue) != 0 {
		t.Fatal("completion did not retire actual pending work")
	}
	cost, known := terrainCost(s, r, "t0")
	if !known || cost != 25 {
		t.Fatalf("road did not update canonical movement: %d/%v", cost, known)
	}
}

func TestSourceImprovementStartUsesPaidPrefixAndDoesNotRecharge(t *testing.T) {
	work := []TileOverlay{
		{Remaining: 2, NativeWork: &NativeTerrainWorkState{Pending: true, Started: true, MaterialCost: 6}},
		{Remaining: 2, NativeWork: &NativeTerrainWorkState{Pending: true, MaterialCost: 3}},
		{Remaining: 3, NativeWork: &NativeTerrainWorkState{Pending: true, MaterialCost: 4}},
		{Remaining: 1, NativeWork: &NativeTerrainWorkState{Pending: true, MaterialCost: 1}},
	}
	nation := Nation{PublicWorks: 5}
	startNativeSourceImprovements(&nation, []*TileOverlay{&work[0], &work[1], &work[2], &work[3]})
	if nation.PublicWorks != 2 || !work[0].NativeWork.Started || !work[1].NativeWork.Started || work[2].NativeWork.Started || work[3].NativeWork.Started {
		t.Fatalf("improvement pool skipped the first unaffordable project or recharged a started one: %+v", nation)
	}
}
