package retail

import (
	"context"
	"math"
	"testing"
)

func nativeWarDuration(value int64) *int64 { return &value }

// Diplomat::FirstTurnOfWar: ANY duration>1 suppresses the first-war branch,
// including when another war has just started. Slot0, self and absent players
// are excluded. Missing clocks/roster never mean no older wars.
func TestFirstTurnOfWarNativeAllCurrentWarsAndExplicitUnknowns(t *testing.T) {
	ctx := context.Background()
	exists := GoalDecision{Value: true, Known: true}
	for _, tc := range []struct {
		name         string
		complete     bool
		clocks       []FirstWarClock
		value, known bool
	}{
		{"none", true, nil, false, true}, {"fresh", true, []FirstWarClock{{PartnerOrdinal: 1, Exists: exists, Duration: nativeWarDuration(1)}}, true, true}, {"older-suppresses-fresh", true, []FirstWarClock{{PartnerOrdinal: 1, Exists: exists, Duration: nativeWarDuration(1)}, {PartnerOrdinal: 3, Exists: exists, Duration: nativeWarDuration(2)}}, false, true}, {"unknown-old-war", true, []FirstWarClock{{PartnerOrdinal: 1, Exists: exists, Duration: nativeWarDuration(1)}, {PartnerOrdinal: 3, Exists: exists}}, false, false}, {"older-independently-false", false, []FirstWarClock{{PartnerOrdinal: 1, Exists: exists, Duration: nativeWarDuration(math.MaxInt64)}, {PartnerOrdinal: 3}}, false, true}, {"barbarian-self-excluded", true, []FirstWarClock{{PartnerOrdinal: 0, Exists: exists, Duration: nativeWarDuration(5)}, {PartnerOrdinal: 1, Exists: exists, Duration: nativeWarDuration(1)}, {PartnerOrdinal: 2, Exists: exists, Duration: nativeWarDuration(6)}}, true, true}, {"explicit-no-war", true, []FirstWarClock{{PartnerOrdinal: 1, Exists: exists, Duration: nativeWarDuration(-1)}}, false, true}, {"absent-player", true, []FirstWarClock{{PartnerOrdinal: 1, Exists: GoalDecision{Known: true}}}, false, true}, {"partial-roster", false, nil, false, false}} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := AssessFirstTurnOfWar(ctx, FirstWarFacts{SelfOrdinal: 2, Complete: tc.complete, Clocks: tc.clocks})
			if err != nil || got.Value != tc.value || got.Known != tc.known {
				t.Fatalf("source first-war=%+v/%v want %t/%t", got, err, tc.value, tc.known)
			}
		})
	}
}
func TestFirstTurnOfWarRejectsMalformedClocksAndCancellation(t *testing.T) {
	for _, facts := range []FirstWarFacts{{SelfOrdinal: -1}, {SelfOrdinal: 2, Clocks: []FirstWarClock{{PartnerOrdinal: 1, Exists: GoalDecision{Value: true}}}}, {SelfOrdinal: 2, Clocks: []FirstWarClock{{PartnerOrdinal: 1, Exists: GoalDecision{Value: true, Known: true}, Duration: nativeWarDuration(-2)}}}, {SelfOrdinal: 2, Clocks: []FirstWarClock{{PartnerOrdinal: 1}, {PartnerOrdinal: 1}}}} {
		if _, err := AssessFirstTurnOfWar(context.Background(), facts); err == nil {
			t.Fatal("invalid native first-war frame accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AssessFirstTurnOfWar(ctx, FirstWarFacts{}); err == nil {
		t.Fatal("cancelled first-war frame accepted")
	}
}
