package engine

import "context"

// Only complete, retired pass DATA can move into history. This does not reset
// current commitments or authorize another task. The caller owns an actual new
// MatchResources callback and independently validates both source records.
func nativeSourceMatchingRetired(work *NativeSourceSchedulerWork) bool {
	if work == nil || work.Matching == nil || work.CommittedAgents != 0 {
		return false
	}
	p := work.Matching
	if p.NoMatch {
		return true
	} // checked by validateNativeSourceMatchingWork
	if len(work.Matches) != 0 {
		return false
	}
	if p.Completion != nil {
		// DATA classification only. The sole production caller validates the
		// complete prior source/physical/checkpoint chain before archival.
		return p.Founding == nil && p.Move == nil && p.ClearOnly == nil && p.NoActionTail == nil && !p.Human && p.SelectionBounds == nil
	}
	if p.Founding != nil && p.ClearOnly != nil {
		return false
	}
	if p.Move != nil {
		return p.Move.Complete && p.Founding == nil && p.ClearOnly == nil
	}
	return p.Founding != nil && p.Founding.ClearConsumed && p.Founding.OrderConsumed || p.ClearOnly != nil && p.ClearOnly.ClearCallback != nil
}

func archiveNativeSourceMatching(work *NativeSourceSchedulerWork, ref NativeSourceCallbackReference) error {
	if !nativeSourceMatchingRetired(work) || work.Matching.Callback.FrameGeneration >= ref.FrameGeneration || len(work.MatchingHistory) >= maxNativeSourceGoals {
		return ErrNativeSourceFrameUnavailable
	}
	work.MatchingHistory = append(work.MatchingHistory, cloneNativeSourceMatchingPass(work.Matching))
	work.Matching = nil
	return nil
}

func (v *nativeMatchingWorkValidation) validateHistory() error {
	return v.validateHistoryWithCache(&retiredFoundings, &archivedHumanSorts)
}

func (v *nativeMatchingWorkValidation) validateHistoryWithCache(cache *retiredFoundingCache, archived *archivedHumanSortCache) error {
	state, actor, work, r := v.state, v.actor, v.work, v.runtime
	if len(work.MatchingHistory) > maxNativeSourceGoals {
		return ErrNativeSourceFrameUnavailable
	}
	links, err := nativeSourceHumanSortHistoryLinks(work)
	if err != nil {
		return err
	}
	if len(links) != 0 {
		v.currentHumanSort = links[len(links)-1]
		first := links[0].previous
		cp, err := v.readHumanPass(context.Background(), first, nativeSourceMatchingIdentity(state, actor, first.Callback))
		if err != nil {
			return err
		}
		if !cp.emptyPredecessor() {
			return ErrNativeSourceFrameUnavailable
		}
		// The current Sort is independently validated by Matching work. Every
		// archived Sort binds its own adjacent source allocations. Keep only
		// the newest closed edge warm; older edges must not evict it each sweep.
		for i, link := range links[:len(links)-1] {
			var receipt *archivedHumanSortCache
			if i == len(links)-2 {
				receipt = archived
			}
			if err := receipt.validate(v.nativeSchedulerReferenceValidator, work, link); err != nil {
				return err
			}
		}
	}
	previous := uint64(0)
	var predecessor *NativeSourceMatchingPass
	prefix := retiredFoundingPrefix(work.MatchingHistory)
	start := 0
	if cache != nil {
		start = cache.validatedPrefix(v, prefix)
	}
	if start != 0 {
		predecessor = prefix[start-1]
		previous = predecessor.Callback.FrameGeneration
	}
	for index := start; index < len(work.MatchingHistory); index++ {
		p := work.MatchingHistory[index]
		if p == nil || p.Callback.FrameGeneration <= previous || work.Matching != nil && p.Callback.FrameGeneration >= work.Matching.Callback.FrameGeneration {
			return ErrNativeSourceFrameUnavailable
		}
		if p.RuinFollowup != nil {
			if err := validateNativeSourceRuinFollowup(state, actor, work, predecessor, p, r); err != nil {
				return err
			}
		}
		predecessor = p
		if p.Human {
			if err := v.validateMatchingReference(p); err != nil {
				return err
			}
			if _, err := v.readHumanPass(context.Background(), p, nativeSourceMatchingIdentity(state, actor, p.Callback)); err != nil {
				return err
			}
			previous = p.Callback.FrameGeneration
			continue
		}
		// Earlier moves must not evict the final predecessor on every sweep.
		var window *closedMoveWindow
		if index == len(work.MatchingHistory)-1 {
			window = v.retiredMoves
		}
		cell := window.cell(v.nativeSchedulerReferenceValidator, p)
		if receipt := readClosedMove(cell, v.nativeSchedulerReferenceValidator, p); receipt != nil {
			v.lastClosedMove = receipt
			v.previous, v.prior = p, receipt.prior
			previous = p.Callback.FrameGeneration
			continue
		}
		schedule, err := v.matchingSchedule(context.Background(), p)
		if err != nil {
			return err
		}
		if !schedule.Finished() {
			return ErrNativeSourceFrameUnavailable
		}
		if p.Batch != nil {
			if err := validateNativeSourceMoveBatch(state, work, p, schedule.Checkpoint()); err != nil {
				return err
			}
		} else if p.NoMatch {
			if err := validateNativeNoMatch(p, schedule.Checkpoint()); err != nil {
				return err
			}
		} else if p.Completion != nil {
			if err := v.validateCompletion(p); err != nil {
				return err
			}
		} else if p.Paired != nil {
			if p.Move == nil || !p.Move.Complete || p.Founding == nil || !p.Founding.OrderConsumed {
				return ErrNativeSourceFrameUnavailable
			}
			if err := validateNativeSourcePairedMatch(state, actor, work, p, schedule.Checkpoint()); err != nil {
				return err
			}
		} else if p.Move != nil {
			if p.Founding != nil || p.ClearOnly != nil || !p.Move.Complete {
				return ErrNativeSourceFrameUnavailable
			}
			cp := schedule.Checkpoint()
			if err := validateNativeSourceMatchedMoveRecord(state, actor, p, cp); err != nil {
				return err
			}
			v.lastClosedMove = rememberClosedMove(cell, v, p, cp, schedule)
		} else if p.Founding != nil {
			if p.ClearOnly != nil || !p.Founding.ClearConsumed || !p.Founding.OrderConsumed {
				return ErrNativeSourceFrameUnavailable
			}
			if err := validateNativeSourceMatchedFoundingRecord(state, actor, p, schedule.Checkpoint()); err != nil {
				return err
			}
		} else if err := validateNativeSourceMatchedClearRecord(state, actor, p, schedule.Checkpoint()); err != nil {
			return err
		}
		v.previous, v.prior = p, schedule
		previous = p.Callback.FrameGeneration
	}
	// Cold restore may first see this chain after a later Move has retired.
	// Only the founder/cycle prefix is admitted; never include the suffix.
	if cache != nil && start < len(prefix) {
		cache.remember(v, prefix)
	}
	if work.Matching != nil && work.Matching.RuinFollowup != nil {
		return validateNativeSourceRuinFollowup(state, actor, work, predecessor, work.Matching, r)
	}
	return nil
}

// A closed ordered chain, not a hash lookup: the initial allocation has no
// invented predecessor. Each following allocation has one actual Sort, with
// at most one current waiting tail. Mixed human/AI histories are unsupported.
type nativeSourceHumanSortHistoryLink struct {
	wire           *archivedHumanSortWire
	sorted         *NativeSourceHumanSort
	previous, next *NativeSourceMatchingPass
}

func nativeSourceHumanSortHistoryLinks(work *NativeSourceSchedulerWork) ([]nativeSourceHumanSortHistoryLink, error) {
	if work == nil || len(work.HumanSortHistory) > maxNativeSourceGoals || len(work.MatchingHistory) > maxNativeSourceGoals {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if work.HumanSort == nil {
		if len(work.HumanSortHistory) != 0 {
			return nil, ErrNativeSourceFrameUnavailable
		}
		for _, pass := range work.MatchingHistory {
			if pass != nil && pass.Human {
				return nil, ErrNativeSourceFrameUnavailable
			}
		}
		return nil, nil
	}
	passes := append(append([]*NativeSourceMatchingPass{}, work.MatchingHistory...), work.Matching)
	for i, pass := range passes {
		if pass == nil || !pass.Human || i > 0 && pass.Callback.FrameGeneration <= passes[i-1].Callback.FrameGeneration {
			return nil, ErrNativeSourceFrameUnavailable
		}
	}
	count := len(work.HumanSortHistory) + 1
	waiting := work.Matching != nil && work.HumanSort.PreviousDigest == work.Matching.Digest
	expected := len(passes) - 1
	if waiting {
		expected++
	}
	if count != expected {
		return nil, ErrNativeSourceFrameUnavailable
	}
	links := make([]nativeSourceHumanSortHistoryLink, count)
	for i := 0; i < count; i++ {
		sorted := work.HumanSort
		var wire *archivedHumanSortWire
		if i < len(work.HumanSortHistory) {
			a := work.HumanSortHistory[i]
			var err error
			sorted, err = a.readForValidation()
			if err != nil {
				return nil, err
			}
			if a != nil {
				wire = a.wire
			}
		}
		previous := passes[i]
		if sorted == nil || sorted.PreviousDigest != previous.Digest || sorted.Callback.FrameGeneration <= previous.Callback.FrameGeneration {
			return nil, ErrNativeSourceFrameUnavailable
		}
		link := nativeSourceHumanSortHistoryLink{wire: wire, sorted: sorted, previous: previous}
		if i+1 < len(passes) {
			link.next = passes[i+1]
			if sorted.Callback.FrameGeneration >= link.next.Callback.FrameGeneration {
				return nil, ErrNativeSourceFrameUnavailable
			}
		}
		links[i] = link
	}
	return links, nil
}
