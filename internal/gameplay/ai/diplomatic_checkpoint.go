package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const diplomaticRuntimeWorkKey = "diplomatic_runtime"

func validateDiplomaticRuntime(ctx context.Context, input ControllerInput, p *rules.OriginalAIProgram, m DiplomaticRuntime) error {
	if err := validateDiplomaticRuntimeInput(ctx, input, p); err != nil {
		return err
	}
	record, _, err := originalDiplomaticTraits(p, m.state.PersonalityID)
	if err != nil || record.Record.ID != m.state.PersonalityID {
		return fmt.Errorf("invalid diplomatic personality binding")
	}
	return validateDiplomaticV1Structure(ctx, input, m)
}

func diplomaticRuntimeFromRoot(ctx context.Context, input ControllerInput, p *rules.OriginalAIProgram, root map[string]json.RawMessage) (*DiplomaticRuntime, error) {
	raw, ok := root[diplomaticRuntimeWorkKey]
	if !ok {
		return nil, nil
	}
	var state DiplomaticRuntimeState
	if err := decodeCanonicalControllerEnvelope(ctx, raw, engine.MaxAIWorkBytes/2, &state); err != nil {
		return nil, err
	}
	m := DiplomaticRuntime{state: state}
	if err := validateDiplomaticRuntime(ctx, input, p, m); err != nil {
		return nil, err
	}
	if err := validateControllerComponentTurn(input, m.state.Turn); err != nil {
		return nil, err
	}
	return &m, nil
}
func DiplomaticRuntimeFromWork(ctx context.Context, input ControllerInput, p *rules.OriginalAIProgram) (*DiplomaticRuntime, error) {
	if err := validateDiplomaticRuntimeInput(ctx, input, p); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	return diplomaticRuntimeFromRoot(ctx, input, p, root)
}

// PrepareDiplomaticCheckpoint preserves other root fields and proposes ONE
// original work CAS; only acceptance of a real ordinary command persists it.
func PrepareDiplomaticCheckpoint(ctx context.Context, input ControllerInput, p *rules.OriginalAIProgram, m DiplomaticRuntime) (*engine.AIWorkTransition, error) {
	if err := validateDiplomaticRuntime(ctx, input, p, m); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, input)
	if err != nil {
		return nil, err
	}
	old, err := diplomaticRuntimeFromRoot(ctx, input, p, root)
	if err != nil {
		return nil, err
	}
	if old == nil {
		if input.EventSequence != 0 || input.Projection.Revision != 0 || len(m.state.Facts) != 0 || m.state.Cursor != (DiplomaticHistoryCursor{ActorOrdinal: -1}) {
			return nil, fmt.Errorf("initial diplomatic checkpoint requires genuine constructor")
		}
	} else {
		if old.state.PersonalityID != m.state.PersonalityID || compareDiplomaticCursor(m.state.Cursor, old.state.Cursor) < 0 || m.state.Revision < old.state.Revision || len(m.state.Facts) < len(old.state.Facts) {
			return nil, fmt.Errorf("diplomatic checkpoint rewind/rebind")
		}
		for n, f := range old.state.Facts {
			if f != m.state.Facts[n] {
				return nil, fmt.Errorf("diplomatic checkpoint rewrote retained result")
			}
		}
	}
	if !m.state.Draining && m.state.Cursor.Sequence == input.EventSequence {
		if err := reconcileDiplomaticPending(input, m); err != nil {
			return nil, err
		}
	}
	raw, err := json.Marshal(m.state)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return prepareControllerComponentWork(input, root, diplomaticRuntimeWorkKey, raw, hex.EncodeToString(sum[:]))
}
