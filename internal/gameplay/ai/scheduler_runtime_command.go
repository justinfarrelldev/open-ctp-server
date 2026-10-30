package ai

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

type SettlementSchedulerCommand struct {
	SettlementSchedulerDecision
	Work *engine.AIWorkTransition
}

// PlanSettlementSchedulerCommand composes real actor city history, native
// scheduler/task pure transitions and ONE original ordinary-command work CAS.
// Parent phase orchestration must call only for its declared supported phase.
func PlanSettlementSchedulerCommand(ctx context.Context, in ControllerInput, p *SettlementRuntimePolicy, history CityHistorySource) (SettlementSchedulerCommand, error) {
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		return SettlementSchedulerCommand{}, err
	}
	if err := DrainSettlementRuntimeHistory(ctx, batch, history); err != nil {
		return SettlementSchedulerCommand{}, err
	}
	if err := drainSchedulerFoundingRejections(ctx, batch, p, history); err != nil {
		return SettlementSchedulerCommand{}, err
	}
	step, err := StepSettlementScheduler(ctx, batch.Input(), p)
	if err != nil {
		return SettlementSchedulerCommand{}, err
	}
	if step.Known && step.Runtime != nil {
		transition, err := PrepareSettlementSchedulerCheckpoint(ctx, batch.Input(), p, step.Runtime)
		if err != nil {
			return SettlementSchedulerCommand{}, err
		}
		if err := batch.Append(ctx, transition); err != nil {
			return SettlementSchedulerCommand{}, err
		}
	}
	if err := cleanupTerminalSettlementFoundings(ctx, batch); err != nil {
		return SettlementSchedulerCommand{}, err
	}
	work, err := batch.Checkpoint(ctx)
	if err != nil {
		return SettlementSchedulerCommand{}, err
	}
	return SettlementSchedulerCommand{SettlementSchedulerDecision: step, Work: work}, nil
}

// SettlementSchedulerResourceKeys exposes exact typed source commitments to the
// parent's SAME resource map. It does not reserve an entire global own census.
func SettlementSchedulerResourceKeys(ctx context.Context, in ControllerInput, r SchedulerRuntime) ([]string, error) {
	if err := validateSchedulerRuntime(ctx, in, nil, r); err != nil {
		return nil, err
	}
	ids := make(map[string]bool)
	for _, c := range r.Schedule.Allocation.Committed {
		ids[c.AgentID] = true
	}
	if r.Body != nil {
		for _, id := range r.Body.AgentIDs {
			ids[id] = true
		}
	}
	keys := []string{}
	seen := make(map[string]bool)
	add := func(key string) {
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	for _, c := range r.Cohorts {
		if ids[c.ID] {
			add("agent:" + c.AgentID)
			for _, id := range c.UnitIDs {
				add("unit:" + id)
			}
		}
	}
	if r.Body != nil && r.Body.Rally != nil {
		pass := r.Body.Rally
		for _, s := range pass.Slots {
			if !s.Absorbed {
				add("agent:" + s.AgentID)
			}
		}
		if pass.Group != nil {
			add("agent:army:" + pass.Group.TargetArmyID)
		}
	}
	return keys, nil
}
func validateSettlementSchedulerExternalResources(ctx context.Context, in ControllerInput, r SchedulerRuntime) error {
	keys, err := SettlementSchedulerResourceKeys(ctx, in, r)
	if err != nil {
		return err
	}
	claimed := make(map[string]bool, len(keys))
	for _, key := range keys {
		claimed[key] = true
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return err
	}
	if _, present := root[goalMemoryWorkKey]; present {
		return fmt.Errorf("scheduler cannot duplicate independently owned goal roster")
	}
	test := func(agent string, units []string) error {
		if agent != "" && claimed["agent:"+agent] {
			return fmt.Errorf("scheduler overlaps existing task agent")
		}
		for _, id := range units {
			if claimed["unit:"+id] {
				return fmt.Errorf("scheduler overlaps existing task unit")
			}
		}
		return nil
	}
	transport, err := ownedTransportFromRoot(ctx, in, root)
	if err != nil {
		return err
	}
	if transport != nil {
		for _, a := range transport.Assignments {
			if err := test("", []string{a.UnitID, a.TransportID}); err != nil {
				return err
			}
		}
		if err := test(transport.RequestAgentID, nil); err != nil {
			return err
		}
		if err := test(transport.TargetAgentID, nil); err != nil {
			return err
		}
	}
	refuel, err := ownedRefuelFromRoot(ctx, in, root)
	if err != nil {
		return err
	}
	if refuel != nil {
		if err := test(refuel.AgentID, refuel.UnitIDs); err != nil {
			return err
		}
		if refuel.Transport != nil {
			for _, a := range refuel.Transport.Assignments {
				if err := test(refuel.Transport.TargetAgentID, []string{a.TransportID}); err != nil {
					return err
				}
			}
		}
	}
	group, err := ownedRallyGroupFromRoot(ctx, in, root)
	if err != nil {
		return err
	}
	if group != nil {
		if err := test(group.TargetAgentID, group.TargetUnits); err != nil {
			return err
		}
		if err := test(group.SourceAgentID, append(append([]string(nil), group.Transfers...), group.SourceRemainder...)); err != nil {
			return err
		}
	}
	rally, err := ownedRallyPassFromRoot(ctx, in, root)
	if err != nil {
		return err
	}
	if rally != nil {
		for _, s := range rally.OriginalSlots {
			if err := test(s.AgentID, s.UnitIDs); err != nil {
				return err
			}
		}
	}
	return nil
}
