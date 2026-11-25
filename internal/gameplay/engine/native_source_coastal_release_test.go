package engine

import "testing"

func TestCoastalReservationExpiresWithoutChangingCargo(t *testing.T) {
	s := State{Units: []Unit{{ID: "settler", OwnerID: "a", TransportID: "ship"}, {ID: "ship", OwnerID: "a", ArmyID: "fleet"}}, Tiles: []Tile{{ID: "shore", X: 1}}}
	g := NativeSourceGoal{TypeID: "GOAL_SETTLE_LAND", Sequence: 2, X: 1}
	m := NativeSourceCoastalMission{Passenger: "settler", Ship: "ship", Destination: "shore"}
	if !coastalAssignmentLive(s, "a", m, []NativeSourceGoal{g}, nativeSourceGoalAllocationID(g), "fleet") {
		t.Fatal("dropped active mission")
	}
	if coastalAssignmentLive(s, "a", m, nil, nativeSourceGoalAllocationID(g), "fleet") || s.Units[0].TransportID != "ship" {
		t.Fatal("retained a removed goal or changed physical cargo")
	}
}
