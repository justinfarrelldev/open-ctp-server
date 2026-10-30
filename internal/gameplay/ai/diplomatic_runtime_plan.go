package ai

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type DiplomaticRuntimePlan struct {
	Memory         DiplomaticRuntime
	Command        *Candidate
	Checkpoint     *engine.AIWorkTransition
	HistoryPending bool
	// False means an unported specialist/intelligence branch remains unresolved;
	// it is not a source decision to reject/accept or known empty negotiations.
	Known bool
}

// PlanDiplomaticRuntime batches at most four bounded owner history pages into
// ONE original ordinary work CAS. No bookkeeping noop, extra authority, or RNG
// is produced. A checkpoint with no command belongs on the caller's next real
// ordinary phase action/pass; callers can also continue pure replay themselves.
func PlanDiplomaticRuntime(ctx context.Context, input ControllerInput, p *rules.OriginalAIProgram, m DiplomaticRuntime, source DiplomaticHistorySource) (DiplomaticRuntimePlan, error) {
	if err := validateDiplomaticRuntime(ctx, input, p, m); err != nil {
		return DiplomaticRuntimePlan{}, err
	}
	current := DiplomaticHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}
	for n := 0; n < 4 && m.state.Cursor != current; n++ {
		if source == nil {
			return DiplomaticRuntimePlan{}, fmt.Errorf("diplomatic runtime requires actual owner history source")
		}
		target := input.EventSequence
		if m.state.Draining {
			target = m.state.Frontier
		}
		page, err := source.DiplomaticObservationHistory(ctx, input.GameID, input.Projection.ViewerPlayerID, target, m.state.Cursor, 128)
		if err != nil {
			return DiplomaticRuntimePlan{}, err
		}
		if page.Next == m.state.Cursor {
			return DiplomaticRuntimePlan{}, fmt.Errorf("diplomatic history made no progress")
		}
		m, err = ReplayDiplomaticHistory(ctx, input, p, m, page)
		if err != nil {
			return DiplomaticRuntimePlan{}, err
		}
	}
	result := DiplomaticRuntimePlan{Memory: m, HistoryPending: m.state.Cursor != current}
	var err error
	if !result.HistoryPending {
		result.Command, err = PlanDiplomaticReaction(ctx, input, p, m)
		if err != nil {
			return DiplomaticRuntimePlan{}, err
		}
		result.Known = result.Command != nil
		if result.Command == nil {
			result.Known = true
			for _, f := range m.state.Pending {
				if f.ToPlayerID == input.Projection.ViewerPlayerID {
					result.Known = false
					break
				}
			}
		}
	}
	result.Checkpoint, err = PrepareDiplomaticCheckpoint(ctx, input, p, m)
	if err != nil {
		return DiplomaticRuntimePlan{}, err
	}
	return result, nil
}
