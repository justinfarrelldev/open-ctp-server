package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeParticipantStep carries only a real source-selected ordinary command.
// BlockedPhase never means completion or permission to fall back to heuristics.
// Canonical lifecycle/retained policy remains exclusively in OwnNativeParticipant.
type NativeParticipantStep struct {
	Command      *Candidate
	CommandID    string
	Work         *engine.AIWorkTransition
	BlockedPhase engine.NativeParticipantPhase
	completed    []engine.NativeParticipantPhase
}

// One real source-selected body per drive. A native country callback is not an
// ordinary legacy action followed by PASS; its actual source dispatcher owns the
// next callback/phase. Inputs and proposals grant no engine/work/factory authority.
func (d *Driver) driveNativeParticipant(ctx context.Context, gameID int64, actor string, in ControllerInput) (Result, error) {
	if in.GameID != gameID || in.Projection.ViewerPlayerID != actor || in.NativeProfile != rules.NativeParticipantLifecycleVersion || in.NativeProgram == nil {
		return Result{}, fmt.Errorf("native driver controller input is unavailable or rebound")
	}
	step, err := PlanNativeParticipant(ctx, in, in.NativeProgram)
	if err != nil {
		return Result{}, err
	}
	result := Result{Revision: in.Projection.Revision}
	if step.Command == nil {
		// Unknown/unfinished or pending work is NOT overall source completion.
		// No synthetic no-op work, heuristic fallback or closeout is submitted.
		return result, nil
	}
	if step.Work == nil || step.CommandID == "" {
		return Result{}, fmt.Errorf("native driver proposal lacks original work transition")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	request := Submission{GameID: gameID, ActorPlayerID: actor, ExpectedRevision: in.Projection.Revision, CommandID: step.CommandID, IdempotencyKey: step.CommandID, Type: step.Command.Type, Payload: append(json.RawMessage(nil), step.Command.Payload...), AI: step.Work}
	submitted, err := d.gateway.Submit(ctx, request)
	if err != nil {
		return Result{}, err
	}
	d.observeSubmission(request)
	result.Commands, result.Revision, result.Replayed = 1, submitted.Revision, submitted.Replayed
	if submitted.Terminal {
		return result, ErrTerminal
	}
	return result, nil
}

func nativeParticipantPolicy(ctx context.Context, in ControllerInput, program *rules.OriginalAIProgram) (earlyCadencePolicy, error) {
	var zero earlyCadencePolicy
	if err := validateEarlyCadenceInput(ctx, in, program); err != nil {
		return zero, err
	}
	cursor, identity := in.Projection.OwnNativeParticipant, in.Projection.OwnNativeIdentity
	if cursor == nil || identity == nil || cursor.Version != rules.NativeParticipantLifecycleVersion || identity.PlayerID != in.Projection.ViewerPlayerID || identity.GameID != in.GameID || identity.RulesHash != in.RulesHash || identity.CatalogHash != in.CatalogHash || cursor.PlayerID != identity.PlayerID || cursor.Genesis.Turn != identity.CreatedTurn || cursor.Genesis.Turn < 1 || cursor.Genesis.Turn > in.Projection.Turn || cursor.Genesis.Revision < 0 || cursor.Genesis.Revision > in.Projection.Revision || cursor.Genesis.Sequence < 0 || cursor.Genesis.Sequence > in.EventSequence || cursor.Turn != cursor.Genesis.Turn || cursor.Invocation != 1 {
		return zero, fmt.Errorf("native controller requires actual owned source birth/cursor")
	}
	hash, err := engine.NativePlayerIdentityHash(*identity)
	if err != nil || hash != cursor.NativeIdentityHash {
		return zero, fmt.Errorf("native controller actual birth identity rebound")
	}
	initial, err := program.InitialStrategicPolicy(identity.PersonalityID)
	if err != nil {
		return zero, err
	}
	if !reflect.DeepEqual(initial, cursor.Genesis.InitialStrategy) || !reflect.DeepEqual(cursor.CurrentStrategy, initial) {
		return zero, fmt.Errorf("native country cursor constructor/retained policy changed")
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return zero, err
	}
	if _, present := root[strategicCheckpointWorkKey]; present {
		return zero, fmt.Errorf("native canonical source cursor cannot import private strategic authority")
	}
	return compileEarlyCadencePolicy(ctx, program, RetainedOriginalStrategicPolicy{PersonalityID: identity.PersonalityID, Composition: cursor.CurrentStrategy})
}

// PlanNativeParticipant currently executes the audited four inline country
// callbacks. Map/diplomatic/event/governor consumers cannot be silently skipped;
// their unfinished boundary returns no command, Work or overall PASS.
func PlanNativeParticipant(ctx context.Context, in ControllerInput, program *rules.OriginalAIProgram) (NativeParticipantStep, error) {
	var zero NativeParticipantStep
	policy, err := nativeParticipantPolicy(ctx, in, program)
	if err != nil {
		return zero, err
	}
	cursor := in.Projection.OwnNativeParticipant
	step := NativeParticipantStep{BlockedPhase: cursor.Phase}
	if cursor.Pending != nil || cursor.Turn != in.Projection.Turn {
		return step, nil
	}
	phases := []engine.NativeParticipantPhase{engine.NativeParticipantPhaseBegin, engine.NativeParticipantPhaseGovernment, engine.NativeParticipantPhasePublicWorks, engine.NativeParticipantPhaseScience, engine.NativeParticipantPhaseResearch, engine.NativeParticipantPhaseMap}
	start := -1
	for i, p := range phases {
		if p == cursor.Phase {
			start = i
			break
		}
	}
	if start < 0 {
		return zero, fmt.Errorf("unsupported native canonical source phase")
	}
	for _, phase := range phases[start:] {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		step.BlockedPhase = phase
		if phase == engine.NativeParticipantPhaseMap {
			return step, nil
		}
		if phase == engine.NativeParticipantPhaseBegin {
			step.completed = append(step.completed, phase)
			continue
		}
		var known bool
		var command *Candidate
		switch phase {
		case engine.NativeParticipantPhaseGovernment:
			decision, e := PlanOwnedGovernment(ctx, in, &OriginalGovernmentPolicy{hash: in.CatalogHash, order: policy.Government})
			known, command, err = decision.Known, decision.Command, e
		case engine.NativeParticipantPhasePublicWorks:
			known, command, err = planEarlyCadenceFiscal(ctx, in, EarlyCadencePublicWorks, policy)
		case engine.NativeParticipantPhaseScience:
			known, command, err = planEarlyCadenceFiscal(ctx, in, EarlyCadenceScience, policy)
		case engine.NativeParticipantPhaseResearch:
			decision, e := PlanOwnedResearch(ctx, in, &OriginalResearchPolicy{hash: in.CatalogHash, personalityID: in.Projection.OwnNativeIdentity.PersonalityID, order: policy.Research, trust: policy.Trust})
			known, command, err = decision.Known, decision.Command, e
		}
		if err != nil {
			return zero, err
		}
		if !known {
			return step, nil
		}
		if command != nil {
			root, err := controllerWorkRoot(ctx, in)
			if err != nil {
				return zero, err
			}
			work, err := prepareControllerRootWork(in, root)
			if err != nil {
				return zero, err
			}
			step.Command, step.Work = command, work
			step.CommandID = fmt.Sprintf("native-country:%s:%d:%d:%d:%d:%s", cursor.NativeIdentityHash, cursor.Invocation, cursor.Turn, in.Projection.Revision, in.EventSequence, phase)
			return step, nil
		}
		step.completed = append(step.completed, phase)
	}
	return step, nil
}

// NewNativeParticipantProgressFactory closes over the SAME prepared authorized
// old projection/program used by the locked command gateway. No canonical state,
// preexecuted trial, caller phase list or next-cursor enters this semantic check.
func NewNativeParticipantProgressFactory(ctx context.Context, in ControllerInput, program *rules.OriginalAIProgram) func(engine.NativeParticipantProgressRequest) (*engine.NativeParticipantProgressAdmission, error) {
	return func(request engine.NativeParticipantProgressRequest) (*engine.NativeParticipantProgressAdmission, error) {
		if ctx == nil {
			return nil, fmt.Errorf("native source factory requires context")
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if request.GameID != in.GameID || request.RulesHash != in.RulesHash || request.CatalogHash != in.CatalogHash || request.Revision != in.Projection.Revision || request.Sequence != in.EventSequence || request.Turn != in.Projection.Turn || !reflect.DeepEqual(&request.Cursor, in.Projection.OwnNativeParticipant) || !reflect.DeepEqual(request.OldWork, in.Work) {
			return nil, fmt.Errorf("native factory lost actual locked old observation/frontier")
		}
		if in.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
			if request.SourceCallback == nil || in.SourceCallback == nil || !reflect.DeepEqual(request.SourceCallback, in.SourceCallback) {
				return nil, fmt.Errorf("native factory lost actual current callback")
			}
		} else if request.SourceCallback != nil || in.SourceCallback != nil || in.NativeSourceEventsVersion != "" {
			return nil, fmt.Errorf("native factory source selector/reference mismatch")
		}
		step, err := PlanNativeParticipant(ctx, in, program)
		if err != nil {
			return nil, err
		}
		if step.Command == nil || step.Work == nil {
			return nil, fmt.Errorf("native source callback has no current real body")
		}
		expected, err := engine.NormalizeAIEvidencePayload(step.Command.Type, step.Command.Payload)
		if err != nil {
			return nil, err
		}
		actual, err := engine.NormalizeAIEvidencePayload(request.Command.Type, request.Command.Payload)
		if err != nil {
			return nil, err
		}
		if request.Command.Type != step.Command.Type || request.Command.ID != step.CommandID || request.Command.IdempotencyKey != step.CommandID || !bytes.Equal(actual, expected) || !reflect.DeepEqual(request.ProposedWork, &step.Work.Next) || !reflect.DeepEqual(request.Command.AI, step.Work) {
			return nil, fmt.Errorf("native submitted body/work differs from recomputed source choice")
		}
		return engine.NewNativeParticipantProgressAdmission(request, step.completed)
	}
}
