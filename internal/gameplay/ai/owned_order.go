package ai

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

var nativeOrderTargetNames = []struct {
	name string
	mask retail.OrderTargetMask
}{
	{"None", retail.OrderTargetNone}, {"EnemyCity", retail.OrderTargetCityEnemy}, {"OwnCity", retail.OrderTargetCityOwn}, {"EnemyArmy", retail.OrderTargetArmyEnemy}, {"EnemySpecialUnit", retail.OrderTargetSpecialEnemy}, {"EnemySettler", retail.OrderTargetSettlerEnemy}, {"EnemyTradeUnit", retail.OrderTargetTradeEnemy}, {"TradeRoute", retail.OrderTargetTradeRoute}, {"TerrainImprovement", retail.OrderTargetImprovement}, {"MovePosition", retail.OrderTargetMove}, {"AttackPosition", retail.OrderTargetAttack}, {"Transport", retail.OrderTargetTransport}, {"AdjacentPosition", retail.OrderTargetAdjacent},
}

func originalOrderTestPolicy(order rules.RuntimeOrderDefinition) (retail.ArmyOrderPolicy, error) {
	if order.Range != nil && (*order.Range < 0 || int64(*order.Range) > math.MaxInt32) || len(order.TargetPretest) > len(nativeOrderTargetNames) {
		return retail.ArmyOrderPolicy{}, fmt.Errorf("invalid/unbounded original order range/target flags")
	}
	result := retail.ArmyOrderPolicy{Teleport: order.IsTeleport}
	if order.Range != nil {
		result.Range = int64(*order.Range)
	}
	for _, name := range order.TargetPretest {
		found := false
		for _, target := range nativeOrderTargetNames {
			if target.name == name {
				if result.Targets&target.mask != 0 {
					return retail.ArmyOrderPolicy{}, fmt.Errorf("duplicate native order target")
				}
				result.Targets |= target.mask
				found = true
				break
			}
		}
		if !found {
			return retail.ArmyOrderPolicy{}, fmt.Errorf("unsupported native order target")
		}
	}
	return result, nil
}

// OrderTestPolicy preserves the original target mask, teleport flag and absent
// Range -> zero getter. Actor capabilities/gold are bound separately. Goal masks
// and order target masks are different schemas.
func (g OriginalGoalPolicy) OrderTestPolicy() (retail.ArmyOrderPolicy, error) {
	return originalOrderTestPolicy(g.Order)
}

// Dynamic target facts are explicitly supplied by current authorized producers,
// not inferred from command advertisements or hidden canonical occupancy. The
// tester owns actual capabilities/readiness/gold/geometry and cannot accept them
// from this target envelope. Unknown target/entry/load facts remain unknown.
type OwnedOrderTargetFacts struct {
	Identity                                         ControllerIdentity
	Revision                                         int64
	Turn                                             int
	AgentID, OrderID, TargetTileID                   string
	Mode                                             retail.ArmyOrderMode
	TargetValid, CurrentTargetValid                  retail.GoalDecision
	AttackEligible, SpecialOwnTile                   retail.GoalDecision
	CanEnter, CargoCanEnter, LoadTarget, LoadCurrent retail.GoalDecision
}
type OwnedOrderResult struct {
	Identity                       ControllerIdentity
	Revision                       int64
	Turn                           int
	AgentID, OrderID, TargetTileID string
	Mode                           retail.ArmyOrderMode
	Decision                       retail.ArmyOrderDecision
	// Separate ExecuteOrder ALL-member readiness guard, not command permission.
	AllTopLevelReady retail.GoalDecision
}

// BidResult owns the known source enum. A missing result must remain nil; it
// must not become OK/ILLEGAL merely because either enum is a convenient default.
func (result OwnedOrderResult) BidResult() *retail.GoalOrderTest {
	if !result.Decision.Known {
		return nil
	}
	value := result.Decision.Value
	return &value
}

// BidPredicate preserves the source's sufficient rejection predicate without
// inventing an exact enum or ordinary execution permission.
func (result OwnedOrderResult) BidPredicate() *bool {
	if !result.Decision.BidPass.Known {
		return nil
	}
	value := result.Decision.BidPass.Value
	return &value
}

// WithBidFacts fills only this result's source army/cargo branch. Snapshot and
// goal/target entry/fuel facts still belong to the surrounding admitted frame.
func (result OwnedOrderResult) WithBidFacts(facts retail.GoalBidPretestFacts) retail.GoalBidPretestFacts {
	if result.Mode == retail.OrderCargo {
		facts.CargoOrderTest = result.BidResult()
		facts.CargoOrderBidPass = result.BidPredicate()
	} else {
		facts.UnitOrderTest = result.BidResult()
		facts.UnitOrderBidPass = result.BidPredicate()
	}
	return facts
}

type ownedOrderMember struct {
	id, typeID string
	ready      retail.GoalDecision
}
type ownedOrderAgent struct {
	tileID        string
	normal, cargo []ownedOrderMember
	allReady      retail.GoalDecision
}

func allOwnedOrderMembersReady(members []ownedOrderMember) retail.GoalDecision {
	missing := false
	for _, member := range members {
		if member.ready.Known && !member.ready.Value {
			return retail.GoalDecision{Known: true}
		}
		missing = missing || !member.ready.Known
	}
	if missing {
		return retail.GoalDecision{}
	}
	return retail.GoalDecision{Value: true, Known: true}
}

type ownedOrderPolicy struct {
	order  rules.RuntimeOrderDefinition
	policy retail.ArmyOrderPolicy
}

// OwnedOrderTester is a read-only prepared actor snapshot. Queries are bounded
// by this agent's actual top-level/direct cargo roster, not the map/empire size.
// No independent mutable order, target, resource or AI authority is introduced.
type OwnedOrderTester struct {
	targets   ownedOrderTargetIndex
	identity  ControllerIdentity
	revision  int64
	turn      int
	agents    map[string]ownedOrderAgent
	abilities map[string]*rules.RuntimeUnitOrderAbilities
	orders    map[string]ownedOrderPolicy
	gold      *int64
	grid      retail.AnalysisGridConfig
	positions map[string]retail.RallyPosition
}

func NewOwnedOrderTester(ctx context.Context, input ControllerInput) (*OwnedOrderTester, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	projection := input.Projection
	if err := rules.ValidateRuntimeOrders(projection.Rules.OrderSchemaVersion, projection.Rules.OrderSourceSHA256, projection.Rules.Orders); err != nil {
		return nil, err
	}
	if len(projection.Rules.Orders) == 0 {
		return nil, fmt.Errorf("native order tester requires admitted original execution orders")
	}
	frame, err := prepareOwnedResourceFrame(ctx, projection)
	if err != nil {
		return nil, err
	}
	readiness, err := observeOwnedSpecialReadiness(ctx, frame)
	if err != nil {
		return nil, err
	}
	result := &OwnedOrderTester{identity: input.Identity(), revision: projection.Revision, turn: projection.Turn, agents: make(map[string]ownedOrderAgent, len(frame.roster.Agents)), abilities: make(map[string]*rules.RuntimeUnitOrderAbilities, len(frame.definitions)), orders: make(map[string]ownedOrderPolicy, len(projection.Rules.Orders))}
	if projection.Diplomacy != nil {
		gold := int64(projection.Diplomacy.Gold)
		result.gold = &gold
	}
	byUnit := make(map[string]retail.GoalDecision, len(readiness.Units))
	for _, unit := range readiness.Units {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		byUnit[unit.UnitID] = unit.Ready
	}
	for typeID, definition := range frame.definitions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := rules.ValidateRuntimeUnitOrderAbilities(definition.OrderAbilities); err != nil {
			return nil, err
		}
		if definition.OrderAbilities == nil {
			result.abilities[typeID] = nil
			continue
		}
		profile := *definition.OrderAbilities
		profile.Pretests = append([]string(nil), profile.Pretests...)
		result.abilities[typeID] = &profile
	}
	for _, agent := range frame.roster.Agents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		owned := ownedOrderAgent{tileID: agent.TileID}
		if agent.InSpace {
			owned.tileID = ""
		}
		for pass, ids := range [][]string{agent.UnitIDs, agent.CargoIDs} {
			for _, id := range ids {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				unit := frame.own[id]
				member := ownedOrderMember{id: id, typeID: unit.TypeID, ready: byUnit[id]}
				if pass == 0 {
					owned.normal = append(owned.normal, member)
				} else {
					owned.cargo = append(owned.cargo, member)
				}
			}
		}
		owned.allReady = allOwnedOrderMembersReady(owned.normal)
		result.agents[agent.Agent.ID] = owned
	}
	for _, order := range projection.Rules.Orders {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		policy, err := originalOrderTestPolicy(order)
		if err != nil {
			return nil, err
		}
		result.orders[order.ID] = ownedOrderPolicy{order: cloneOriginalOrderPolicy(order), policy: policy}
	}
	if err := result.prepareGeometry(ctx, projection); err != nil {
		return nil, err
	}
	result.targets, err = prepareOwnedOrderTargets(ctx, projection)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
func (tester *OwnedOrderTester) prepareGeometry(ctx context.Context, projection visibility.Projection) error {
	if len(projection.Tiles) > retail.MaxAnalysisGridCells {
		return fmt.Errorf("native order geometry exceeds bound")
	}
	world := projection.World
	if world == nil {
		return nil
	}
	if world.Width <= 0 || world.Height <= 0 || world.Width > retail.MaxAnalysisGridCells/world.Height {
		return fmt.Errorf("native order requires bounded public geometry")
	}
	tester.grid = retail.AnalysisGridConfig{Width: world.Width, Height: world.Height, Resolution: 1, WrapX: world.WrapX, WrapY: world.WrapY}
	tester.positions = make(map[string]retail.RallyPosition, len(projection.Tiles))
	occupied := make(map[[2]int]bool, len(projection.Tiles))
	for _, tile := range projection.Tiles {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !ownObservationID(tile.ID) || len(tile.ID) > 4096 {
			return fmt.Errorf("invalid observed order tile")
		}
		if _, duplicate := tester.positions[tile.ID]; duplicate {
			return fmt.Errorf("duplicate observed order tile")
		}
		x, okx := observerCoordinate(tile.X, world.MinX, world.Width)
		y, oky := observerCoordinate(tile.Y, world.MinY, world.Height)
		if !okx || !oky || occupied[[2]int{x, y}] {
			return fmt.Errorf("invalid/aliased observed order position")
		}
		occupied[[2]int{x, y}] = true
		tester.positions[tile.ID] = retail.RallyPosition{X: x, Y: y, Known: true}
	}
	return nil
}
func (tester *OwnedOrderTester) geometry(from, to string) (same, adjacent retail.GoalDecision) {
	if from == "" || to == "" {
		return
	}
	if from == to {
		return retail.GoalDecision{Value: true, Known: true}, retail.GoalDecision{Known: true}
	}
	a, b := tester.positions[from], tester.positions[to]
	if !a.Known || !b.Known {
		return
	}
	dx, dy := a.X-b.X, a.Y-b.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if tester.grid.WrapX {
		dx = min(dx, tester.grid.Width-dx)
	}
	if tester.grid.WrapY {
		dy = min(dy, tester.grid.Height-dy)
	}
	return retail.GoalDecision{Known: true}, retail.GoalDecision{Value: dx <= 1 && dy <= 1 && (dx != 0 || dy != 0), Known: true}
}
func (tester *OwnedOrderTester) Test(ctx context.Context, target OwnedOrderTargetFacts) (OwnedOrderResult, error) {
	if ctx == nil {
		return OwnedOrderResult{}, fmt.Errorf("native order test requires context")
	}
	if err := ctx.Err(); err != nil {
		return OwnedOrderResult{}, err
	}
	if tester == nil || target.Identity != tester.identity || target.Revision != tester.revision || target.Turn != tester.turn || target.Mode > retail.OrderCargo || !ownObservationID(target.TargetTileID) || len(target.TargetTileID) > 4096 {
		return OwnedOrderResult{}, fmt.Errorf("foreign/stale/invalid native order target context")
	}
	agent, present := tester.agents[target.AgentID]
	order, known := tester.orders[target.OrderID]
	if !present || !known {
		return OwnedOrderResult{}, fmt.Errorf("missing/foreign own order actor or unpinned order")
	}
	facts := retail.ArmyOrderFacts{TargetValid: target.TargetValid, CurrentTargetValid: target.CurrentTargetValid, AttackEligible: target.AttackEligible, SpecialOwnTile: target.SpecialOwnTile, CanEnter: target.CanEnter, CargoCanEnter: target.CargoCanEnter, LoadTarget: target.LoadTarget, LoadCurrent: target.LoadCurrent}
	facts.SamePosition, facts.Adjacent = tester.geometry(agent.tileID, target.TargetTileID)
	if facts.SamePosition.Known && facts.SamePosition.Value {
		if facts.TargetValid.Known && facts.CurrentTargetValid.Known && facts.TargetValid.Value != facts.CurrentTargetValid.Value {
			return OwnedOrderResult{}, fmt.Errorf("same-position native target facts disagree")
		}
		if facts.TargetValid.Known {
			facts.CurrentTargetValid = facts.TargetValid
		} else if facts.CurrentTargetValid.Known {
			facts.TargetValid = facts.CurrentTargetValid
		}
	}
	if tester.gold != nil {
		facts.CanAfford = retail.GoalDecision{Value: *tester.gold >= int64(order.order.Gold), Known: true}
	}
	members := agent.normal
	if target.Mode == retail.OrderCargo {
		members = agent.cargo
	}
	validity := make(map[string]retail.GoalDecision)
	for _, member := range members {
		if err := ctx.Err(); err != nil {
			return OwnedOrderResult{}, err
		}
		valid, calculated := validity[member.typeID]
		if !calculated {
			profile, present := tester.abilities[member.typeID]
			if !present {
				return OwnedOrderResult{}, fmt.Errorf("native order actor type disappeared")
			}
			value, known, err := rules.OriginalUnitValidForOrder(order.order, rules.RuntimeUnitDefinition{OrderAbilities: profile})
			if err != nil {
				return OwnedOrderResult{}, err
			}
			valid = retail.GoalDecision{Value: value, Known: known}
			validity[member.typeID] = valid
		}
		facts.Actors = append(facts.Actors, retail.OrderActorFacts{UnitID: member.id, Valid: valid, Ready: member.ready})
	}
	decision, err := retail.AssessArmyOrderHere(ctx, order.policy, target.Mode, facts)
	if err != nil {
		return OwnedOrderResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return OwnedOrderResult{}, err
	}
	return OwnedOrderResult{Identity: tester.identity, Revision: tester.revision, Turn: tester.turn, AgentID: target.AgentID, OrderID: target.OrderID, TargetTileID: target.TargetTileID, Mode: target.Mode, Decision: decision, AllTopLevelReady: agent.allReady}, nil
}
