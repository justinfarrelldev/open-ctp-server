package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Only the closed header writers call this after admission of their input.
// Resources, goal targets, participant cursors and goal origins have not
// changed. A visibility writer adds the viewers whose sight actually changed.
func validateSchedulerWriterCandidate(next State, r *rules.RuntimeRules, changed, dependent uint32) error {
	if err := validateNativeSourceTurnBeforeScheduler(next, r); err != nil {
		return err
	}
	if changed != 0 {
		for i, slot := range next.NativeSourceTurn.Scheduler.Slots {
			if changed&(1<<i) != 0 && slot.InitialSquadBirths != nil {
				if err := validateNativeInitialBirthWork(slot.InitialSquadBirths, slot.Work); err != nil {
					return err
				}
			}
		}
	}
	if err := validateSchedulerWriterSlots(next, r, changed|dependent); err != nil {
		return err
	}
	return validateNativeSourceTurnAfterScheduler(next, r)
}

// The admitted input generation is an inclusive upper bound. For a batch
// with a work head, a pending checkpoint requires equality with that very
// generation; a batch admitted later cannot acquire a pending checkpoint by
// advancing the clock. Paired/ruin execution keeps its exact FIFO witnesses.
func generationDependentSlots(old *NativeSourceTurnState) uint32 {
	var slots uint32
	for i, slot := range old.Scheduler.Slots {
		if !schedulerMatchingNeedsFIFO(slot.Work) {
			continue
		}
		p := slot.Work.Matching
		pendingFIFO := (p.Paired != nil || p.RuinFollowup != nil) && p.Move == nil
		exactWorkHead := p.Batch != nil && p.Batch.WorkBase != nil && p.Callback.FrameGeneration == old.Generation
		if pendingFIFO || exactWorkHead {
			slots |= 1 << i
		}
	}
	return slots
}

func validateSchedulerWriterSlots(next State, r *rules.RuntimeRules, slots uint32) error {
	if slots == 0 {
		return nil
	}
	var producers exploreSweepProducers
	program, err := r.NativeController.Program()
	if err != nil {
		return err
	}
	catalog := newSchedulerCatalogScan(program)
	definitions := program.RecordIDs("Goal")
	prep := nativeExploreStaticPreparation{producers: &producers, runtime: r, rulesHash: next.Rules.ContentHash, scanProgram: program}
	for index, slot := range next.NativeSourceTurn.Scheduler.Slots {
		if slots&(1<<index) == 0 {
			continue
		}
		if err := validateSchedulerSlotWork(next, index, slot, r, definitions, &catalog, &prep, nil); err != nil {
			return err
		}
	}
	return nil
}
