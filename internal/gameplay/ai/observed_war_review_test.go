package ai

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func observedWarDate(value int) *int { return &value }
func TestObservedFirstWarUnknownLegacyOldWarSuppressionAndBinding(t *testing.T) {
	ctx := context.Background()
	in, _ := governorLedgerDraft(t)
	legacy, err := ObserveGovernorFirstWarFromProjection(ctx, in)
	if err != nil || legacy.FirstTurn.Known {
		t.Fatal("legacy no war timing became known from current regard", err)
	}
	in.Projection.Rules.WarHistoryVersion = rules.OriginalWarHistoryVersion
	in.Projection.Diplomacy = &visibility.DiplomacyProjection{OwnWars: &visibility.OwnWarProjection{Version: rules.OriginalWarHistoryVersion, Complete: true, Wars: []visibility.OwnWarClockProjection{{TargetPlayerID: "enemy", StartedTurn: observedWarDate(in.Projection.Turn - 1)}}}}
	boundary, err := ObserveGovernorFirstWarFromProjection(ctx, in)
	if err != nil || !boundary.FirstTurn.Known || !boundary.FirstTurn.Value {
		t.Fatal("known actual source round-start1 not first war", err)
	}
	*in.Projection.Diplomacy.OwnWars.Wars[0].StartedTurn = 0
	if *boundary.Projected.Wars[0].StartedTurn == 0 {
		t.Fatal("observed boundary aliased projected date")
	}
	for _, kind := range []string{"unknown-date", "old-and-fresh", "partial", "future", "self", "duplicate"} {
		t.Run(kind, func(t *testing.T) {
			raw, _ := json.Marshal(boundary.Projected)
			var wars visibility.OwnWarProjection
			if err := json.Unmarshal(raw, &wars); err != nil {
				t.Fatal(err)
			}
			view := in
			view.Projection.Diplomacy = &visibility.DiplomacyProjection{OwnWars: &wars}
			switch kind {
			case "unknown-date":
				wars.Wars[0].StartedTurn = nil
			case "old-and-fresh":
				wars.Wars = append(wars.Wars, visibility.OwnWarClockProjection{TargetPlayerID: "other", StartedTurn: observedWarDate(view.Projection.Turn - 2)})
			case "partial":
				wars.Complete = false
			case "future":
				wars.Wars[0].StartedTurn = observedWarDate(view.Projection.Turn + 1)
			case "self":
				wars.Wars[0].TargetPlayerID = view.Projection.ViewerPlayerID
			case "duplicate":
				wars.Wars = append(wars.Wars, wars.Wars[0])
			}
			got, err := ObserveGovernorFirstWarFromProjection(ctx, view)
			if kind == "future" || kind == "self" || kind == "duplicate" {
				if err == nil {
					t.Fatal("invalid own current timing projection accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if kind == "old-and-fresh" {
				if !got.FirstTurn.Known || got.FirstTurn.Value {
					t.Fatal("older current own war failed native suppression")
				}
			} else if got.FirstTurn.Known {
				t.Fatal("unknown/partial clock became native destructive permission")
			}
		})
	}
}
