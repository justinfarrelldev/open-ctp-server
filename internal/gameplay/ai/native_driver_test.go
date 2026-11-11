package ai

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Authorized DTO policy tests only. This source/gateway supplies NO engine
// admission; actual work-CAS/locked factory still must accept the submission.
type nativeDriverInput struct {
	input       ControllerInput
	reads       int
	publicReads int
}

func (s *nativeDriverInput) Projection(context.Context, int64, string) ([]byte, error) {
	s.publicReads++
	return json.Marshal(s.input.Projection)
}
func (s *nativeDriverInput) ControllerInput(context.Context, int64, string) (ControllerInput, error) {
	s.reads++
	return s.input, nil
}

type nativeDriverGateway struct{ submitted []Submission }

func (g *nativeDriverGateway) Submit(_ context.Context, s Submission) (SubmissionResult, error) {
	g.submitted = append(g.submitted, s)
	return SubmissionResult{Revision: s.ExpectedRevision + 1}, nil
}

func TestDriverNativeParticipantUsesRealCountryProposalAndPrivateWorkNotHeuristics(t *testing.T) {
	in, program := nativeControllerInputFixture(t)
	in.NativeProfile = rules.NativeParticipantLifecycleVersion
	in.NativeProgram = program
	source := &nativeDriverInput{input: in}
	gateway := &nativeDriverGateway{}
	d := NewDriver(source, gateway, Config{ActionBudget: 1, CloseoutAfterAction: true})
	result, err := d.Drive(context.Background(), in.GameID, in.Projection.ViewerPlayerID, in.Projection.Revision)
	if err != nil || result.Commands != 1 || source.reads != 1 || source.publicReads != 0 || len(gateway.submitted) != 1 {
		t.Fatal("native proposal did not go through one private-input/ordinary submission", result, err, source.reads, gateway.submitted)
	}
	expected, err := PlanNativeParticipant(context.Background(), in, program)
	if err != nil {
		t.Fatal(err)
	}
	actual := gateway.submitted[0]
	if expected.Command == nil || actual.Type != expected.Command.Type || string(actual.Payload) != string(expected.Command.Payload) || actual.AI == nil || actual.CommandID != expected.CommandID || actual.IdempotencyKey != expected.CommandID || actual.ExpectedRevision != in.Projection.Revision {
		t.Fatal("native source callback was replaced with legacy heuristic or unbound work", actual, expected)
	}
	if actual.AI.ExpectedSequence != expected.Work.ExpectedSequence || actual.AI.ExpectedHash != expected.Work.ExpectedHash || actual.AI.Next.ContentHash != expected.Work.Next.ContentHash {
		t.Fatal("driver replaced original work CAS", actual.AI, expected.Work)
	}
}
func TestDriverNativeUnavailablePhaseNeverFallsBackToLegacyPassOrCloseout(t *testing.T) {
	in, program := nativeControllerInputFixture(t)
	in.NativeProfile = rules.NativeParticipantLifecycleVersion
	in.NativeProgram = program
	in.Projection.OwnNativeParticipant.Phase = engine.NativeParticipantPhaseMap
	source := &nativeDriverInput{input: in}
	gateway := &nativeDriverGateway{}
	d := NewDriver(source, gateway, Config{ActionBudget: 1, CloseoutAfterAction: true})
	result, err := d.Drive(context.Background(), in.GameID, in.Projection.ViewerPlayerID, in.Projection.Revision)
	if err != nil || result.Commands != 0 || len(gateway.submitted) != 0 || source.reads != 1 {
		t.Fatal("unavailable native source became heuristic/overall pass", result, err, gateway.submitted, source.reads)
	}
}

func TestDriverNativeReboundOrIncompletePrivateInputNeverSubmits(t *testing.T) {
	for _, kind := range []string{"game", "actor", "profile", "program", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			in, program := nativeControllerInputFixture(t)
			in.NativeProfile = rules.NativeParticipantLifecycleVersion
			in.NativeProgram = program
			gameID, actor := in.GameID, in.Projection.ViewerPlayerID
			ctx := context.Background()
			switch kind {
			case "game":
				in.GameID++
			case "actor":
				in.Projection.ViewerPlayerID = "foreign"
			case "profile":
				in.NativeProfile = "future"
			case "program":
				in.NativeProgram = nil
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			source := &nativeDriverInput{input: in}
			gateway := &nativeDriverGateway{}
			_, err := NewDriver(source, gateway, Config{ActionBudget: 1, CloseoutAfterAction: true}).Drive(ctx, gameID, actor, 0)
			if err == nil || len(gateway.submitted) != 0 {
				t.Fatal("invalid native private source fell back or submitted", kind, err, gateway.submitted)
			}
		})
	}
}

func TestDriverLegacyTypedInputKeepsExistingPolicyWithoutSecondProjectionRead(t *testing.T) {
	in, _ := nativeControllerInputFixture(t)
	in.Projection.OwnNativeParticipant = nil
	in.Projection.OwnNativeIdentity = nil
	expected, err := planProjection(in.Projection, in.Projection.ViewerPlayerID, nil)
	if err != nil {
		t.Fatal(err)
	}
	source := &nativeDriverInput{input: in}
	gateway := &nativeDriverGateway{}
	result, err := NewDriver(source, gateway, Config{ActionBudget: 1}).Drive(context.Background(), in.GameID, in.Projection.ViewerPlayerID, in.Projection.Revision)
	if err != nil || result.Commands != 1 || source.reads != 1 || source.publicReads != 0 || len(gateway.submitted) != 1 || gateway.submitted[0].AI != nil || gateway.submitted[0].Type != expected[0].Type || string(gateway.submitted[0].Payload) != string(expected[0].Payload) {
		t.Fatal("unselected typed-input driver changed ordinary policy or double-read projection", result, err, gateway.submitted)
	}
}
