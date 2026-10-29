package retail

import (
	"context"
	"errors"
	"math"
	"testing"
)

func TestGoalCompletionPreservesFullCombinedNativeOrderTargetMask(t *testing.T) {
	policy := GoalCompletionPolicy{OrderTarget: GoalOrderEnemyArmy | GoalOrderOwnCity, ArmyTargetReference: true}
	facts := goalCompletionBaseline()
	facts.TargetArmySelf = goalBool(true)
	got, err := AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(false) {
		t.Fatalf("compound native mask wrongly became exact EnemyArmy switch case: %+v %v", got, err)
	}
}

func TestGoalCompletionSourceOrderAndActionFamilies(t *testing.T) {
	for _, test := range []struct {
		name   string
		policy GoalCompletionPolicy
		change func(*GoalCompletionObservation)
	}{
		{"entry", GoalCompletionPolicy{}, func(f *GoalCompletionObservation) { f.EntryAllowed = goalBool(false) }},
		{"protection", GoalCompletionPolicy{ProtectionWonder: true}, func(f *GoalCompletionObservation) { f.ProtectedFromActor = goalBool(true) }},
		{"trade-source-gone", GoalCompletionPolicy{OrderTarget: GoalOrderTradeRoute}, func(f *GoalCompletionObservation) { f.TradeSourcesAvailable = goalBool(false); f.TargetLegal = nil }},
		{"improvement-gone", GoalCompletionPolicy{OrderTarget: GoalOrderTerrainImprovement}, func(f *GoalCompletionObservation) { f.ImprovementPresent = goalBool(false); f.TargetLegal = nil }},
		{"army-now-self", GoalCompletionPolicy{OrderTarget: GoalOrderEnemyArmy, ArmyTargetReference: true}, func(f *GoalCompletionObservation) { f.TargetArmySelf = goalBool(true) }},
		{"watchful", GoalCompletionPolicy{AvoidWatchfulCity: true}, func(f *GoalCompletionObservation) { f.Watchful = goalBool(true) }},
		{"missing-nuke-tech", GoalCompletionPolicy{Actions: GoalActionPlantNuke}, func(f *GoalCompletionObservation) { f.HasNukeAdvance = goalBool(false) }},
		{"not-converted", GoalCompletionPolicy{Actions: GoalActionReformCity}, func(f *GoalCompletionObservation) { f.TargetConverted = goalBool(false) }},
		{"not-franchised", GoalCompletionPolicy{Actions: GoalActionSueFranchise}, func(f *GoalCompletionObservation) { f.TargetFranchised = goalBool(false) }},
		{"embassy-established", GoalCompletionPolicy{Actions: GoalActionEstablishEmbassy}, func(f *GoalCompletionObservation) { f.Embassy = goalBool(true) }},
		{"bio-infected", GoalCompletionPolicy{Actions: GoalActionBioTerror}, func(f *GoalCompletionObservation) { f.BioInfected = goalBool(true) }},
		{"nano-infected", GoalCompletionPolicy{Actions: GoalActionNanoInfect}, func(f *GoalCompletionObservation) { f.NanoInfected = goalBool(true) }},
		{"converted-to-self", GoalCompletionPolicy{Actions: GoalActionConvertCity}, func(f *GoalCompletionObservation) { f.ConvertedToSelf = goalBool(true) }},
		{"no-trade-intercept", GoalCompletionPolicy{Actions: GoalActionInterceptTrade}, func(f *GoalCompletionObservation) { f.TradeSourcesAvailable = goalBool(false) }},
		{"expensive-incite", GoalCompletionPolicy{Actions: GoalActionInciteRevolution}, func(f *GoalCompletionObservation) {
			f.InciteCostAvailable = goalBool(true)
			f.InciteCost = completionGold(1001)
		}},
		{"diplomat-reserved-nuke", GoalCompletionPolicy{Actions: GoalActionNukeCity}, func(f *GoalCompletionObservation) { f.NuclearTargetReserved = goalBool(true) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			facts := goalCompletionBaseline()
			test.change(&facts)
			got, err := AssessGoalCompletion(context.Background(), test.policy, facts)
			if err != nil || got != diplomaticKnown(true) {
				t.Fatalf("source completion=%+v %v", got, err)
			}
		})
	}
}
func TestGoalCompletionArmyCharacterizationAndChokeSatisfaction(t *testing.T) {
	policy := GoalCompletionPolicy{Targets: GoalTargetSpecialUnit}
	facts := goalSpecialCompletionBaseline()
	facts.ArmyHasAttack = goalBool(true)
	got, err := AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(true) {
		t.Fatal("armed target survived special-only goal")
	}
	policy.Targets |= GoalTargetAttackUnit
	got, err = AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(false) {
		t.Fatal("special-only attack guard applied to attack-unit alternative")
	}
	facts.ArmyVisible = goalBool(false)
	got, err = AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(true) {
		t.Fatal("known invisible special target survived")
	}
	facts = goalCompletionBaseline()
	policy = GoalCompletionPolicy{Targets: GoalTargetChokePoint}
	facts.ChokeArmySelf = goalBool(true)
	facts.Satisfied = goalBool(true)
	facts.ArmiesAtGoal = goalBool(true)
	got, err = AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(true) {
		t.Fatal("satisfied own choke-point armies at goal did not complete")
	}
}
func TestGoalCompletionUnknownCostAndEstimatedDiplomacyStayLabelled(t *testing.T) {
	policy := GoalCompletionPolicy{Actions: GoalActionInciteRevolution}
	facts := goalCompletionBaseline()
	facts.InciteCostAvailable = goalBool(false)
	got, err := AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got != diplomaticKnown(false) {
		t.Fatal("known unavailable incite calculation required fabricated cost")
	}
	facts.InciteCostAvailable = goalBool(true)
	got, err = AssessGoalCompletion(context.Background(), policy, facts)
	if err != nil || got.Known {
		t.Fatal("available incite calculation without its actual cost became known")
	}
	facts = goalCompletionBaseline()
	facts.Diplomacy = DiplomaticDecision{Value: true, Known: true, Estimated: true}
	got, err = AssessGoalCompletion(context.Background(), GoalCompletionPolicy{}, facts)
	if err != nil || got != facts.Diplomacy {
		t.Fatal("estimated own diplomatic decision lost confidence label")
	}
}
func TestGoalCompletionRejectsMalformedFactsMasksAndCancellation(t *testing.T) {
	for _, policy := range []GoalCompletionPolicy{{Targets: ^GoalTargetType(0)}, {Actions: ^GoalActionCheck(0)}, {OrderTarget: ^GoalOrderTarget(0)}, {GoldCost: -1}, {GoldCost: math.MaxInt32 + 1}} {
		if _, err := AssessGoalCompletion(context.Background(), policy, goalCompletionBaseline()); err == nil {
			t.Fatal("malformed goal policy admitted")
		}
	}
	facts := goalCompletionBaseline()
	facts.Invalid = GoalDecision{Value: true}
	if _, err := AssessGoalCompletion(context.Background(), GoalCompletionPolicy{}, facts); err == nil {
		t.Fatal("malformed unknown invalidity admitted")
	}
	if _, err := AssessGoalCompletion(nil, GoalCompletionPolicy{}, facts); err == nil {
		t.Fatal("nil context admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AssessGoalCompletion(ctx, GoalCompletionPolicy{}, facts); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled completion evaluation ran")
	}
}
