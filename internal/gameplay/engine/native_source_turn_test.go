package engine

import (
	"bytes"
	"context"
	"math"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSourceTurnFixture(t *testing.T, mode string) State {
	t.Helper()
	state := nativeParticipantLifecycleFixture(t)
	runtime := mustNativeBirthRuntime(t, state)
	runtime.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	runtime.NativeTurnLifecycleVersion = rules.NativeTurnLifecycleVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash, state.AIControl.RulesHash = raw, hash, hash
	state.Phase.Mode = mode
	state.Tiles = []Tile{{ID: "t0", X: 0, Terrain: TerrainPlains, Open: true}, {ID: "t1", X: 1, Terrain: TerrainPlains, Open: true}, {ID: "t2", X: 2, Terrain: TerrainPlains, Open: true}}
	for i, actor := range []string{"zzz", "aaa"} {
		state, err = ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: actor, NationID: "nation-" + actor, CivilizationID: "CIV", NativeIndex: i + 1, Controller: ControllerHuman})
		if err != nil {
			t.Fatal(err)
		}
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
	state.Units = []Unit{{ID: "mover", OwnerID: "zzz", TileID: "t0", Domain: DomainLand, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10}}
	if err := NativePhysicalUnitAppended(&state, "mover"); err != nil {
		t.Fatal(err)
	}
	return state
}
func TestNativeSourceFrameFreshActualActorOpaqueScopeRestartAndLegacy(t *testing.T) {
	state := nativeSourceTurnFixture(t, turns.ModeSequential)
	frame, err := CurrentNativeSourceExecutionFrame(state)
	if err != nil || frame.Turn() != 1 || frame.Stage() != NativeSourceStagePlayerBegin || frame.Actor() != "zzz" {
		t.Fatal("initial frame did not come from actual first native participant", frame, err)
	}
	if err := ValidateNativeSourceExecutionFrame(state, frame, NativeSourceStagePlayerBegin, "zzz"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateNativeSourceExecutionFrame(state, NativeSourceExecutionFrame{}, NativeSourceStagePlayerBegin, "zzz"); err == nil {
		t.Fatal("caller constructed an execution frame")
	}
	if err := ValidateNativeSourceExecutionFrame(state, frame, NativeSourceStagePhysicalResolution, "zzz"); err == nil {
		t.Fatal("initial player-begin granted physical execution")
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateNativeSourceExecutionFrame(loaded, frame, NativeSourceStagePlayerBegin, "zzz"); err != nil {
		t.Fatal("actual same snapshot restart changed frame", err)
	}
	legacy := fixtureState()
	before, _ := CanonicalStateJSON(legacy)
	if _, err := CurrentNativeSourceExecutionFrame(legacy); err == nil {
		t.Fatal("old nil source frame backfilled")
	}
	after, _ := CanonicalStateJSON(legacy)
	if !bytes.Equal(before, after) || bytes.Contains(after, []byte("native_source_turn")) {
		t.Fatal("legacy acquired source lifecycle")
	}
}

// Source GameEventManager drains queued physical callbacks before the next real
// player BeginTurn. Existing SIM/hybrid policy increments Turn BEFORE replay.
// The new canonical source adapter must KEEP the real old turn for actual body
// trials/journals, not replace event timestamps from intent.CreatedTurn.
func TestNativeSourceResolverActualOldTurnThroughQueuedPhysicalTrial(t *testing.T) {
	for _, mode := range []string{turns.ModeSimultaneous, turns.ModeHybrid} {
		t.Run(mode, func(t *testing.T) {
			state := nativeSourceTurnFixture(t, mode)
			policy, err := turns.New(mode, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			resolver := state.AsTurnPolicyState()
			command := Command{SchemaVersion: CommandSchemaV1, ID: "real-physical", ActorPlayerID: "zzz", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"mover","path":["t1"]}`)}
			resolver, _, err = policy.Apply(resolver, policyEnvelope(command, 1), time.Unix(100, 0))
			if err != nil {
				t.Fatal(err)
			}
			resolver, _, err = policy.Apply(resolver, turns.Command{Kind: turns.CommandEarlyEnd, ActorID: "zzz"}, time.Unix(100, 0))
			if err != nil {
				t.Fatal(err)
			}
			resolved, outcome, err := policy.Apply(resolver, turns.Command{Kind: turns.CommandEarlyEnd, ActorID: "aaa"}, time.Unix(100, 0))
			if err != nil || !outcome.Resolved || resolved.Turn != 2 {
				t.Fatal("fixture did not exercise real early turn advance", resolved, outcome, err)
			}
			next, err := withNativeSourceResolvedPolicy(state, resolved, true)
			if err != nil {
				t.Fatal(err)
			}
			if next.Phase.Turn != 1 {
				t.Fatal("actual physical replay inherited future source year", next.Phase.Turn)
			}
			next.Phase.ResolutionLocked = true
			body, err := decodeQueuedCommand(outcome.ResolvedCommands[0])
			if err != nil {
				t.Fatal(err)
			}
			sources := fixtureSources()
			sources.context = context.Background()
			trial, _, _, err := planningCommandTrial(next, body, mustNativeBirthRuntime(t, next), sources)
			if err != nil {
				t.Fatal(err)
			}
			frame, err := CurrentNativeSourceExecutionFrame(trial)
			if err != nil || frame.Turn() != 1 || frame.Stage() != NativeSourceStagePhysicalResolution || frame.Actor() != "zzz" || trial.Units[0].TileID != "t1" {
				t.Fatal("actual body/frame did not use old source turn", frame, err)
			}
			if err := ValidateNativeSourceExecutionFrame(trial, frame, NativeSourceStagePhysicalResolution, "zzz"); err != nil {
				t.Fatal(err)
			}
			if err := enterNativeSourceFrame(&trial, NativeSourceStagePhysicalOutcomes, "zzz"); err != nil {
				t.Fatal(err)
			}
			if err := ValidateNativeSourceExecutionFrame(trial, frame, NativeSourceStagePhysicalResolution, "zzz"); err == nil {
				t.Fatal("old physical frame survived actual stage transition")
			}
		})
	}
}
func TestNativeSourceFrameGenerationOverflowAndCanceledApplyPublishNothing(t *testing.T) {
	state := nativeSourceTurnFixture(t, turns.ModeSequential)
	state.NativeSourceTurn.Generation = math.MaxUint64
	command := Command{SchemaVersion: CommandSchemaV1, ID: "overflow", ActorPlayerID: "zzz", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"mover","path":["t1"]}`)}
	before, _ := CanonicalStateJSON(state)
	sources := fixtureSources()
	if _, _, _, err := ApplyContext(context.Background(), state, command, state.Rules, sources); err == nil {
		t.Fatal("source generation wrapped/reused")
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) || sources.IDs.(*sequenceIDs).next != 0 {
		t.Fatal("failed source frame emitted state/ID/RNG")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, err := ApplyContext(ctx, state, command, state.Rules, sources); err != context.Canceled {
		t.Fatal("actual engine context ignored", err)
	}
}
