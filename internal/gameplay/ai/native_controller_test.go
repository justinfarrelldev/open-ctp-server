package ai

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Source CtpAi::BeginTurn country order BEFORE NextStrategicState. The fixture
// is an authorized DTO test, not a claim it came from the actual constructor.
// Its old MILITARY58/100/Z policy must not be replaced by a fresh DEFENSE policy.
func nativeControllerInputFixture(t *testing.T) (ControllerInput, *rules.OriginalAIProgram) {
	t.Helper()
	state, program := earlyCadenceFixture(t)
	in := ownedRallyPassInput(t, state)
	initial, err := program.InitialStrategicPolicy("LEADER")
	if err != nil {
		t.Fatal(err)
	}
	identity := engine.NativePlayerIdentity{Version: engine.NativePlayerIdentityVersion, GameID: in.GameID, PlayerID: in.Projection.ViewerPlayerID, NationID: in.Projection.ViewerPlayerID, NativeIndex: 1, CreatedTurn: in.Projection.Turn, CivilizationID: "CIV", Gender: rules.NativeGenderFemale, PersonalityID: "LEADER", RulesHash: in.RulesHash, CatalogHash: in.CatalogHash}
	hash, err := engine.NativePlayerIdentityHash(identity)
	if err != nil {
		t.Fatal(err)
	}
	in.Projection.OwnNativeIdentity = &identity
	in.Projection.OwnNativeParticipant = &engine.NativeParticipantCursor{Version: rules.NativeParticipantLifecycleVersion, PlayerID: identity.PlayerID, NativeIdentityHash: hash, Genesis: engine.NativeParticipantGenesis{Turn: in.Projection.Turn, Revision: in.Projection.Revision, Sequence: in.EventSequence, InitialStrategy: initial}, Turn: in.Projection.Turn, Invocation: 1, Phase: engine.NativeParticipantPhaseBegin, CurrentStrategy: initial}
	return in, program
}
func TestNativeControllerCountryUsesActualCanonicalCursorNotPrivateStrategicBrain(t *testing.T) {
	in, program := nativeControllerInputFixture(t)
	step, err := PlanNativeParticipant(context.Background(), in, program)
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandSetGovernment || step.Work == nil {
		t.Fatal("actual source first country callback", step, err)
	}
	if step.Work.ExpectedSequence != 0 || step.Work.Next.Sequence != 1 || string(step.Work.Next.Data) != `{"schema":"ctp2-2003-ai-controller-v1"}` {
		t.Fatal("source progress invented competing private phase authority", step.Work)
	}
	in.Projection.OwnNativeParticipant.Phase = engine.NativeParticipantPhasePublicWorks
	step, err = PlanNativeParticipant(context.Background(), in, program)
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandSetPublicWorksRate || string(step.Command.Payload) != `{"public_works_percent":58}` {
		t.Fatal("canonical callback was ignored", step, err)
	}
	in.Projection.OwnNativeParticipant.Phase = engine.NativeParticipantPhaseMap
	step, err = PlanNativeParticipant(context.Background(), in, program)
	if err != nil || step.Command != nil || step.Work != nil || step.BlockedPhase != engine.NativeParticipantPhaseMap {
		t.Fatal("unfinished later phases became bookkeeping PASS/heuristic", step, err)
	}
	root := map[string]json.RawMessage{"schema": json.RawMessage(`"ctp2-2003-ai-controller-v1"`), strategicCheckpointWorkKey: json.RawMessage(`{}`)}
	raw, _ := json.Marshal(root)
	work, err := engine.NewAIPlayerWork(in.Projection.ViewerPlayerID, in.Projection.Turn, 1, raw)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &work
	if _, err := PlanNativeParticipant(context.Background(), in, program); err == nil {
		t.Fatal("native canonical authority coexisted with old private strategic brain")
	}
}
func TestNativeControllerCountryRejectsForeignBirthPendingAndUnpinnedInputs(t *testing.T) {
	for _, kind := range []string{"identity", "catalog", "birth", "pending", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			in, program := nativeControllerInputFixture(t)
			ctx := context.Background()
			switch kind {
			case "identity":
				in.Projection.OwnNativeIdentity.PlayerID = "foreign"
			case "catalog":
				in.CatalogHash = "foreign"
			case "birth":
				in.Projection.OwnNativeParticipant.Genesis.InitialStrategy.Base = "forged"
			case "pending":
				in.Projection.OwnNativeParticipant.Pending = &engine.NativeParticipantPending{CommandID: "accepted-queued"}
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			step, err := PlanNativeParticipant(ctx, in, program)
			if kind == "pending" {
				if err != nil || step.Command != nil || step.Work != nil {
					t.Fatal("queued intent repeated or treated as body", step, err)
				}
			} else if err == nil {
				t.Fatal("untrusted native input admitted", kind)
			}
		})
	}
}

func TestWorldUnionResolutionProposalUsesOriginalWork(t *testing.T) {
	in, p := nativeControllerInputFixture(t)
	in.NativeSourceEventsVersion = rules.NativeSourceEventsVersion
	in.Projection.OwnNativeParticipant.Phase = engine.NativeParticipantPhaseMap
	in.SourceCallback = &engine.NativeSourceCallbackReference{EventKind: engine.NativeSourceEventBeginTurn, Callback: engine.NativeSourceCallbackDiplomatWorldUnion, EventSerial: 1, FrameGeneration: 2}
	step, err := PlanNativeParticipant(context.Background(), in, p)
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandResolveWorldUnion || string(step.Command.Payload) != "{}" || step.Work == nil || step.Work.ExpectedSequence != 0 || step.Work.Next.Sequence != 1 {
		t.Fatal(step, err)
	}
}
