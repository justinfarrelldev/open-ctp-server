package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeConstructorRepin(t *testing.T, state State, edit func(*rules.RuntimeRules)) State {
	t.Helper()
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	edit(&runtime)
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = raw, hash
	control := *state.AIControl
	control.RulesHash = hash
	state.AIControl = &control
	return state
}

func TestNativeParticipantConstructorPreservesGovernment1SliderThenSourceScanAndNoEligibleChronology(t *testing.T) {
	for _, noEligible := range []bool{false, true} {
		state := nativeConstructorRepin(t, nativeParticipantConstructorFixture(t), func(runtime *rules.RuntimeRules) {
			for i := range runtime.Governments {
				if runtime.Governments[i].ID == "B_TYRANNY" || noEligible {
					runtime.Governments[i].EnableAdvanceID = "B"
				}
			}
		})
		next, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman})
		if err != nil {
			t.Fatal(err)
		}
		want, science := "A_REPUBLIC", 70
		if noEligible {
			want, science = "Z_ANARCHY", 50
		}
		nation := next.Nations[0]
		if nation.GovernmentID != want || *nation.SciencePercent != science || *nation.Workday != 1 || *nation.Wages != -1 || nation.Readiness != "war" {
			t.Fatal("InitPlayer government/sliders/tax chronology changed", nation)
		}
	}
}

func TestNativeParticipantConstructorLaterAgeLastAcquisitionAndUnrepresentableScienceRollback(t *testing.T) {
	state := nativeConstructorRepin(t, nativeParticipantConstructorFixture(t), func(runtime *rules.RuntimeRules) {
		runtime.Ages = append(runtime.Ages, rules.RuntimeAgeDefinition{ID: "TWO", Index: 1})
		runtime.StartAgeID, runtime.EndAgeID = "TWO", "TWO"
	})
	next, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman})
	if err != nil {
		t.Fatal(err)
	}
	// GiveAdvance(CAUSE_SCI_INITIAL) follows SOURCE DB order, then the source
	// constructor resets m_age=0. No first-age chances or offering pruning run.
	if next.RetailRNG.Calls != 1 || len(next.Nations[0].Advances) != 4 || *next.Nations[0].ResearchOffers.LastAdvanceID != "D" || next.Nations[0].CurrentAgeID != "ONE" || next.Nations[0].ResearchTargetID != "" {
		t.Fatal("later-age source constructor chronology", next.Nations[0])
	}
	state = nativeConstructorRepin(t, nativeParticipantConstructorFixture(t), func(runtime *rules.RuntimeRules) {
		for i := range runtime.Governments {
			if runtime.Governments[i].ID == "B_TYRANNY" {
				runtime.Governments[i].Fiscal.MaxScienceRate = .333
			}
		}
	})
	before := *state.RetailRNG
	if _, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman}); err == nil {
		t.Fatal("rounded source science fraction")
	}
	if before != *state.RetailRNG || len(state.Nations) != 0 {
		t.Fatal("failed source constructor published draws/nation")
	}
}

func TestNativeParticipantConstructorDoesNotAcceptCallerChosenSourceSlot(t *testing.T) {
	state := nativeParticipantConstructorFixture(t)
	if _, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 27, Controller: ControllerHuman}); err == nil {
		t.Fatal("caller selected fabricated source construction index27 before source index1")
	}
}

func TestNativeParticipantConstructorCannotFallbackToUnselectedOrdinaryDifficulty(t *testing.T) {
	state := nativeParticipantConstructorFixture(t)
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	runtime.StartingAdvances.Difficulties[0].Effects = nil
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = raw, hash
	control := *state.AIControl
	control.RulesHash = hash
	state.AIControl = &control
	if _, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", NativeIndex: 1, Controller: ControllerHuman, CivilizationID: "CIV"}); err == nil {
		t.Fatal("native constructor accepted missing shared ordinary difficulty policy")
	}
}
