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
	Command           *Candidate
	CommandID         string
	Work              *engine.AIWorkTransition
	BlockedPhase      engine.NativeParticipantPhase
	SourceDisposition engine.NativeParticipantPolicyDisposition `json:"-"`
	completed         []engine.NativeParticipantPhase
}

// One real source-selected body per drive. A native country callback is not an
// ordinary legacy action followed by PASS; its actual source dispatcher owns the
// next callback/phase. Inputs and proposals grant no engine/work/factory authority.
func (d *Driver) driveNativeParticipant(ctx context.Context, gameID int64, actor string, in ControllerInput) (Result, error) {
	if in.GameID != gameID || in.Projection.ViewerPlayerID != actor || in.NativeProfile != rules.NativeParticipantLifecycleVersion || in.NativeProgram == nil {
		return Result{}, fmt.Errorf("native driver controller input is unavailable or rebound")
	}
	if in.NativeProposalWaiting && in.NativeProposalResponseTask == nil && in.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && in.SourceCallback == nil {
		return Result{Revision: in.Projection.Revision}, nil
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
	return nativePolicyAfterCadenceValidation(ctx, nativePolicyOwner{
		ControllerIdentity: in.Identity(), Version: in.Version, Work: in.Work, Turn: in.Projection.Turn, Revision: in.Projection.Revision, EventSequence: in.EventSequence,
		Cursor: in.Projection.OwnNativeParticipant, Birth: in.Projection.OwnNativeIdentity, DiplomaticParticipant: in.Projection.OwnNativeDiplomaticParticipant,
		NativeSourceEventsVersion: in.NativeSourceEventsVersion, SourceCallback: in.SourceCallback}, program)
}

type nativePolicyOwner struct {
	ControllerIdentity
	Version, NativeSourceEventsVersion string
	Work                               *engine.AIPlayerWork
	Turn                               int
	Revision, EventSequence            int64
	Cursor                             *engine.NativeParticipantCursor
	Birth                              *engine.NativePlayerIdentity
	DiplomaticParticipant              *engine.NativeDiplomaticParticipant
	SourceCallback                     *engine.NativeSourceCallbackReference
}

func nativePolicyAfterCadenceValidation(ctx context.Context, in nativePolicyOwner, program *rules.OriginalAIProgram) (earlyCadencePolicy, error) {
	var zero earlyCadencePolicy
	cursor, identity := in.Cursor, in.Birth
	if cursor == nil || identity == nil || cursor.Version != rules.NativeParticipantLifecycleVersion || identity.PlayerID != in.PlayerID || identity.GameID != in.GameID || identity.RulesHash != in.RulesHash || identity.CatalogHash != in.AIHash || cursor.PlayerID != identity.PlayerID || cursor.Genesis.Turn != identity.CreatedTurn || cursor.Genesis.Turn < 1 || cursor.Genesis.Turn > in.Turn || cursor.Genesis.Revision < 0 || cursor.Genesis.Revision > in.Revision || cursor.Genesis.Sequence < 0 || cursor.Genesis.Sequence > in.EventSequence || !nativeControllerInvocationMatches(in) {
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
	if !reflect.DeepEqual(initial, cursor.Genesis.InitialStrategy) {
		return zero, fmt.Errorf("native country cursor constructor policy changed")
	}
	if err := validateOwnedNativeRetainedPolicy(in, program, initial); err != nil {
		return zero, err
	}
	root, err := controllerActorWorkRoot(ctx, in.ControllerIdentity, in.Version, in.Work, in.Turn)
	if err != nil {
		return zero, err
	}
	if _, present := root[strategicCheckpointWorkKey]; present {
		return zero, fmt.Errorf("native canonical source cursor cannot import private strategic authority")
	}
	if in.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && in.SourceCallback != nil {
		switch in.SourceCallback.Callback {
		case engine.NativeSourceCallbackNewProposal, engine.NativeSourceCallbackRejectProposal, engine.NativeSourceCallbackDiplomaticSelect, engine.NativeSourceCallbackDiplomatWorldUnion:
			return zero, nil // Neither a diplomatic response nor a mechanical victory reads fiscal choices.
		}
	}
	if in.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && in.SourceCallback != nil && in.SourceCallback.EventKind == engine.NativeSourceEventProcessMatches && in.SourceCallback.Callback == engine.NativeSourceCallbackMatchResources {
		// An independently admitted physical task does not read tax/research/
		// government choices. Retained birth/strategy/work validation above is
		// still required; task data itself is neither a callback nor a body grant.
		return zero, nil
	}
	if in.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && in.SourceCallback != nil && in.SourceCallback.EventKind == engine.NativeSourceEventEndTurn && in.SourceCallback.Callback == engine.NativeSourceCallbackPlayerEnd {
		// The actual Director closeout has no tax/research/government reads.
		// Do not require unrelated early-country getters in a later strategy.
		return zero, nil
	}
	return compileEarlyCadencePolicy(ctx, program, RetainedOriginalStrategicPolicy{PersonalityID: identity.PersonalityID, Composition: cursor.CurrentStrategy})
}

// PlanNativeParticipant currently executes the audited four inline country
// callbacks. Map/diplomatic/event/governor consumers cannot be silently skipped;
// their unfinished boundary returns no command, Work or overall PASS.
func PlanNativeParticipant(ctx context.Context, in ControllerInput, program *rules.OriginalAIProgram) (NativeParticipantStep, error) {
	if in.NativeProposalResponseTask != nil {
		return planNativeSourceProposalResponse(ctx, in, in.NativeProposalResponseTask)
	}
	var zero NativeParticipantStep
	policy, err := nativeParticipantPolicy(ctx, in, program)
	if err != nil {
		return zero, err
	}
	if in.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		if in.SourceCallback != nil {
			switch in.SourceCallback.Callback {
			case engine.NativeSourceCallbackMatchResources:
				if in.NativeRefuelOpportunity != nil {
					return planNativeSourceRefuelOpportunity(ctx, in, in.NativeRefuelOpportunity)
				}
				if in.NativeBombardOpportunity != nil {
					return planNativeSourceBombardOpportunity(ctx, in, in.NativeBombardOpportunity)
				}
				if o := in.NativeStrategicOpportunity; o != nil {
					return planStrategicOpportunity(ctx, in, o)
				}
				return planNativeSourceMatchingTask(ctx, in, program, in.NativeMatchingTask)
			case engine.NativeSourceCallbackNewProposal, engine.NativeSourceCallbackRejectProposal:
				return planNativeSourceProposalTask(ctx, in, in.NativeProposalTask)
			}
		}
		return planNativeCountryCallback(ctx, in, program, policy)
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
			work, err := prepareNativeCommandWork(in, root)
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
		result, err := PlanNativeParticipantFactoryResult(ctx, in, program, request)
		if err != nil {
			return nil, err
		}
		return result.Admission()
	}
}

// PlanNativeParticipantFactoryResult leaves ordinary policy data unadmitted.
// The engine checks it against the live frame after the chooser returns.
func PlanNativeParticipantFactoryResult(ctx context.Context, in ControllerInput, program *rules.OriginalAIProgram, request engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
	if ctx == nil {
		return nil, fmt.Errorf("native source factory requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if request.GameID != in.GameID || request.RulesHash != in.RulesHash || request.CatalogHash != in.CatalogHash || request.Revision != in.Projection.Revision || request.Sequence != in.EventSequence || request.Turn != in.Projection.Turn || !reflect.DeepEqual(&request.Cursor, in.Projection.OwnNativeParticipant) || !reflect.DeepEqual(request.OldWork, in.Work) {
		return nil, fmt.Errorf("native factory lost actual locked old observation/frontier")
	}
	if in.NativeProposalResponseTask != nil {
		task, err := request.NativeSourceProposalResponseTask(ctx)
		if err != nil {
			return nil, err
		}
		if !reflect.DeepEqual(task, in.NativeProposalResponseTask) {
			return nil, fmt.Errorf("native receiver input differs from sealed Shown task")
		}
		step, err := planNativeSourceProposalResponse(ctx, in, task)
		if err != nil {
			return nil, err
		}
		return engine.NativePreparedPolicyResult(engine.NewNativeSourceProposalResponseAdmission(request, engine.NativeParticipantPolicyBody{Type: step.Command.Type, Payload: step.Command.Payload, CommandID: step.CommandID, Work: step.Work}))
	}
	if in.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		if request.SourceCallback == nil || in.SourceCallback == nil || !reflect.DeepEqual(request.SourceCallback, in.SourceCallback) {
			return nil, fmt.Errorf("native factory lost actual current callback")
		}
	} else if request.SourceCallback != nil || in.SourceCallback != nil || in.NativeSourceEventsVersion != "" {
		return nil, fmt.Errorf("native factory source selector/reference mismatch")
	}
	if in.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		if in.SourceCallback.Callback == engine.NativeSourceCallbackMapAnalysis {
			analysis, err := produceNativeSourceMap(ctx, in, *in.SourceCallback)
			if err != nil {
				return nil, err
			}
			return engine.NativePreparedPolicyResult(engine.NewNativeParticipantMapAdmission(request, analysis))
		}
		var step NativeParticipantStep
		var err error
		if in.SourceCallback.Callback == engine.NativeSourceCallbackMatchResources {
			if in.NativeRefuelOpportunity != nil {
				var offer *engine.NativeSourceRefuelOpportunity
				offer, err = request.NativeSourceRefuelOpportunity()
				if err == nil && !reflect.DeepEqual(offer, in.NativeRefuelOpportunity) {
					err = fmt.Errorf("native refuel input differs from sealed source opportunity")
				}
				if err == nil {
					step, err = PlanNativeParticipant(ctx, in, program)
				}
			} else if in.NativeBombardOpportunity != nil {
				var offer *engine.NativeSourceBombardOpportunity
				offer, err = request.NativeSourceBombardOpportunity()
				if err == nil && !reflect.DeepEqual(offer, in.NativeBombardOpportunity) {
					err = fmt.Errorf("native bombard input differs from sealed source opportunity")
				}
				if err == nil {
					step, err = PlanNativeParticipant(ctx, in, program)
				}
			} else if in.NativeStrategicOpportunity != nil {
				var o *engine.NativeStrategicOpportunity
				o, err = request.NativeStrategicOpportunity()
				if err == nil && !reflect.DeepEqual(o, in.NativeStrategicOpportunity) {
					err = fmt.Errorf("strategic opportunity differs from sealed source choice")
				}
				if err == nil {
					step, err = planStrategicOpportunity(ctx, in, o)
				}
			} else {
				var task *engine.NativeSourceMatchingTask
				task, err = request.NativeSourceMatchingTask()
				if err == nil && !reflect.DeepEqual(task, in.NativeMatchingTask) {
					err = fmt.Errorf("native matching input differs from sealed source task")
				}
				if err == nil {
					step, err = planNativeSourceMatchingTask(ctx, in, program, task)
				}
			}
		} else if in.SourceCallback.Callback == engine.NativeSourceCallbackNewProposal || in.SourceCallback.Callback == engine.NativeSourceCallbackRejectProposal {
			var task *engine.NativeSourceProposalTask
			task, err = request.NativeSourceProposalTask(ctx)
			if err == nil && !reflect.DeepEqual(task, in.NativeProposalTask) {
				err = fmt.Errorf("native proposal input differs from sealed source task")
			}
			if err == nil {
				step, err = planNativeSourceProposalTask(ctx, in, task)
			}
		} else {
			step, err = PlanNativeParticipant(ctx, in, program)
		}
		if err != nil {
			return nil, err
		}
		if step.SourceDisposition != engine.NativeParticipantPolicyProposeBody {
			return engine.NewNativePolicyDecision(request, step.SourceDisposition, nil)
		}
		payload, err := engine.NormalizeNativeSourceBodyPayload(step.Command.Type, step.Command.Payload)
		if err != nil {
			return nil, err
		}
		return engine.NewNativePolicyDecision(request, engine.NativeParticipantPolicyProposeBody, &engine.NativeParticipantPolicyBody{Type: step.Command.Type, Payload: payload, CommandID: step.CommandID, Work: step.Work})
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
	return engine.NativePreparedPolicyResult(engine.NewNativeParticipantProgressAdmission(request, step.completed))
}

// This selected source path evaluates only the ACTUAL current country callback.
// Known no-choice is explicit; Map/missing facts are never a completed callback.
func planNativeCountryCallback(ctx context.Context, in ControllerInput, program *rules.OriginalAIProgram, policy earlyCadencePolicy) (NativeParticipantStep, error) {
	cursor := in.Projection.OwnNativeParticipant
	step := NativeParticipantStep{BlockedPhase: cursor.Phase, SourceDisposition: engine.NativeParticipantPolicyUnavailable}
	if in.SourceCallback == nil || cursor.Pending != nil {
		return step, nil
	}
	callbacks := map[engine.NativeParticipantPhase]engine.NativeSourceCallbackKind{engine.NativeParticipantPhaseGovernment: engine.NativeSourceCallbackGovernment, engine.NativeParticipantPhasePublicWorks: engine.NativeSourceCallbackPublicWorks, engine.NativeParticipantPhaseScience: engine.NativeSourceCallbackScience, engine.NativeParticipantPhaseResearch: engine.NativeSourceCallbackResearch, engine.NativeParticipantPhaseMap: engine.NativeSourceCallbackBeginReadiness}
	required, ok := callbacks[cursor.Phase]
	if cursor.Phase == engine.NativeParticipantPhaseMap && (in.SourceCallback.Callback == engine.NativeSourceCallbackBeginSliders || in.SourceCallback.Callback == engine.NativeSourceCallbackSliderSearch || in.SourceCallback.Callback == engine.NativeSourceCallbackDiplomaticSelect || in.SourceCallback.Callback == engine.NativeSourceCallbackPlayerEnd || in.SourceCallback.Callback == engine.NativeSourceCallbackDiplomatWorldUnion) {
		required, ok = in.SourceCallback.Callback, true
	}
	if !ok || required != in.SourceCallback.Callback {
		return step, nil
	}
	if cursor.Phase != engine.NativeParticipantPhaseMap {
		ref := in.SourceCallback
		if !currentEarlyCountryCallback(ref, cursor, in.Projection.Turn, in.RulesHash, in.CatalogHash) {
			return step, fmt.Errorf("early country callback is not the actor's current Begin")
		}
	}
	var known bool
	var command *Candidate
	var err error
	switch cursor.Phase {
	case engine.NativeParticipantPhaseGovernment:
		d, e := PlanOwnedGovernment(ctx, in, &OriginalGovernmentPolicy{hash: in.CatalogHash, order: policy.Government})
		known, command, err = d.Known, d.Command, e
	case engine.NativeParticipantPhasePublicWorks:
		known, command, err = planEarlyCadenceFiscal(ctx, in, EarlyCadencePublicWorks, policy)
	case engine.NativeParticipantPhaseScience:
		known, command, err = planEarlyCadenceFiscal(ctx, in, EarlyCadenceScience, policy)
	case engine.NativeParticipantPhaseResearch:
		d, e := PlanOwnedResearch(ctx, in, &OriginalResearchPolicy{hash: in.CatalogHash, personalityID: in.Projection.OwnNativeIdentity.PersonalityID, order: policy.Research, trust: policy.Trust})
		known, command, err = d.Known, d.Command, e
	case engine.NativeParticipantPhaseMap:
		if in.SourceCallback.Callback == engine.NativeSourceCallbackDiplomatWorldUnion && in.SourceCallback.EventKind == engine.NativeSourceEventBeginTurn {
			known, command = true, &Candidate{Type: engine.CommandResolveWorldUnion, Payload: json.RawMessage(`{}`)}
			break
		}
		if in.SourceCallback.Callback == engine.NativeSourceCallbackPlayerEnd {
			// Proposal only. Engine admission independently requires the actual
			// final-match Director cause and its real current EndTurn GEV.
			if in.SourceCallback.EventKind != engine.NativeSourceEventEndTurn {
				return step, nil
			}
			known, command = true, &Candidate{Type: engine.CommandPass, Payload: json.RawMessage(`{}`)}
			break
		}
		if in.SourceCallback.Callback == engine.NativeSourceCallbackDiplomaticSelect {
			known, command, err = planNativeSourceFollowThrough(in)
			break
		}
		if in.SourceCallback.Callback == engine.NativeSourceCallbackBeginSliders || in.SourceCallback.Callback == engine.NativeSourceCallbackSliderSearch {
			known, command, err = planNativeSourceSliders(ctx, in, program, in.SourceCallback.Callback == engine.NativeSourceCallbackBeginSliders)
			break
		}
		// The unfinished parent still uses the OLD retained strategy: queued
		// GLOBAL TAIL selectors have not executed. Do not select one inline.
		_, strategy, e := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
		if e != nil {
			return NativeParticipantStep{}, e
		}
		readiness, e := CompileOriginalReadinessPolicy(ctx, program, strategy)
		if e != nil {
			return NativeParticipantStep{}, e
		}
		d, e := PlanOwnedReadiness(ctx, in, readiness)
		known, command, err = d.Known, d.Command, e
	}
	if err != nil {
		return NativeParticipantStep{}, err
	}
	if !known {
		return step, nil
	}
	step.SourceDisposition = engine.NativeParticipantPolicyKnownNone
	if command == nil {
		return step, nil
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return NativeParticipantStep{}, err
	}
	work, err := prepareNativeCommandWork(in, root)
	if err != nil {
		return NativeParticipantStep{}, err
	}
	step.Command, step.Work = command, work
	step.CommandID = fmt.Sprintf("native-country:%s:%d:%d:%d:%d:%s:source:%d:%d", cursor.NativeIdentityHash, cursor.Invocation, cursor.Turn, in.Projection.Revision, in.EventSequence, cursor.Phase, in.SourceCallback.EventSerial, in.SourceCallback.FrameGeneration)
	step.SourceDisposition = engine.NativeParticipantPolicyProposeBody
	return step, nil
}

func currentEarlyCountryCallback(ref *engine.NativeSourceCallbackReference, cursor *engine.NativeParticipantCursor, turn int, rulesHash, catalogHash string) bool {
	return ref.Version == rules.NativeSourceEventsVersion && ref.Actor == cursor.PlayerID && ref.EventActor == ref.Actor &&
		ref.EventKind == engine.NativeSourceEventBeginTurn && ref.FrameStage == engine.NativeSourceStageCallback &&
		ref.FrameTurn == cursor.Turn && ref.FrameTurn == turn && cursor.SourceRound != nil && *cursor.SourceRound >= 1 &&
		ref.PlayerRound == *cursor.SourceRound && ref.ParticipantInvocation == cursor.Invocation && ref.RulesHash == rulesHash &&
		ref.ProgramHash == catalogHash && ref.NativeIdentityHash == cursor.NativeIdentityHash && ref.EventSerial != 0 &&
		ref.FrameGeneration != 0 && ref.SubjectID == "" && ref.MatchCycle == 0
}
