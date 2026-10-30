package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const strategicCheckpointWorkKey = "strategic_checkpoint"
const maxStrategicCheckpointBytes = 1 << 20

func StrategicCheckpointFromWork(ctx context.Context, input ControllerInput) (*StrategicCheckpoint, error) {
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	return strategicCheckpointFromRoot(ctx, input, root)
}
func strategicCheckpointFromRoot(ctx context.Context, input ControllerInput, root map[string]json.RawMessage) (*StrategicCheckpoint, error) {
	raw, present := root[strategicCheckpointWorkKey]
	if !present {
		return nil, nil
	}
	var memory StrategicCheckpoint
	if err := decodeCanonicalControllerEnvelope(ctx, raw, maxStrategicCheckpointBytes, &memory); err != nil {
		return nil, err
	}
	if err := validateStrategicCheckpoint(ctx, input, memory); err != nil {
		return nil, err
	}
	if err := validateControllerComponentTurn(input, memory.Turn); err != nil {
		return nil, err
	}
	return &memory, nil
}
func validateStrategicCheckpoint(ctx context.Context, input ControllerInput, memory StrategicCheckpoint) error {
	if err := validateStrategicInvocation(ctx, input, memory); err != nil {
		return err
	}
	return validateEarlyCadenceReconciliation(ctx, input, memory)
}

func validateStrategicInvocation(ctx context.Context, input ControllerInput, memory StrategicCheckpoint) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c := memory.Constructor
	if (memory.Schema != EarlyCadenceVersion && memory.Schema != EarlyCadenceVersionV2) || memory.Identity != input.Identity() || c.Identity != memory.Identity || !ownObservationID(c.PersonalityID) || c.Revision < 0 || c.Sequence < 0 || c.Turn < 1 || memory.Turn < c.Turn || memory.Turn > input.Projection.Turn || memory.StartRevision < c.Revision || memory.StartRevision > input.Projection.Revision || memory.StartSequence < c.Sequence || memory.StartSequence > input.EventSequence || memory.Completed == nil || len(memory.Completed) > 6 || earlyCadencePhaseIndex(memory.Phase) != len(memory.Completed) {
		return fmt.Errorf("invalid strategic checkpoint identity/birth/phase/clock")
	}
	for _, retained := range []RetainedOriginalStrategicPolicy{memory.Previous, memory.Current} {
		if retained.PersonalityID != c.PersonalityID || retained.Composition.CatalogHash != input.CatalogHash || !strings.EqualFold(retained.Composition.Base, retail.InitialStrategicBase(c.Personality)) {
			return fmt.Errorf("strategic retained personality/catalog/base rebound")
		}
		if _, err := rules.EncodeRetainedStrategy(retained.Composition); err != nil {
			return err
		}
	}
	revision, sequence := memory.StartRevision, memory.StartSequence
	for i, done := range memory.Completed {
		if err := ctx.Err(); err != nil {
			return err
		}
		if done.Phase != earlyCadencePhases[i] || done.Revision < revision || done.Revision > input.Projection.Revision || done.Sequence < sequence || done.Sequence > input.EventSequence {
			return fmt.Errorf("strategic callback order/clock changed")
		}
		revision, sequence = done.Revision, done.Sequence
		if done.Phase == EarlyCadenceSelection {
			if done.Pending != nil || done.Outcome != nil {
				return fmt.Errorf("selection cannot consume a body receipt")
			}
			if c.Personality.Barbarian {
				if done.Facts != nil || len(memory.Previous.Composition.Overlays) != 0 || !reflect.DeepEqual(memory.Previous, memory.Current) || !reflect.DeepEqual(memory.PreviousPolicy, memory.CurrentPolicy) {
					return fmt.Errorf("direct barbarian reset has no dynamic callback history")
				}
			} else {
				if done.Facts == nil {
					return fmt.Errorf("selection requires bound dynamic facts")
				}
				if err := validateEarlyCadenceFacts(input, *done.Facts, false); err != nil {
					return err
				}
				if done.Facts.Revision != done.Revision || done.Facts.Sequence != done.Sequence || done.Facts.Turn != memory.Turn {
					return fmt.Errorf("selected facts do not bind source callback")
				}
				if err := validateEarlyCadenceSelected(ctx, memory, *done.Facts); err != nil {
					return err
				}
			}
		} else {
			if done.Facts != nil || (done.Pending == nil) != (done.Outcome == nil) {
				return fmt.Errorf("ordinary callback has invalid proof shape")
			}
			if done.Pending != nil {
				if err := validateEarlyCadencePending(input, memory, *done.Pending); err != nil {
					return err
				}
				if done.Pending.Phase != done.Phase || done.Outcome.Revision > done.Revision || done.Outcome.Sequence > done.Sequence {
					return fmt.Errorf("outcome postdates its consumption")
				}
				if err := validateEarlyCadenceOutcome(input, *done.Pending, *done.Outcome); err != nil {
					return err
				}
			}
		}
	}
	if earlyCadencePhaseIndex(memory.Phase) <= earlyCadencePhaseIndex(EarlyCadenceSelection) && (!reflect.DeepEqual(memory.Previous, memory.Current) || !reflect.DeepEqual(memory.PreviousPolicy, memory.CurrentPolicy)) {
		return fmt.Errorf("new strategy leaked into previous-strategy callbacks")
	}
	if memory.Pending != nil {
		if memory.Pending.Phase != memory.Phase || memory.Phase == EarlyCadenceDone || memory.Phase == EarlyCadenceSelection || memory.Pending.Revision < revision || memory.Pending.Sequence < sequence {
			return fmt.Errorf("pending command lost source chronology")
		}
		if err := validateEarlyCadencePending(input, memory, *memory.Pending); err != nil {
			return err
		}
	}
	return ctx.Err()
}
func validateEarlyCadencePending(input ControllerInput, memory StrategicCheckpoint, pending EarlyCadencePending) error {
	if pending.CommandID != earlyCadenceCommandTokenForPhase(memory, pending.Phase) || pending.Turn != memory.Turn || pending.Revision < memory.StartRevision || pending.Revision > input.Projection.Revision || pending.Sequence < memory.StartSequence || pending.Sequence > input.EventSequence || pending.Command.EntityID != input.Projection.ViewerPlayerID || pending.Command.Score != 0 {
		return fmt.Errorf("foreign/malformed early pending request")
	}
	expected := ""
	switch pending.Phase {
	case EarlyCadenceGovernment:
		expected = engine.CommandSetGovernment
	case EarlyCadencePublicWorks:
		expected = engine.CommandSetPublicWorksRate
	case EarlyCadenceScience:
		expected = engine.CommandSetScienceRate
	case EarlyCadenceResearch:
		expected = engine.CommandSetResearch
	case EarlyCadenceReadiness:
		expected = engine.CommandSetReadiness
	}
	if expected == "" || pending.Command.Type != expected || !ownObservationID(pending.Command.TargetID) {
		return fmt.Errorf("pending command does not match source callback")
	}
	if _, err := canonicalEarlyCadencePayload(pending.Command.Payload); err != nil {
		return err
	}
	return nil
}

// Source selection can be checked at the generic root seam without loading a
// catalog: exact constructor personality, callbacks and retained overlay order.
// The separately mandatory program validator proves record/closure provenance.
func validateEarlyCadenceSelected(ctx context.Context, memory StrategicCheckpoint, facts EarlyCadenceFacts) error {
	observation := facts.Observation
	observation.Personality = memory.Constructor.Personality
	selected, err := retail.SelectStrategicStates(ctx, observation)
	if err != nil {
		return err
	}
	if selected.Incomplete {
		return fmt.Errorf("incomplete facts cannot advance strategy")
	}
	combined := append([]string{}, memory.Previous.Composition.Overlays...)
	if observation.Personality.Barbarian {
		combined = []string{}
	} else {
		for _, state := range selected.States {
			combined = append(combined, state.Strategy)
		}
	}
	last := map[string]int{}
	for i, id := range combined {
		last[strings.ToLower(id)] = i
	}
	overlays := []string{}
	for i, id := range combined {
		if last[strings.ToLower(id)] == i {
			overlays = append(overlays, id)
		}
	}
	if len(overlays) != len(memory.Current.Composition.Overlays) {
		return fmt.Errorf("selected retained overlay count changed")
	}
	for i, id := range overlays {
		if !strings.EqualFold(id, memory.Current.Composition.Overlays[i]) {
			return fmt.Errorf("selected retained strategy not produced by recorded source callbacks")
		}
	}
	return nil
}

// ValidateEarlyCadencePolicy MUST run before every activated proposal, including
// resumed work. Root structural validation is not a substitute for exact pinned
// catalog reconstruction; there is intentionally no global program registry.
func ValidateEarlyCadencePolicy(ctx context.Context, input ControllerInput, program *rules.OriginalAIProgram) error {
	if err := validateEarlyCadenceInput(ctx, input, program); err != nil {
		return err
	}
	memory, err := StrategicCheckpointFromWork(ctx, input)
	if err != nil || memory == nil {
		return err
	}
	return validateEarlyCadencePolicy(ctx, input, program, *memory)
}
func validateEarlyCadencePolicy(ctx context.Context, input ControllerInput, program *rules.OriginalAIProgram, memory StrategicCheckpoint) error {
	if err := validateStrategicCheckpoint(ctx, input, memory); err != nil {
		return err
	}
	if err := validateEarlyCadencePolicyFields(ctx, input, program, memory); err != nil {
		return err
	}
	return ctx.Err()
}

func validateEarlyCadencePolicyFields(ctx context.Context, input ControllerInput, program *rules.OriginalAIProgram, memory StrategicCheckpoint) error {
	record, known := program.Record("Personality", memory.Constructor.PersonalityID)
	if !known || record.Record.ID != memory.Constructor.PersonalityID || !reflect.DeepEqual(originalStrategicPersonality(record), memory.Constructor.Personality) {
		return fmt.Errorf("constructor personality disagrees with exact pinned record")
	}
	for _, entry := range []struct {
		memory RetainedOriginalStrategicPolicy
		policy earlyCadencePolicy
	}{{memory.Previous, memory.PreviousPolicy}, {memory.Current, memory.CurrentPolicy}} {
		policy, err := compileEarlyCadencePolicy(ctx, program, entry.memory)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(policy, entry.policy) {
			return fmt.Errorf("retained source policy closure was substituted")
		}
	}
	if len(memory.Completed) > 4 {
		var observation retail.StrategicObservation
		if facts := memory.Completed[4].Facts; facts != nil {
			observation = facts.Observation
		}
		next, _, err := AdvanceOriginalStrategicPolicy(ctx, program, memory.Previous, observation)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(next, memory.Current) {
			return fmt.Errorf("retained Next strategy differs from pinned source transition")
		}
	}
	if memory.Reconciliation != nil && memory.Reconciliation.LastArchive != nil {
		invocation := StrategicCheckpoint(memory.Reconciliation.LastArchive.Invocation)
		invocation.Reconciliation = &EarlyCadenceReconciliation{Version: EarlyCadenceReconciliationVersion, Generation: memory.Reconciliation.LastArchive.Generation}
		if err := validateEarlyCadencePolicyFields(ctx, input, program, invocation); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func prepareStrategicCheckpoint(ctx context.Context, input ControllerInput, before, after *StrategicCheckpoint) (*engine.AIWorkTransition, error) {
	if reflect.DeepEqual(before, after) {
		return nil, nil
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(after)
	if err != nil || len(data) > maxStrategicCheckpointBytes {
		return nil, fmt.Errorf("invalid/oversized strategic checkpoint")
	}
	hash := sha256.Sum256(data)
	work, err := prepareControllerComponentWork(input, root, strategicCheckpointWorkKey, data, hex.EncodeToString(hash[:]))
	if err != nil {
		return nil, err
	}
	next := input
	next.Work = &work.Next
	if err := ValidateEarlyCadenceDraft(ctx, input, next); err != nil {
		return nil, err
	}
	return work, nil
}

// Parent-owned ControllerWorkBatch integration calls this for changed component
// bytes, and strategicCheckpointFromRoot for original/final work admission.
func ValidateEarlyCadenceDraft(ctx context.Context, previous, next ControllerInput) error {
	beforeRoot, err := controllerWorkRoot(ctx, previous)
	if err != nil {
		return err
	}
	afterRoot, err := controllerWorkRoot(ctx, next)
	if err != nil {
		return err
	}
	if previous.Identity() != next.Identity() || previous.Projection.Revision != next.Projection.Revision || previous.EventSequence != next.EventSequence || previous.Projection.Turn != next.Projection.Turn {
		return fmt.Errorf("early draft changed observer snapshot")
	}
	if bytes.Equal(beforeRoot[strategicCheckpointWorkKey], afterRoot[strategicCheckpointWorkKey]) {
		return nil
	}
	before, err := strategicCheckpointFromRoot(ctx, previous, beforeRoot)
	if err != nil {
		return err
	}
	after, err := strategicCheckpointFromRoot(ctx, next, afterRoot)
	if err != nil {
		return err
	}
	if after == nil {
		return fmt.Errorf("strategic memory cannot be cleared/reborn")
	}
	if after.Schema == EarlyCadenceVersionV2 || before != nil && before.Schema == EarlyCadenceVersionV2 {
		return validateEarlyCadenceReconciliationDraft(ctx, next, before, after)
	}
	return validateEarlyCadenceInvocationDraft(ctx, next, before, after)
}

func validateEarlyCadenceInvocationDraft(ctx context.Context, next ControllerInput, before, after *StrategicCheckpoint) error {
	start := 0
	current := after.Previous
	policy := after.PreviousPolicy
	if before == nil {
		if after.Constructor.Revision != next.Projection.Revision || after.Constructor.Sequence != next.EventSequence || after.Constructor.Turn != next.Projection.Turn || after.Turn != after.Constructor.Turn || after.StartRevision != after.Constructor.Revision || after.StartSequence != after.Constructor.Sequence || len(after.Previous.Composition.Overlays) != 0 {
			return fmt.Errorf("strategic birth needs actual explicit constructor baseline")
		}
	} else {
		if !reflect.DeepEqual(before.Constructor, after.Constructor) {
			return fmt.Errorf("strategic constructor rebound")
		}
		if before.Turn != after.Turn {
			if before.Phase != EarlyCadenceDone || before.Pending != nil || after.Turn != next.Projection.Turn || after.StartRevision != next.Projection.Revision || after.StartSequence != next.EventSequence || !reflect.DeepEqual(before.Current, after.Previous) || !reflect.DeepEqual(before.CurrentPolicy, after.PreviousPolicy) {
				return fmt.Errorf("early turn rewound/skipped unfinished callbacks/rebased strategy")
			}
		} else {
			if before.StartRevision != after.StartRevision || before.StartSequence != after.StartSequence || !reflect.DeepEqual(before.Previous, after.Previous) || !reflect.DeepEqual(before.PreviousPolicy, after.PreviousPolicy) || len(after.Completed) < len(before.Completed) || !reflect.DeepEqual(before.Completed, after.Completed[:len(before.Completed)]) {
				return fmt.Errorf("early immutable source chronology changed")
			}
			start = len(before.Completed)
			current = before.Current
			policy = before.CurrentPolicy
			if before.Pending != nil {
				if len(after.Completed) == start {
					if !reflect.DeepEqual(before.Pending, after.Pending) {
						return fmt.Errorf("pending ordinary body silently replaced/discarded")
					}
				} else if !reflect.DeepEqual(before.Pending, after.Completed[start].Pending) || after.Completed[start].Outcome == nil {
					return fmt.Errorf("pending callback advanced without exact actual result")
				}
			}
		}
	}
	for i := start; i < len(after.Completed); i++ {
		done := after.Completed[i]
		if done.Revision != next.Projection.Revision || done.Sequence != next.EventSequence {
			return fmt.Errorf("new pure callback does not bind current snapshot")
		}
		if done.Phase == EarlyCadenceSelection {
			current = after.Current
			policy = after.CurrentPolicy
			continue
		}
		if done.Pending != nil {
			if before == nil || before.Pending == nil || i != start || !reflect.DeepEqual(done.Pending, before.Pending) {
				return fmt.Errorf("invented issued command/result in pure draft")
			}
			continue
		}
		frame := *after
		frame.Phase = done.Phase
		frame.Current = current
		frame.CurrentPolicy = policy
		known, command, err := planEarlyCadencePhase(ctx, next, frame)
		if err != nil || !known || command != nil {
			return fmt.Errorf("raw callback skip has no actual current no-command proof: %v", err)
		}
	}
	if !reflect.DeepEqual(current, after.Current) || !reflect.DeepEqual(policy, after.CurrentPolicy) {
		return fmt.Errorf("strategy changed outside source selection callback")
	}
	if after.Pending != nil && (before == nil || !reflect.DeepEqual(before.Pending, after.Pending)) {
		if earlyCadencePhaseOutstanding(*after, after.Pending.Phase) {
			return fmt.Errorf("new pending overlaps old executable phase")
		}
		known, command, err := planEarlyCadencePhase(ctx, next, *after)
		if err != nil || !known || command == nil || !reflect.DeepEqual(*command, after.Pending.Command) || after.Pending.Revision != next.Projection.Revision || after.Pending.Sequence != next.EventSequence {
			return fmt.Errorf("raw pending command was not the current ordinary source proposal: %v", err)
		}
	}
	return ctx.Err()
}

// Derive ordinary idempotency identity from immutable source callback birth, not
// caller tokens or current work sequence. Retries reuse it; later turns/actors/
// games/pins cannot alias an older service receipt after bounded trace rotation.
func earlyCadenceCommandToken(memory StrategicCheckpoint) string {
	return earlyCadenceCommandTokenForPhase(memory, memory.Phase)
}
func earlyCadenceCommandTokenForPhase(memory StrategicCheckpoint, phase EarlyCadencePhase) string {
	if memory.Schema == EarlyCadenceVersionV2 {
		generation := uint64(0)
		if memory.Reconciliation != nil {
			generation = memory.Reconciliation.Generation
		}
		raw, _ := json.Marshal(struct {
			Version                                  string
			Identity                                 ControllerIdentity
			ConstructorRevision, ConstructorSequence int64
			ConstructorTurn, Turn                    int
			Generation                               uint64
			Phase                                    EarlyCadencePhase
		}{EarlyCadenceReconciliationVersion, memory.Identity, memory.Constructor.Revision, memory.Constructor.Sequence, memory.Constructor.Turn, memory.Turn, generation, phase})
		sum := sha256.Sum256(raw)
		return "early-cadence:" + hex.EncodeToString(sum[:])
	}
	raw, _ := json.Marshal(struct {
		Identity            ControllerIdentity
		ConstructorRevision int64
		ConstructorSequence int64
		ConstructorTurn     int
		Turn                int
		Phase               EarlyCadencePhase
	}{memory.Identity, memory.Constructor.Revision, memory.Constructor.Sequence, memory.Constructor.Turn, memory.Turn, phase})
	sum := sha256.Sum256(raw)
	return "early-cadence:" + hex.EncodeToString(sum[:])
}
