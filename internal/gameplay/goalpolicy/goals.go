// Package goalpolicy binds immutable source goals to admitted execution orders.
// Dynamic observer facts and gameplay/callback authority remain outside it.
package goalpolicy

import (
	"context"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// OriginalGoalPolicy binds pinned Goal fields to the actual public execution
// Order. Dynamic target references, own personality and strategy priority are
// explicit later inputs, not mutable defaults or hidden world lookups.
type OriginalGoalPolicy struct {
	ID                                          string
	Ordinal                                     uint32
	RequiredClass                               retail.Class
	Targets                                     retail.GoalTargetType
	Owners                                      retail.GoalOwnerMask
	Order                                       rules.RuntimeOrderDefinition
	NeedsEscort, IsSally                        bool
	Incremental, NeverSatisfied                 bool
	RemoveWhenComplete, RallyFirst, NoTransport bool
	TargetProtectionWonderID                    string
	ObsoleteArmyBonus                           retail.Utility
	TrespassingArmyBonus                        retail.Utility
	ThreatenBonus                               retail.Utility
	ThreatenTypes, ForceMatch                   []string
	weights                                     retail.PriorityWeights
	completion                                  retail.GoalCompletionPolicy
	diplomacy                                   retail.GoalDiplomacyPolicy
}

// CompletionPolicy requires stored target-reference presence explicitly; target
// existence/ownership still belongs to the observer-relative current facts.
func (g OriginalGoalPolicy) CompletionPolicy(armyTargetReference bool) retail.GoalCompletionPolicy {
	policy := g.completion
	policy.ArmyTargetReference = armyTargetReference
	return policy
}

// DiplomacyPolicy requires the pinned OWN alignment predicate explicitly. A
// static public goal definition must not quietly assume an actor's personality.
func (g OriginalGoalPolicy) DiplomacyPolicy(goodOrNeutral bool) retail.GoalDiplomacyPolicy {
	policy := g.diplomacy
	policy.GoodOrNeutral = goodOrNeutral
	return policy
}

// BidPretestPolicy retains Pretest_Bid's independent class/target predicates,
// not needed-force branch precedence or a guessed actor movement domain.
func (g OriginalGoalPolicy) BidPretestPolicy() retail.GoalBidPretestPolicy {
	return retail.GoalBidPretestPolicy{RequireBombardTarget: g.RequiredClass&retail.ClassBombard != 0, RequireLand: g.Targets&retail.GoalTargetGoodyHut != 0 || g.Targets&retail.GoalTargetCity != 0 && g.Owners&retail.GoalOwnerSelf != 0}
}

// PriorityWeights requires the active strategy GoalElement priority explicitly;
// no obsolete base strategy priority or previous turn overlay is cached here.
func (g OriginalGoalPolicy) PriorityWeights(priority retail.Utility) retail.PriorityWeights {
	weights := g.weights
	weights.Priority = priority
	return weights
}

type OriginalGoalPolicies struct {
	rulesHash, catalogHash string
	goals                  []OriginalGoalPolicy
	byID                   map[string]int
}

func (p *OriginalGoalPolicies) RulesHash() string {
	if p == nil {
		return ""
	}
	return p.rulesHash
}
func (p *OriginalGoalPolicies) CatalogHash() string {
	if p == nil {
		return ""
	}
	return p.catalogHash
}
func cloneOriginalOrderPolicy(order rules.RuntimeOrderDefinition) rules.RuntimeOrderDefinition {
	order.TargetPretest = append([]string(nil), order.TargetPretest...)
	order.UnitPretest = append([]string(nil), order.UnitPretest...)
	if order.Range != nil {
		value := *order.Range
		order.Range = &value
	}
	return order
}
func cloneOriginalGoalPolicy(goal OriginalGoalPolicy) OriginalGoalPolicy {
	goal.Order = cloneOriginalOrderPolicy(goal.Order)
	goal.ThreatenTypes = append([]string(nil), goal.ThreatenTypes...)
	goal.ForceMatch = append([]string(nil), goal.ForceMatch...)
	return goal
}
func (p *OriginalGoalPolicies) Goal(id string) (OriginalGoalPolicy, bool) {
	if p == nil {
		return OriginalGoalPolicy{}, false
	}
	index, exists := p.byID[strings.ToLower(id)]
	if !exists {
		return OriginalGoalPolicy{}, false
	}
	return cloneOriginalGoalPolicy(p.goals[index]), true
}
func (p *OriginalGoalPolicies) Goals() []OriginalGoalPolicy {
	if p == nil {
		return nil
	}
	result := make([]OriginalGoalPolicy, 0, len(p.goals))
	for _, goal := range p.goals {
		result = append(result, cloneOriginalGoalPolicy(goal))
	}
	return result
}
func originalGoalHashValid(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == 32 && strings.ToLower(value) == value
}

// OrderPin is immutable source binding data, never an observation or a command.
type OrderPin struct {
	ContentHash        string
	OrderSchemaVersion string
	OrderSourceSHA256  string
	Orders             []rules.RuntimeOrderDefinition
}

// CloneOrder preserves the existing controller's independently owned order copy.
func CloneOrder(order rules.RuntimeOrderDefinition) rules.RuntimeOrderDefinition {
	return cloneOriginalOrderPolicy(order)
}

// CompileOriginalGoalPolicies closes every admitted Goal Execute reference
// against the exact public order pin. It cannot turn an ID-only legacy table or
// absent reference into database0. Catalog hashes identify supplied bytes, not
// independently authenticated vendor data. This does not activate a controller.
func CompileOriginalGoalPolicies(ctx context.Context, program *rules.OriginalAIProgram, public OrderPin) (*OriginalGoalPolicies, error) {
	if ctx == nil {
		return nil, fmt.Errorf("original goal binding requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cacheable := ctx == context.Background() && len(public.Orders) <= 512
	if cacheable {
		if known := cachedGoalBinding(program, public); known != nil {
			return known, nil
		}
	}
	if program == nil || !originalGoalHashValid(program.ContentHash()) || !originalGoalHashValid(public.ContentHash) || public.OrderSchemaVersion != rules.OriginalOrderSchemaVersion || len(public.Orders) == 0 {
		return nil, fmt.Errorf("original goal binding lacks pinned catalog/rules/execution order policy")
	}
	if err := rules.ValidateRuntimeOrders(public.OrderSchemaVersion, public.OrderSourceSHA256, public.Orders); err != nil {
		return nil, err
	}
	orders := make(map[string]rules.RuntimeOrderDefinition, len(public.Orders))
	for _, order := range public.Orders {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		orders[strings.ToLower(order.ID)] = cloneOriginalOrderPolicy(order)
	}
	records := program.Records("Goal")
	if len(records) == 0 {
		return nil, fmt.Errorf("original goal catalog is empty")
	}
	result := &OriginalGoalPolicies{rulesHash: public.ContentHash, catalogHash: program.ContentHash(), byID: make(map[string]int, len(records))}
	for _, record := range records {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		goal, err := bindOriginalGoalRecord(record, orders)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(goal.ID)
		if _, duplicate := result.byID[key]; duplicate {
			return nil, fmt.Errorf("duplicate bound original goal")
		}
		result.byID[key] = len(result.goals)
		result.goals = append(result.goals, goal)
	}
	if cacheable {
		rememberGoalBinding(program, public, result)
	}
	return result, nil
}

var originalGoalTargetBits = map[string]retail.GoalTargetType{"AttackUnit": retail.GoalTargetAttackUnit, "SpecialUnit": retail.GoalTargetSpecialUnit, "SettleLand": retail.GoalTargetSettleLand, "SettleSea": retail.GoalTargetSettleSea, "City": retail.GoalTargetCity, "ChokePoint": retail.GoalTargetChokePoint, "GoodyHut": retail.GoalTargetGoodyHut, "TradeRoute": retail.GoalTargetTradeRoute, "Improvement": retail.GoalTargetImprovement, "Unexplored": retail.GoalTargetUnexplored, "Border": retail.GoalTargetBorder, "Endgame": retail.GoalTargetEndgame, "Random": retail.GoalTargetRandom}
var originalGoalOwnerBits = map[string]retail.GoalOwnerMask{"Self": retail.GoalOwnerSelf, "Ally": retail.GoalOwnerAlly, "Neutral": retail.GoalOwnerNeutral, "ColdEnemy": retail.GoalOwnerColdEnemy, "HotEnemy": retail.GoalOwnerHotEnemy, "NoContact": retail.GoalOwnerNoContact}
var originalGoalClassBits = map[string]retail.Class{"CanExplore": retail.ClassExplore, "CanAttack": retail.ClassAttack, "CanDefend": retail.ClassDefend, "HasZoc": retail.ClassZOC, "CanCaptureCity": retail.ClassCapture, "CanBombard": retail.ClassBombard, "Special": retail.ClassSpecial, "CanTransport": retail.ClassTransport}
var originalOrderTargetBits = map[string]retail.GoalOrderTarget{"None": retail.GoalOrderNone, "EnemyCity": retail.GoalOrderEnemyCity, "OwnCity": retail.GoalOrderOwnCity, "EnemyArmy": retail.GoalOrderEnemyArmy, "EnemySpecialUnit": retail.GoalOrderEnemySpecialUnit, "EnemySettler": retail.GoalOrderEnemySettler, "EnemyTradeUnit": retail.GoalOrderEnemyTradeUnit, "TradeRoute": retail.GoalOrderTradeRoute, "TerrainImprovement": retail.GoalOrderTerrainImprovement, "MovePosition": retail.GoalOrderMovePosition, "AttackPosition": retail.GoalOrderAttackPosition, "Transport": retail.GoalOrderTransport, "AdjacentPosition": retail.GoalOrderAdjacentPosition}
var originalGoalActionBits = map[string]retail.GoalActionCheck{"CanPlantNuke": retail.GoalActionPlantNuke, "CanReformCity": retail.GoalActionReformCity, "CanSueFranchise": retail.GoalActionSueFranchise, "EstablishEmbassy": retail.GoalActionEstablishEmbassy, "CanCreateFranchise": retail.GoalActionCreateFranchise, "CanBioTerror": retail.GoalActionBioTerror, "CanNanoInfect": retail.GoalActionNanoInfect, "CanConvertCity": retail.GoalActionConvertCity, "CanInterceptTrade": retail.GoalActionInterceptTrade, "CanInciteRevolution": retail.GoalActionInciteRevolution, "CanNukeCity": retail.GoalActionNukeCity}

func appendOriginalGoalFlag(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}
func bindOriginalGoalRecord(indexed rules.OriginalAIIndexedRecord, orders map[string]rules.RuntimeOrderDefinition) (OriginalGoalPolicy, error) {
	if indexed.Ordinal < 0 || uint64(indexed.Ordinal) > math.MaxUint32 {
		return OriginalGoalPolicy{}, fmt.Errorf("invalid original goal ordinal")
	}
	goal := OriginalGoalPolicy{ID: indexed.Record.ID, Ordinal: uint32(indexed.Ordinal)}
	execute := ""
	for _, field := range indexed.Record.Fields {
		switch field.Key {
		case "NeedsEscort":
			goal.NeedsEscort = true
		case "IsSally":
			goal.IsSally = true
		case "AvoidWatchfulCity":
			goal.completion.AvoidWatchfulCity = true
		case "ExecuteIncrementally":
			goal.Incremental = true
		case "NeverSatisfied":
			goal.NeverSatisfied = true
		case "RemoveWhenComplete":
			goal.RemoveWhenComplete = true
		case "RallyFirst":
			goal.RallyFirst = true
		case "NoTransport":
			goal.NoTransport = true
		case "Execute":
			execute = field.Values[0]
		case "TargetProtectionWonder":
			goal.TargetProtectionWonderID = field.Values[0]
			goal.completion.ProtectionWonder = true
		case "TargetType":
			bit, known := originalGoalTargetBits[field.Values[0]]
			if !known {
				return OriginalGoalPolicy{}, fmt.Errorf("unmapped original goal target flag")
			}
			goal.Targets |= bit
		case "TargetOwner":
			bit, known := originalGoalOwnerBits[field.Values[0]]
			if !known {
				return OriginalGoalPolicy{}, fmt.Errorf("unmapped original goal owner flag")
			}
			goal.Owners |= bit
		case "SquadClass":
			bit, known := originalGoalClassBits[field.Values[0]]
			if !known {
				return OriginalGoalPolicy{}, fmt.Errorf("unmapped original goal class flag")
			}
			goal.RequiredClass |= bit
		case "ThreatenType":
			goal.ThreatenTypes = appendOriginalGoalFlag(goal.ThreatenTypes, field.Values[0])
		case "ForceMatch":
			goal.ForceMatch = appendOriginalGoalFlag(goal.ForceMatch, field.Values[0])
		default:
			if len(field.Values) != 1 {
				return OriginalGoalPolicy{}, fmt.Errorf("unsupported bound original goal field %s", field.Key)
			}
			number, err := strconv.ParseInt(field.Values[0], 10, 32)
			if err != nil {
				return OriginalGoalPolicy{}, err
			}
			value := retail.Utility(number)
			switch field.Key {
			case "ThreatBonus":
				goal.weights.Threat = value
			case "EnemyValueBonus":
				goal.weights.EnemyValue = value
			case "AlliedValueBonus":
				goal.weights.AlliedValue = value
			case "PowerBonus":
				goal.weights.Power = value
			case "DistanceToHomeBonus":
				goal.weights.DistanceHome = value
			case "DistanceToEnemyBonus":
				goal.weights.DistanceEnemy = value
			case "ChokePointBonus":
				goal.weights.ChokePoint = value
			case "UnexploredBonus":
				goal.weights.Unexplored = value
			case "ObsoleteArmyBonus":
				goal.ObsoleteArmyBonus = value
			case "TreaspassingArmyBonus":
				goal.TrespassingArmyBonus = value
			case "ThreatenBonus":
				goal.ThreatenBonus = value
			default:
				return OriginalGoalPolicy{}, fmt.Errorf("unsupported bound original goal field %s", field.Key)
			}
		}
	}
	order, known := orders[strings.ToLower(execute)]
	if execute == "" || !known {
		return OriginalGoalPolicy{}, fmt.Errorf("goal %s has absent/unpinned Execute order %q", goal.ID, execute)
	}
	goal.Order = cloneOriginalOrderPolicy(order)
	goal.completion.Targets = goal.Targets
	goal.completion.GoldCost = int64(order.Gold)
	goal.diplomacy = retail.GoalDiplomacyPolicy{Targets: goal.Targets, Owners: goal.Owners}
	for _, target := range order.TargetPretest {
		bit, known := originalOrderTargetBits[target]
		if !known {
			return OriginalGoalPolicy{}, fmt.Errorf("unmapped original order target bit")
		}
		goal.completion.OrderTarget |= bit
	}
	for _, pretest := range order.UnitPretest {
		goal.completion.Actions |= originalGoalActionBits[pretest]
	}
	return goal, nil
}
