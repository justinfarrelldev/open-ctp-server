package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const EarlyCadenceVersion = "ctp2-source-early-cadence-v1"

type EarlyCadencePhase string

const (
	EarlyCadenceGovernment  EarlyCadencePhase = "government"
	EarlyCadencePublicWorks EarlyCadencePhase = "public-works"
	EarlyCadenceScience     EarlyCadencePhase = "science"
	EarlyCadenceResearch    EarlyCadencePhase = "research"
	EarlyCadenceSelection   EarlyCadencePhase = "selection"
	EarlyCadenceReadiness   EarlyCadencePhase = "readiness"
	EarlyCadenceDone        EarlyCadencePhase = "done"
)

var earlyCadencePhases = [...]EarlyCadencePhase{EarlyCadenceGovernment, EarlyCadencePublicWorks, EarlyCadenceScience, EarlyCadenceResearch, EarlyCadenceSelection, EarlyCadenceReadiness, EarlyCadenceDone}

// This is an explicitly supplied constructor boundary, NOT a personality guessed
// from a current civilization/color/controller or a migrated legacy snapshot.
type EarlyCadenceConstructor struct {
	Identity      ControllerIdentity          `json:"identity"`
	Revision      int64                       `json:"revision"`
	Sequence      int64                       `json:"sequence"`
	Turn          int                         `json:"turn"`
	PersonalityID string                      `json:"personality_id"`
	Personality   retail.StrategicPersonality `json:"personality"`
}
type EarlyCadenceFacts struct {
	Identity    ControllerIdentity          `json:"identity"`
	Revision    int64                       `json:"revision"`
	Sequence    int64                       `json:"sequence"`
	Turn        int                         `json:"turn"`
	Observation retail.StrategicObservation `json:"observation"`
}

func BindEarlyCadenceConstructor(ctx context.Context, input ControllerInput, program *rules.OriginalAIProgram, personalityID string) (EarlyCadenceConstructor, error) {
	if err := validateEarlyCadenceInput(ctx, input, program); err != nil {
		return EarlyCadenceConstructor{}, err
	}
	if memory, err := StrategicCheckpointFromWork(ctx, input); err != nil {
		return EarlyCadenceConstructor{}, err
	} else if memory != nil {
		return EarlyCadenceConstructor{}, fmt.Errorf("constructor cannot rebind saved strategic memory")
	}
	record, known := program.Record("Personality", personalityID)
	if !known {
		return EarlyCadenceConstructor{}, fmt.Errorf("constructor personality unavailable")
	}
	return EarlyCadenceConstructor{Identity: input.Identity(), Revision: input.Projection.Revision, Sequence: input.EventSequence, Turn: input.Projection.Turn, PersonalityID: record.Record.ID, Personality: originalStrategicPersonality(record)}, nil
}
func BindEarlyCadenceFacts(ctx context.Context, input ControllerInput, facts retail.StrategicObservation) (EarlyCadenceFacts, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return EarlyCadenceFacts{}, err
	}
	if facts.ViewerID != input.Projection.ViewerPlayerID || facts.Round != int64(input.Projection.Turn) {
		return EarlyCadenceFacts{}, fmt.Errorf("strategic facts lost actor/native round binding")
	}
	owned, err := cloneEarlyCadence(facts)
	if err != nil {
		return EarlyCadenceFacts{}, err
	}
	return EarlyCadenceFacts{Identity: input.Identity(), Revision: input.Projection.Revision, Sequence: input.EventSequence, Turn: input.Projection.Turn, Observation: owned}, nil
}

// Required static presence remains explicit. An absent later fiscal/readiness
// field must not suppress an independently known earlier government command.
type earlyCadencePolicy struct {
	Government  []string             `json:"government"`
	PublicWorks *int                 `json:"public_works"`
	Science     *int                 `json:"science"`
	Research    []string             `json:"research"`
	Trust       retail.ResearchTrust `json:"trust"`
	Readiness   *int                 `json:"readiness"`
}

func compileEarlyCadencePolicy(ctx context.Context, program *rules.OriginalAIProgram, memory RetainedOriginalStrategicPolicy) (earlyCadencePolicy, error) {
	var zero earlyCadencePolicy
	initial, _, err := InitializeOriginalStrategicPolicy(ctx, program, memory.PersonalityID)
	if err != nil {
		return zero, err
	}
	if memory.Composition.Base != initial.Composition.Base {
		return zero, fmt.Errorf("retained constructor base rebound")
	}
	_, strategy, err := program.AdvanceRetainedStrategy(memory.Composition, nil)
	if err != nil {
		return zero, err
	}
	government, err := CompileOriginalGovernmentPolicy(ctx, program, strategy)
	if err != nil {
		return zero, err
	}
	research, err := CompileOriginalResearchPolicy(ctx, program, strategy, memory.PersonalityID)
	if err != nil {
		return zero, err
	}
	p := earlyCadencePolicy{Government: government.Order(), Research: research.Order(), Trust: research.trust}
	for _, field := range []struct {
		key  string
		dest **int
	}{{"PublicWorksPercent", &p.PublicWorks}, {"SciencePercent", &p.Science}, {"ReadinessLevel", &p.Readiness}} {
		key, dest := field.key, field.dest
		raw, known := strategy.Scalar(key)
		if !known {
			continue
		}
		value, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return zero, fmt.Errorf("invalid source %s", key)
		}
		n := int(value)
		*dest = &n
	}
	return p, ctx.Err()
}

type EarlyCadencePending struct {
	Phase     EarlyCadencePhase `json:"phase"`
	CommandID string            `json:"command_id"`
	Command   Candidate         `json:"command"`
	Revision  int64             `json:"revision"`
	Sequence  int64             `json:"sequence"`
	Turn      int               `json:"turn"`
}
type earlyCadenceCompletion struct {
	Phase    EarlyCadencePhase    `json:"phase"`
	Revision int64                `json:"revision"`
	Sequence int64                `json:"sequence"`
	Outcome  *EarlyCadenceOutcome `json:"outcome,omitempty"`
	Pending  *EarlyCadencePending `json:"pending,omitempty"`
	Facts    *EarlyCadenceFacts   `json:"facts,omitempty"`
}
type StrategicCheckpoint struct {
	Schema         string                          `json:"schema"`
	Identity       ControllerIdentity              `json:"identity"`
	Constructor    EarlyCadenceConstructor         `json:"constructor"`
	Turn           int                             `json:"turn"`
	StartRevision  int64                           `json:"start_revision"`
	StartSequence  int64                           `json:"start_sequence"`
	Previous       RetainedOriginalStrategicPolicy `json:"previous"`
	Current        RetainedOriginalStrategicPolicy `json:"current"`
	PreviousPolicy earlyCadencePolicy              `json:"previous_policy"`
	CurrentPolicy  earlyCadencePolicy              `json:"current_policy"`
	Phase          EarlyCadencePhase               `json:"phase"`
	Completed      []earlyCadenceCompletion        `json:"completed"`
	Pending        *EarlyCadencePending            `json:"pending,omitempty"`
	Reconciliation *EarlyCadenceReconciliation     `json:"reconciliation,omitempty"`
}
type EarlyCadenceRequest struct {
	ReconciliationVersion string
	// Yield before the source map/diplomacy strategy boundary or before the
	// later readiness callback. This is a pure planning handoff, never a pass,
	// issued body or permission to skip the intervening native phases.
	YieldBefore EarlyCadencePhase
	Constructor *EarlyCadenceConstructor
	Facts       *EarlyCadenceFacts
	Outcomes    []EarlyCadenceOutcome
}
type EarlyCadenceStep struct {
	Yielded     EarlyCadencePhase
	Known, Done bool
	Command     *Candidate
	CommandID   string
	Work        *engine.AIWorkTransition
}

func validateEarlyCadenceInput(ctx context.Context, input ControllerInput, program *rules.OriginalAIProgram) error {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return err
	}
	if _, err := controllerWorkRoot(ctx, input); err != nil {
		return err
	}
	if program == nil || program.ContentHash() != input.CatalogHash {
		return fmt.Errorf("early cadence needs exact pinned original program")
	}
	return nil
}
func cloneEarlyCadence[T any](value T) (T, error) {
	var owned T
	raw, err := json.Marshal(value)
	if err != nil {
		return owned, err
	}
	if len(raw) > maxStrategicCheckpointBytes {
		return owned, fmt.Errorf("strategic memory exceeds bound")
	}
	err = json.Unmarshal(raw, &owned)
	return owned, err
}
func earlyCadencePhaseIndex(phase EarlyCadencePhase) int {
	for i, p := range earlyCadencePhases {
		if p == phase {
			return i
		}
	}
	return -1
}

// PlanEarlyCadence batches only source-pure transitions. Its Work must accompany
// the returned REAL ordinary command, or a later ordinary action. A terminal
// pass may carry completed pure work, never bypass a blocked callback. Missing body history NEVER authorizes repeating or completing pending
// work. Program validation is mandatory even on a resumed/blocked invocation.
func PlanEarlyCadence(ctx context.Context, input ControllerInput, program *rules.OriginalAIProgram, request EarlyCadenceRequest) (EarlyCadenceStep, error) {
	var zero EarlyCadenceStep
	if err := validateEarlyCadenceInput(ctx, input, program); err != nil {
		return zero, err
	}
	memory, err := StrategicCheckpointFromWork(ctx, input)
	if err != nil {
		return zero, err
	}
	before, err := cloneEarlyCadence(memory)
	if err != nil {
		return zero, err
	}
	if request.ReconciliationVersion != "" && (request.ReconciliationVersion != EarlyCadenceReconciliationVersion || memory != nil || request.Constructor == nil) {
		return zero, fmt.Errorf("reconciliation selection requires new explicit constructor")
	}
	if memory == nil {
		c := request.Constructor
		if c == nil {
			return zero, nil
		}
		if c.Identity != input.Identity() || c.Revision != input.Projection.Revision || c.Sequence != input.EventSequence || c.Turn != input.Projection.Turn {
			return zero, fmt.Errorf("stale/foreign early constructor boundary")
		}
		retained, _, err := InitializeOriginalStrategicPolicy(ctx, program, c.PersonalityID)
		if err != nil {
			return zero, err
		}
		policy, err := compileEarlyCadencePolicy(ctx, program, retained)
		if err != nil {
			return zero, err
		}
		memory = &StrategicCheckpoint{Schema: EarlyCadenceVersion, Identity: input.Identity(), Constructor: *c, Turn: c.Turn, StartRevision: c.Revision, StartSequence: c.Sequence, Previous: retained, Current: retained, PreviousPolicy: policy, CurrentPolicy: policy, Phase: EarlyCadenceGovernment, Completed: []earlyCadenceCompletion{}}
		if request.ReconciliationVersion != "" {
			memory.Schema = EarlyCadenceVersionV2
			memory.Reconciliation = &EarlyCadenceReconciliation{Version: EarlyCadenceReconciliationVersion, Generation: 1, Outstanding: []EarlyCadenceReference{}, Settled: []EarlyCadenceSettlement{}}
		}
	} else if request.Constructor != nil && !reflect.DeepEqual(memory.Constructor, *request.Constructor) {
		return zero, fmt.Errorf("saved constructor personality/identity cannot rebind")
	}
	if err := validateEarlyCadencePolicy(ctx, input, program, *memory); err != nil {
		return zero, err
	}
	if len(request.Outcomes) > MaxEarlyCadenceOutcomes {
		return zero, fmt.Errorf("too many early body outcomes")
	}
	if request.YieldBefore != "" && request.YieldBefore != EarlyCadenceSelection && request.YieldBefore != EarlyCadenceReadiness {
		return zero, fmt.Errorf("unsupported early source integration boundary")
	}
	if memory.Reconciliation != nil {
		if err := reconcileEarlyCadence(ctx, input, memory, request.Outcomes); err != nil {
			return zero, err
		}
	}
	if memory.Schema == EarlyCadenceVersion && memory.Phase == EarlyCadenceDone && memory.Turn < input.Projection.Turn {
		memory.Turn = input.Projection.Turn
		memory.StartRevision = input.Projection.Revision
		memory.StartSequence = input.EventSequence
		memory.Previous = memory.Current
		memory.PreviousPolicy = memory.CurrentPolicy
		memory.Completed = []earlyCadenceCompletion{}
		memory.Phase = EarlyCadenceGovernment
	}
	var yielded EarlyCadencePhase
	for count := 0; count < 8; count++ {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if memory.Pending != nil {
			outcome, err := matchEarlyCadenceOutcome(input, *memory.Pending, request.Outcomes)
			if err != nil {
				return zero, err
			}
			if outcome == nil {
				break
			}
			memory.Completed = append(memory.Completed, earlyCadenceCompletion{Phase: memory.Phase, Revision: input.Projection.Revision, Sequence: input.EventSequence, Pending: memory.Pending, Outcome: outcome})
			memory.Pending = nil
			memory.Phase = earlyCadencePhases[len(memory.Completed)]
		}
		if memory.Turn != input.Projection.Turn {
			break
		} // Never apply today's facts to an unfinished old callback.
		if memory.Phase == EarlyCadenceDone {
			break
		}
		if request.YieldBefore != "" && memory.Phase == request.YieldBefore {
			yielded = memory.Phase
			break
		}
		if memory.Phase == EarlyCadenceSelection {
			var observation retail.StrategicObservation
			var facts *EarlyCadenceFacts
			if !memory.Constructor.Personality.Barbarian {
				if request.Facts == nil {
					break
				}
				if err := validateEarlyCadenceFacts(input, *request.Facts, true); err != nil {
					return zero, err
				}
				facts, err = cloneEarlyCadence(request.Facts)
				if err != nil {
					return zero, err
				}
				observation = facts.Observation
			}
			next, _, err := AdvanceOriginalStrategicPolicy(ctx, program, memory.Current, observation)
			if errors.Is(err, ErrOriginalStrategicObservationIncomplete) {
				break
			}
			if err != nil {
				return zero, err
			}
			policy, err := compileEarlyCadencePolicy(ctx, program, next)
			if err != nil {
				return zero, err
			}
			memory.Completed = append(memory.Completed, earlyCadenceCompletion{Phase: memory.Phase, Revision: input.Projection.Revision, Sequence: input.EventSequence, Facts: facts})
			memory.Current = next
			memory.CurrentPolicy = policy
			memory.Phase = EarlyCadenceReadiness
			continue
		}
		known, command, err := planEarlyCadencePhase(ctx, input, *memory)
		if err != nil {
			return zero, err
		}
		if !known {
			break
		}
		if command != nil {
			if earlyCadencePhaseOutstanding(*memory, memory.Phase) {
				break
			}
			memory.Pending = &EarlyCadencePending{Phase: memory.Phase, CommandID: earlyCadenceCommandToken(*memory), Command: *command, Revision: input.Projection.Revision, Sequence: input.EventSequence, Turn: input.Projection.Turn}
			break
		}
		memory.Completed = append(memory.Completed, earlyCadenceCompletion{Phase: memory.Phase, Revision: input.Projection.Revision, Sequence: input.EventSequence})
		memory.Phase = earlyCadencePhases[len(memory.Completed)]
	}
	if err := validateEarlyCadencePolicy(ctx, input, program, *memory); err != nil {
		return zero, err
	}
	work, err := prepareStrategicCheckpoint(ctx, input, before, memory)
	if err != nil {
		return zero, err
	}
	step := EarlyCadenceStep{Done: memory.Phase == EarlyCadenceDone, Work: work, Yielded: yielded}
	step.Known = step.Done || yielded != ""
	if memory.Pending != nil && (before == nil || !reflect.DeepEqual(before.Pending, memory.Pending)) {
		candidate, err := cloneEarlyCadence(memory.Pending.Command)
		if err != nil {
			return zero, err
		}
		step.Known = true
		step.Command = &candidate
		step.CommandID = memory.Pending.CommandID
	}
	return step, nil
}

func planEarlyCadencePhase(ctx context.Context, input ControllerInput, memory StrategicCheckpoint) (bool, *Candidate, error) {
	p := memory.PreviousPolicy
	switch memory.Phase {
	case EarlyCadenceGovernment:
		decision, err := PlanOwnedGovernment(ctx, input, &OriginalGovernmentPolicy{hash: input.CatalogHash, order: p.Government})
		return decision.Known, decision.Command, err
	case EarlyCadencePublicWorks, EarlyCadenceScience:
		return planEarlyCadenceFiscal(ctx, input, memory.Phase, p)
	case EarlyCadenceResearch:
		decision, err := PlanOwnedResearch(ctx, input, &OriginalResearchPolicy{hash: input.CatalogHash, personalityID: memory.Constructor.PersonalityID, order: p.Research, trust: p.Trust})
		return decision.Known, decision.Command, err
	case EarlyCadenceReadiness:
		if memory.CurrentPolicy.Readiness == nil {
			return false, nil, nil
		}
		decision, err := PlanOwnedReadiness(ctx, input, &OriginalReadinessPolicy{hash: input.CatalogHash, level: *memory.CurrentPolicy.Readiness})
		return decision.Known, decision.Command, err
	}
	return false, nil, fmt.Errorf("phase does not issue ordinary early commands")
}
func validateEarlyCadenceFacts(input ControllerInput, facts EarlyCadenceFacts, current bool) error {
	if facts.Identity != input.Identity() || facts.Turn > input.Projection.Turn || facts.Observation.ViewerID != input.Projection.ViewerPlayerID || facts.Observation.Round != int64(facts.Turn) || facts.Revision < 0 || facts.Revision > input.Projection.Revision || facts.Sequence < 0 || facts.Sequence > input.EventSequence {
		return fmt.Errorf("foreign/future strategic facts")
	}
	if current && (facts.Revision != input.Projection.Revision || facts.Sequence != input.EventSequence || facts.Turn != input.Projection.Turn) {
		return fmt.Errorf("stale strategic facts")
	}
	return nil
}
