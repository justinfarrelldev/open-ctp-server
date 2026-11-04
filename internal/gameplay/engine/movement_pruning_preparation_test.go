package engine

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"testing"
)

// Structural work-budget regression: the old call repeats full player/unit/army
// scans for every order. Timing is measured separately, never asserted in tests.
func TestMovementPruningPreparesRepeatedEntityLookups(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "retained_movement.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "pruneMovementOrders" {
			continue
		}
		found = true
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			id, ok := call.Fun.(*ast.Ident)
			if ok && id.Name == "movementOrderValid" {
				t.Error("per-order prune still invokes unprepared full entity scans")
			}
			return true
		})
	}
	if !found {
		t.Fatal("pruning function not audited")
	}
}

// Frozen pre-optimization loop, including FIRST-ID lookup and notification order.
func frozenPruneMovementOrders(state *State) {
	kept := state.MovementOrders[:0]
	for _, order := range state.MovementOrders {
		if frozenMovementOrderValid(*state, order) {
			kept = append(kept, order)
		} else {
			movementOrderNotice(state, order, "stopped")
		}
	}
	state.MovementOrders = kept
}
func frozenMovementOrderValid(state State, order MovementOrder) bool {
	player, ok := playerByIDValue(state, order.PlayerID)
	if !ok || player.Lifecycle != PlayerActive {
		return false
	}
	unit, ok := unitByID(state, order.UnitID)
	if !ok || unit.ArmyID != order.ArmyID {
		return false
	}
	ids := []string{unit.ID}
	if order.ArmyID != "" {
		army, ok := armyByID(&state, order.ArmyID)
		if !ok {
			return false
		}
		ids = army.UnitIDs
	}
	if len(ids) != len(order.UnitIDs) {
		return false
	}
	for _, id := range ids {
		member, ok := unitByID(state, id)
		if !ok || !containsString(order.UnitIDs, id) || member.OwnerID != order.PlayerID || member.TileID != order.TileID || member.TransportID != "" || member.InSpace || member.Asleep || member.Fortified {
			return false
		}
	}
	return true
}
func movementPruningFixture(count int) State {
	state := State{Players: []Player{{ID: "a", Lifecycle: PlayerActive}}, Revision: 9, Phase: PhaseState{Turn: 4}}
	for n := 0; n < count; n++ {
		id := fmt.Sprint("unit-", n)
		state.Units = append(state.Units, Unit{ID: id, OwnerID: "a", TileID: "home"})
		state.MovementOrders = append(state.MovementOrders, MovementOrder{UnitID: id, UnitIDs: []string{id}, PlayerID: "a", CommandID: fmt.Sprint("cmd-", n), TileID: "home"})
	}
	return state
}
func clonePruningFixture(s State) State {
	s.MovementOrders = append([]MovementOrder(nil), s.MovementOrders...)
	s.Notifications = append([]Notification(nil), s.Notifications...)
	return s
}
func TestMovementPruningMatchesFrozenCurrentInputs(t *testing.T) {
	for _, count := range []int{0, 1, 2, 64} {
		for _, change := range []string{"unchanged", "missing-player", "lifecycle", "missing-unit", "army-id", "owner", "location", "cargo", "space", "sleep", "fortify", "army-missing", "army-size", "army-member", "member-missing", "member-owner", "member-location", "first-unit", "first-player", "first-army"} {
			t.Run(fmt.Sprint(count, "/", change), func(t *testing.T) {
				s := movementPruningFixture(count)
				if count > 0 {
					switch change {
					case "missing-player":
						s.Players = nil
					case "lifecycle":
						s.Players[0].Lifecycle = PlayerLeft
					case "missing-unit":
						s.Units = nil
					case "army-id":
						s.Units[0].ArmyID = "army"
					case "owner":
						s.Units[0].OwnerID = "b"
					case "location":
						s.Units[0].TileID = "away"
					case "cargo":
						s.Units[0].TransportID = "ship"
					case "space":
						s.Units[0].InSpace = true
					case "sleep":
						s.Units[0].Asleep = true
					case "fortify":
						s.Units[0].Fortified = true
					case "first-unit":
						copy := s.Units[0]
						copy.Asleep = true
						s.Units = append(s.Units, copy)
					case "first-player":
						s.Players = append(s.Players, Player{ID: "a", Lifecycle: PlayerLeft})
					default:
						if change != "unchanged" {
							s.Units[0].ArmyID = "army"
							s.MovementOrders[0].ArmyID = "army"
							s.Armies = []Army{{ID: "army", UnitIDs: []string{s.Units[0].ID}}}
							switch change {
							case "army-missing":
								s.Armies = nil
							case "army-size":
								s.Armies[0].UnitIDs = nil
							case "army-member":
								s.Armies[0].UnitIDs = []string{"other"}
							case "first-army":
								s.Armies = append(s.Armies, Army{ID: "army"})
							default:
								s.Armies[0].UnitIDs = append(s.Armies[0].UnitIDs, "member")
								s.MovementOrders[0].UnitIDs = append(append([]string(nil), s.MovementOrders[0].UnitIDs...), "member")
								if change != "member-missing" {
									member := Unit{ID: "member", OwnerID: "a", TileID: "home", ArmyID: "army"}
									if change == "member-owner" {
										member.OwnerID = "b"
									}
									if change == "member-location" {
										member.TileID = "away"
									}
									s.Units = append(s.Units, member)
								}
							}
						}
					}
				}
				before := clonePruningFixture(s)
				actual := clonePruningFixture(s)
				expected := clonePruningFixture(s)
				frozenPruneMovementOrders(&expected)
				pruneMovementOrders(&actual)
				if !reflect.DeepEqual(actual, expected) {
					t.Fatal("state/order/notification differs from actual-input frozen loop", actual.MovementOrders, expected.MovementOrders)
				}
				if !reflect.DeepEqual(s, before) {
					t.Fatal("comparison borrowed mutable orders or notices")
				}
			})
		}
	}
}
func TestMovementPruningEmptyAndSingletonAvoidPreparationAllocation(t *testing.T) {
	for _, count := range []int{0, 1, 2, 7} {
		state := movementPruningFixture(count)
		if allocations := testing.AllocsPerRun(100, func() { pruneMovementOrders(&state) }); allocations != 0 {
			t.Fatal(count, "orders allocate preparation", allocations)
		}
	}
}

func BenchmarkMovementPruningCurrentInputs(b *testing.B) {
	for _, count := range []int{64, 512, 1024} {
		for _, prepared := range []bool{false, true} {
			b.Run(fmt.Sprint(count, "/", prepared), func(b *testing.B) {
				state := movementPruningFixture(count)
				// The pruning boundary must not scan unrelated world cells.
				for n := 0; n < 9800; n++ {
					state.Tiles = append(state.Tiles, Tile{ID: fmt.Sprint(n), X: n % 100, Y: n / 100})
				}
				b.ReportAllocs()
				b.ResetTimer()
				for n := 0; n < b.N; n++ {
					if prepared {
						pruneMovementOrders(&state)
					} else {
						frozenPruneMovementOrders(&state)
					}
				}
			})
		}
	}
}
