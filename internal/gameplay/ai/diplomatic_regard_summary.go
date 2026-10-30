package ai

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"math"
	"strconv"
)

const maxDiplomaticRegardBuckets = 4096

// Count preserves multiplicity BEFORE individual source decay/truncation. It is
// never a summed event delta (which would change -3*.5 twice from -2 to -3).
type DiplomaticRegardBucket struct {
	Category retail.RegardCategory        `json:"category"`
	Event    retail.DiplomaticRegardEvent `json:"event"`
	Count    uint64                       `json:"count"`
}
type DiplomaticRegardSummary struct {
	Buckets        []DiplomaticRegardBucket `json:"buckets"`
	LastDecayRound int64                    `json:"last_decay_round"`
}

func addSummarizedRegard(s DiplomaticRegardSummary, category retail.RegardCategory, event retail.DiplomaticRegardEvent) (DiplomaticRegardSummary, error) {
	if category < 0 || category >= retail.RegardCategoryCount {
		return DiplomaticRegardSummary{}, fmt.Errorf("invalid regard category")
	}
	s.Buckets = append([]DiplomaticRegardBucket(nil), s.Buckets...)
	for n, b := range s.Buckets {
		if b.Category == category && b.Event == event {
			if b.Count == math.MaxInt64 {
				return DiplomaticRegardSummary{}, fmt.Errorf("regard multiplicity exhausted")
			}
			s.Buckets[n].Count++
			newest := s.Buckets[n]
			copy(s.Buckets[1:n+1], s.Buckets[:n])
			s.Buckets[0] = newest
			return s, nil
		}
	}
	if len(s.Buckets) >= maxDiplomaticRegardBuckets {
		return DiplomaticRegardSummary{}, fmt.Errorf("distinct regard influence bound exceeded")
	}
	s.Buckets = append(s.Buckets, DiplomaticRegardBucket{})
	copy(s.Buckets[1:], s.Buckets[:len(s.Buckets)-1])
	s.Buckets[0] = DiplomaticRegardBucket{Category: category, Event: event, Count: 1}
	return s, nil
}
func recomputeSummarizedRegard(ctx context.Context, s DiplomaticRegardSummary, f retail.DiplomaticRegardRecompute) (DiplomaticRegardSummary, retail.DiplomaticRegardState, error) {
	var empty retail.DiplomaticRegardState
	if len(s.Buckets) > maxDiplomaticRegardBuckets {
		return DiplomaticRegardSummary{}, empty, fmt.Errorf("regard summary exceeds bound")
	}
	native := retail.DiplomaticRegardState{LastDecayRound: s.LastDecayRound}
	for n, b := range s.Buckets {
		if b.Category < 0 || b.Category >= retail.RegardCategoryCount || b.Count == 0 || b.Count > math.MaxInt64 {
			return DiplomaticRegardSummary{}, empty, fmt.Errorf("invalid regard bucket")
		}
		e := b.Event
		e.Explanation = strconv.Itoa(n)
		native.Events[b.Category] = append(native.Events[b.Category], e)
	}
	updated, err := retail.RecomputeDiplomaticRegard(ctx, native, f)
	if err != nil {
		return DiplomaticRegardSummary{}, empty, err
	}
	next := DiplomaticRegardSummary{LastDecayRound: updated.LastDecayRound}
	var sums [retail.RegardCategoryCount]int64
	result := retail.DiplomaticRegardState{Total: f.Base, LastDecayRound: updated.LastDecayRound}
	bestMagnitude, bestTurn := int64(0), int64(-1)
	for category, events := range updated.Events {
		for _, e := range events {
			index, err := strconv.Atoi(e.Explanation)
			if err != nil || index < 0 || index >= len(s.Buckets) {
				return DiplomaticRegardSummary{}, empty, fmt.Errorf("invalid representative regard identity")
			}
			old := s.Buckets[index]
			e.Explanation = old.Event.Explanation
			if e.Delta != 0 && int64(old.Count) > math.MaxInt64/absDiplomaticDelta(e.Delta) {
				return DiplomaticRegardSummary{}, empty, fmt.Errorf("regard weighted influence overflow")
			}
			delta := e.Delta * int64(old.Count)
			if delta > 0 && sums[category] > math.MaxInt64-delta || delta < 0 && sums[category] < math.MinInt64-delta {
				return DiplomaticRegardSummary{}, empty, fmt.Errorf("regard category sum overflow")
			}
			sums[category] += delta
			// All expired-protection perpetual representatives of the same influence
			// share future decay; preserve the newest explanation timestamp and count.
			merged := false
			for n, b := range next.Buckets {
				if b.Category == retail.RegardCategory(category) && b.Event.Delta == e.Delta && b.Event.Explanation == e.Explanation && b.Event.Duration <= 0 && e.Duration <= 0 && b.Event.Turn < f.Round && e.Turn < f.Round {
					if b.Count > math.MaxInt64-old.Count {
						return DiplomaticRegardSummary{}, empty, fmt.Errorf("regard count overflow")
					}
					next.Buckets[n].Count += old.Count
					next.Buckets[n].Event.Turn = max(b.Event.Turn, e.Turn)
					merged = true
					break
				}
			}
			if !merged {
				next.Buckets = append(next.Buckets, DiplomaticRegardBucket{Category: retail.RegardCategory(category), Event: e, Count: old.Count})
			}
			magnitude := absDiplomaticDelta(e.Delta)
			if magnitude > bestMagnitude || magnitude > 0 && magnitude == bestMagnitude && e.Turn > bestTurn {
				bestMagnitude = magnitude
				bestTurn = e.Turn
				result.BestExplanation = e.Explanation
			}
		}
	}
	for n, sum := range sums {
		delta := max(int64(-1000), min(int64(1000), sum))
		result.Public[n] = 500 + delta
		result.Total += delta
	}
	result.Effective = max(int64(0), min(int64(1000), result.Total+f.EffectiveModifier))
	return next, result, nil
}
func absDiplomaticDelta(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
