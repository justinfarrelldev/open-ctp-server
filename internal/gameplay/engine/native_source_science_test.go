package engine

import (
	"context"
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceScienceRetainsSingleDeferredGrantAndExcess(t *testing.T) {
	for _, tc := range []struct {
		name               string
		level, delta, cost int32
		random             bool
		want               int32
		grant              bool
	}{
		{"below cost", 4, 5, 10, false, 9, false},
		{"at cost", 4, 6, 10, false, 0, true},
		{"excess stays banked for later events", 4, 100, 10, false, 94, true},
		{"wonder clamps below-cost balance", 4, 0, 10, true, 0, true},
		{"zero cost still queues only once", 4, 0, 0, false, 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, grant, err := nativeSourceScienceBalance(tc.level, tc.delta, tc.cost, tc.random)
			if err != nil || got != tc.want || grant != tc.grant {
				t.Fatalf("%+v: balance=%d grant=%v err=%v", tc, got, grant, err)
			}
		})
	}
}

func TestNativeSourceScienceRejectsOverflowAndNegativeInputs(t *testing.T) {
	for _, tc := range [][3]int32{{math.MaxInt32, 1, 1}, {-1, 0, 1}, {0, -1, 1}, {0, 0, -1}} {
		if _, _, err := nativeSourceScienceBalance(tc[0], tc[1], tc[2], false); err == nil {
			t.Fatal("unsafe source science arithmetic admitted", tc)
		}
	}
}

func TestNativeScienceGrantSharesDiscoveryAndPreservesExcess(t *testing.T) {
	r := rules.RuntimeRules{Advances: []rules.RuntimeAdvanceDefinition{{ID: "A", Cost: 10}, {ID: "B", Cost: 20}}}
	n := Nation{ResearchTargetID: "A", ResearchProgress: 7}
	s := State{}
	if err := grantNativeResearchAdvance(&s, &n, &r, "A"); err != nil {
		t.Fatal(err)
	}
	if len(n.Advances) != 1 || n.Advances[0] != "A" || n.ResearchProgress != 7 || n.ResearchTargetID != "B" {
		t.Fatal(n)
	}
	if err := grantNativeResearchAdvance(&s, &n, &r, "A"); err != nil || len(n.Advances) != 1 {
		t.Fatal(n, err)
	}
}

func TestBeginSupportQueuesEarnedGrantBeforeDiscovery(t *testing.T) {
	s, r := nativeSourceTradeCitiesFixture(t, func(r *rules.RuntimeRules) {
		r.NativeEconomy.GoldStatsVersion = rules.NativeGoldStatsVersion
		r.NativeAdvanceKnowledgeVersion = rules.NativeAdvanceKnowledgeVersion
	})
	const actor = tradeActor
	for len(s.Cities) > 0 {
		removeCityByID(&s, s.Cities[0].ID)
	}
	n := nationForID(&s, nationForPlayer(s, actor))
	id := n.ResearchTargetID
	if id == "" {
		id = nextResearchAdvance(*n, *r)
		n.ResearchTargetID = id
	}
	if id == "" {
		t.Fatal("missing research target")
	}
	price, err := nativeSourceSupportPrice(s, actor, r)
	if err != nil {
		t.Fatal(err)
	}
	n.ResearchProgress = int(price) + 2
	if err := beginNativeSourceEvent(&s); err != nil {
		t.Fatal(err)
	}
	session := nativeSourceResolutionSession{state: &s, runtime: r, actor: actor, ctx: context.Background(), processing: true, purpose: nativeParticipantExecute}
	if err := session.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventBeginSupport, Actor: actor}); err != nil {
		t.Fatal(err)
	}
	if err := session.finishCurrentSourceEvent(); err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(&s); err != nil {
		t.Fatal(err)
	}
	if err := session.runSupportEvent(callbackNeedsAdmission); err != nil {
		t.Fatal(err)
	}
	n = nationForID(&s, nationForPlayer(s, actor))
	if n.ResearchProgress != 2 || containsString(n.Advances, id) || len(s.NativeSourceTurn.Events.Queue) != 1 || s.NativeSourceTurn.Events.Queue[0].SubjectID != id {
		t.Fatalf("wrong deferred science state: %v, %v", n.ResearchProgress, s.NativeSourceTurn.Events.Queue)
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	s, err = DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(&s); err != nil {
		t.Fatal(err)
	}
	if err := session.runNativeScienceGrant(); err != nil {
		t.Fatal(err)
	}
	n = nationForID(&s, nationForPlayer(s, actor))
	if !containsString(n.Advances, id) || n.NativeEconomy.SourceSupport.GrantSerial != 0 || len(s.NativeSourceTurn.Events.Queue) != 0 {
		t.Fatal("grant did not complete")
	}
}

func TestSupportWonderRollConsumesOnlySharedStream(t *testing.T) {
	s, r := nativeSourceTradeCitiesFixture(t, nil)
	const id = "WONDER_INNOVATION"
	r.NativeEconomy.Wonders = append(r.NativeEconomy.Wonders, rules.NativeEconomyAsset{ID: id, RawFields: []byte(`[{"key":"OtherCivRandomAdvanceChance","values":["100"]}]`)})
	s.Wonders = append(s.Wonders, Wonder{ID: id, OwnerID: tradeActor})
	before := s.RetailRNG.Calls
	won, err := rollNativeSupportDiscovery(&s, tradeActor, r)
	if err != nil || !won || s.RetailRNG.Calls != before+1 {
		t.Fatal(won, err)
	}
	s.Wonders[len(s.Wonders)-1].Destroyed = true
	won, err = rollNativeSupportDiscovery(&s, tradeActor, r)
	if err != nil || won || s.RetailRNG.Calls != before+1 {
		t.Fatal(won, err)
	}
}

func TestDestroyedHPWonderRefreshesMaximumNotCurrent(t *testing.T) {
	s, r := nativeExactHealthState(t)
	appendNativeHealthUnit(t, &s, "unit", "player-a", s.Tiles[0].ID)
	w := Wonder{ID: "wonder", OwnerID: "player-a", Effects: []Effect{{Kind: EffectIncreaseHP, Value: 4}}}
	s.Wonders = append(s.Wonders, w)
	if err := applyWonderCompletionEffects(&s, w, r); err != nil {
		t.Fatal(err)
	}
	if err := destroyWonderAt(&s, len(s.Wonders)-1, r); err != nil {
		t.Fatal(err)
	}
	if u := s.Units[0]; u.Health != 14 || u.MaxHealth != 10 {
		t.Fatal(u.Health, u.MaxHealth)
	}
}

func TestResearchObsoletesHPWonderWithoutClampingVeteran(t *testing.T) {
	s, r := nativeExactHealthState(t)
	appendNativeHealthUnit(t, &s, "unit", "player-a", s.Tiles[0].ID)
	w := Wonder{ID: "old", OwnerID: "player-a", ObsoletedBy: "ADVANCE_OBSOLETE", Effects: []Effect{{Kind: EffectIncreaseHP, Value: 2}}}
	s.Wonders = []Wonder{w}
	if err := applyWonderCompletionEffects(&s, w, r); err != nil {
		t.Fatal(err)
	}
	r.Advances = []rules.RuntimeAdvanceDefinition{{ID: w.ObsoletedBy, Cost: 7}}
	n := nationForID(&s, nationForPlayer(s, w.OwnerID))
	if err := grantNativeResearchAdvance(&s, n, r, w.ObsoletedBy); err != nil {
		t.Fatal(err)
	}
	if u := s.Units[0]; u.Health != 12 || u.MaxHealth != 10 {
		t.Fatalf("obsolete: HP=%d max=%d", u.Health, u.MaxHealth)
	}
}
