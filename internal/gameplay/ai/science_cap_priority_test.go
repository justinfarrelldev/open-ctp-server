package ai

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// Ordinary one-action workers must not spend every turn submitting a science
// target which the authoritative government clamp has already achieved.
func TestScienceGovernmentCapDoesNotStarveOrdinaryProduction(t *testing.T) {
	for _, cap := range []int{0, 50} {
		for _, atCap := range []bool{false, true} {
			if cap == 0 && !atCap {
				continue
			}
			t.Run(fmt.Sprintf("cap=%d/achieved=%t", cap, atCap), func(t *testing.T) {
				p := idleProductionProjection()
				current := 0
				if atCap {
					current = cap
				}
				p.Diplomacy = &visibility.DiplomacyProjection{SciencePercent: &current, FiscalRates: &engine.OwnFiscalRatesProjection{Version: engine.OwnFiscalRatesVersion, MaxSciencePercent: &cap, SciencePercent: &current}}
				p.Rules.AI = &rules.RuntimeAI{Strategies: []rules.RuntimeAIStrategy{{SciencePercent: 60}}}
				// Match real offers: the current numeric rate is omitted, but higher
				// requested rates can still be legal commands which clamp to that rate.
				for _, percent := range []int{0, 50, 60, 100} {
					if percent == current {
						continue
					}
					raw, _ := json.Marshal(map[string]int{"science_percent": percent})
					p.LegalActions = append(p.LegalActions, visibility.ActionProjection{Command: engine.CommandSetScienceRate, EntityID: "ai", Payload: raw})
				}
				raw, _ := json.Marshal(p)
				candidates, err := Plan(raw, "ai")
				if err != nil {
					t.Fatal(err)
				}
				if atCap {
					if candidates[0].Type != engine.CommandQueueProduction {
						t.Fatalf("achieved cap starved production: %+v", candidates)
					}
				} else {
					var payload struct {
						SciencePercent int `json:"science_percent"`
					}
					if err := json.Unmarshal(candidates[0].Payload, &payload); err != nil {
						t.Fatal(err)
					}
					if candidates[0].Type != engine.CommandSetScienceRate || payload.SciencePercent != cap {
						t.Fatalf("did not choose actual cap: %+v", candidates[0])
					}
				}
			})
		}
	}
}

func TestProjectedScienceTargetPreservesUnknownAndLowerStrategy(t *testing.T) {
	for _, tc := range []struct {
		name     string
		strategy int
		cap      *int
		want     int
	}{
		{"unknown", 60, nil, 60},
		{"unknown-default", 0, nil, 100},
		{"invalid-negative", 60, scienceCapPointer(-1), 60},
		{"invalid-wide", 60, scienceCapPointer(101), 60},
		{"strategy-below-cap", 40, scienceCapPointer(50), 40},
		{"default-capped", 0, scienceCapPointer(50), 50},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := idleProductionProjection()
			p.Rules.AI = &rules.RuntimeAI{Strategies: []rules.RuntimeAIStrategy{{SciencePercent: tc.strategy}}}
			p.Diplomacy = &visibility.DiplomacyProjection{FiscalRates: &engine.OwnFiscalRatesProjection{MaxSciencePercent: tc.cap}}
			if got := projectedAISciencePercent(p); got != tc.want {
				t.Fatalf("target=%d, want %d", got, tc.want)
			}
		})
	}
}

func scienceCapPointer(value int) *int { return &value }
