package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

// Public typed reference data is NOT an engine-origin admission seal. This is
// an admission boundary test, not a source callback/body execution fixture.
func TestNativeParticipantCallbackAdmissionRejectsCallerReferenceData(t *testing.T) {
	request := NativeParticipantProgressRequest{SourceCallback: &NativeSourceCallbackReference{Version: "ctp2-source-event-frontier-v1", Actor: "actor", Callback: NativeSourceCallbackDiplomatMotivations}}
	if _, err := NewNativeParticipantCallbackAdmission(request); err == nil {
		t.Fatal("caller metadata minted source body admission")
	}
}

// Genuine ctor0 -> queued Begin1 -> actual event entry; no forged callback kind
// or fabricated completed PlayerBegin. These are provenance checks ONLY.
func nativeCallbackAdmissionBirth(t *testing.T) State {
	t.Helper()
	state := nativeParticipantLifecycleFixture(t)
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativeTurnLifecycleVersion = rules.NativeTurnLifecycleVersion
	runtime.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	runtime.NativeSourceEventsVersion = rules.NativeSourceEventsVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash, state.AIControl.RulesHash = raw, hash, hash
	state.Tiles = []Tile{{ID: "home", Terrain: TerrainPlains}}
	state, err = ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "robot", NationID: "nation-robot", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerAI, Gender: rules.NativeGenderFemale})
	if err != nil {
		t.Fatal(err)
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeDiplomaticGenesis(&state, program); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativePhysicalOrder(&state); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeSourceTurn(&state); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeSourceEvents(&state); err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(&state); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestNativeParticipantCallbackAdmissionChecksActualOriginAndEveryReferenceField(t *testing.T) {
	for _, kind := range []string{"valid", "actor", "round", "generation", "callback", "request", "state", "cas"} {
		t.Run(kind, func(t *testing.T) {
			state := nativeCallbackAdmissionBirth(t)
			runtime, err := runtimeRulesForState(state)
			if err != nil {
				t.Fatal(err)
			}
			command := nativeProgressCommand(t, state)
			calls := 0
			sources := fixtureSources()
			sources.PrepareNativeParticipantProgress = func(actual State, request NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
				calls++
				if actual.NativeSourceTurn.Generation != state.NativeSourceTurn.Generation {
					t.Fatal("factory did not receive actual snapshot")
				}
				switch kind {
				case "actor":
					request.SourceCallback.Actor = "foreign"
				case "round":
					request.SourceCallback.PlayerRound++
				case "generation":
					request.SourceCallback.FrameGeneration++
				case "callback":
					request.SourceCallback.Callback = NativeSourceCallbackDiplomatAttributes
				case "request":
					request.Command.ID = "changed"
				case "state":
					request.origin.state.NativeSourcePreflight = true
				}
				return NewNativeParticipantCallbackAdmission(request)
			}
			if kind == "cas" {
				command.AI.ExpectedSequence = 7
			}
			if kind == "cas" {
				if _, _, _, err := ApplyContext(context.Background(), state, command, state.Rules, sources); err == nil || calls != 0 {
					t.Fatal("factory ran before original CAS", err, calls)
				}
				return
			}
			// prepareNativeParticipantProgress is tested separately from body execution;
			// the trusted policy factory must STILL reexecute real callback semantics.
			admission, err := prepareNativeParticipantProgress(state, command, runtime, sources)
			if (err == nil) != (kind == "valid") {
				t.Fatal(kind, admission, err)
			}
			if kind == "valid" {
				next, err := canonicalClone(state)
				if err != nil {
					t.Fatal(err)
				}
				if err := applyNativeParticipantPureProgress(&next, admission); err != nil {
					t.Fatal(err)
				}
				next.NativeSourcePreflight = true
				if err := applyNativeParticipantPureProgress(&next, admission); err == nil {
					t.Fatal("probe accepted stale source body admission")
				}
			}
		})
	}
}
