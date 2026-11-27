package service

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
)

func verifyLockedEarlyQueueAbsences(ctx context.Context, state engine.CommandAdmissionRead, request engine.AIEvidenceRequest) error {
	if len(request.Retirements) == 0 && request.NewPending == nil {
		return nil
	}
	if len(request.Retirements) > 5 || state.Phase.ModeVersion != turns.ContractVersion {
		return fmt.Errorf("early retirement requires bounded pinned drain semantics")
	}
	switch state.Phase.Mode {
	case turns.ModeSequential, turns.ModeLongTurn, turns.ModeSimultaneous, turns.ModeHybrid:
	default:
		return fmt.Errorf("unsupported retirement turn mode")
	}
	absences := append([]engine.AIEvidenceQueueAbsence{}, request.Retirements...)
	if request.NewPending != nil {
		absences = append(absences, *request.NewPending)
	}
	ids := make(map[string]bool, len(absences))
	for _, r := range absences {
		if r.CommandID == "" || len(r.CommandID) > 512 || ids[r.CommandID] {
			return fmt.Errorf("invalid/duplicate early retirement")
		}
		ids[r.CommandID] = true
		// Only these closed scalar requests execute exclusively through Policy.Queue.
		// Movement orders, overlay jobs, production and physical tasks have other
		// future execution stores and deliberately cannot use this absence proof.
		switch r.CommandType {
		case engine.CommandSetGovernment, engine.CommandSetPublicWorksRate, engine.CommandSetScienceRate, engine.CommandSetResearch, engine.CommandSetReadiness:
		default:
			return fmt.Errorf("retirement is not a supported scalar body")
		}
	}
	for n, queued := range state.Queue {
		if n%256 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		if queued.ActorID != request.PlayerID {
			continue
		}
		if queued.CommandID == "" || ids[queued.CommandID] {
			return fmt.Errorf("early scalar token is already executable in canonical queue")
		}
	}
	return ctx.Err()
}
