package ai

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// CTPAgent::IsArmyPosFilled counts CELL occupants, not this army's size.
// Hidden foreign occupants cannot be enumerated to make a rally decision.
func TestOwnedRallyCountsCurrentCellOccupantsAndLabelsObservableLowerBound(t *testing.T) {
	p := ownedRouteFixture()
	p.Units[0].ArmyID = ""
	p.Units[1].ArmyID = ""
	p.Units[1].TileID = "t1"
	p.Units[0].MaxMovement = 300
	p.Units[1].Movement = 50
	result, err := ObserveOwnedRally(context.Background(), p, []string{"unit:a", "unit:b"})
	if err != nil || len(result.Agents) != 2 || result.Agents[0].ID != "unit:a" || result.Agents[1].Position.X != 1 || *result.Agents[1].MinimumMovement != 50 || !result.Agents[0].PositionFilled.Known || result.Agents[0].PositionFilled.Value || !result.Agents[0].PositionFilled.Estimated {
		t.Fatalf("current own rally frame=%+v %v", result, err)
	}
	if !result.Assessment.Complete.Known || result.Assessment.Complete.Value || !result.Assessment.Complete.Estimated {
		t.Fatal("two observed partial cells lost estimate-labelled incomplete decision")
	}
	p.Units[0].Movement = 999
	p.Tiles[1].X = 3
	if *result.Agents[0].MinimumMovement != 100 || result.Agents[1].Position.X != 1 {
		t.Fatal("caller mutated prepared own rally fields")
	}
}
func TestOwnedRallyUsesOwnPlusVisibleCellMinimumWithoutForeignPrivateStats(t *testing.T) {
	p := ownedRouteFixture()
	p.Units = p.Units[:1]
	p.Units[0].ArmyID = ""
	for index := 0; index < 11; index++ {
		p.Units = append(p.Units, visibility.UnitProjection{ID: string(rune('c' + index)), OwnerID: "foreign", TypeID: "not-publicly-pinned", TileID: "t0", Health: 1, Movement: 1000000000})
	}
	result, err := ObserveOwnedRally(context.Background(), p, []string{"unit:a"})
	if err != nil || !result.Agents[0].PositionFilled.Known || !result.Agents[0].PositionFilled.Value || result.Agents[0].PositionFilled.Estimated {
		t.Fatal("12 actually observed current occupants did not prove cell fullness")
	}
	for index := 1; index < len(p.Units); index++ {
		p.Units[index].Health = 999
		p.Units[index].Movement = 0
		p.Units[index].CargoCapacity = 999
	}
	other, err := ObserveOwnedRally(context.Background(), p, []string{"unit:a"})
	if err != nil || !reflect.DeepEqual(result, other) {
		t.Fatal("foreign private strength/movement/capacity entered current own rally facts")
	}
	if _, err := ObserveOwnedRally(context.Background(), p, []string{"unit:foreign"}); err == nil {
		t.Fatal("foreign resource admitted as a committed rally actor")
	}
}
func TestOwnedRallyDuplicateVisibleFactsCannotCertifyCellFullness(t *testing.T) {
	p := ownedRouteFixture()
	p.Units = p.Units[:1]
	p.Units[0].ArmyID = ""
	for index := 0; index < 11; index++ {
		p.Units = append(p.Units, visibility.UnitProjection{ID: "same-visible-unit", OwnerID: "foreign", TileID: "t0"})
	}
	if _, err := ObserveOwnedRally(context.Background(), p, []string{"unit:a"}); err == nil {
		t.Fatal("duplicated visible metadata falsely certified 12 real current cell occupants")
	}
}
func TestOwnedRallyKeepsMissingOwnGeometryUnavailableAndRejectsDuplicateCommitments(t *testing.T) {
	p := ownedRouteFixture()
	p.Tiles = nil
	result, err := ObserveOwnedRally(context.Background(), p, []string{"army:stack"})
	if err != nil || result.Agents[0].Position.Known {
		t.Fatal("legacy missing coordinates guessed rally origin")
	}
	if _, err := ObserveOwnedRally(context.Background(), p, []string{"army:stack", "army:stack"}); err == nil {
		t.Fatal("same committed agent counted twice")
	}
}
