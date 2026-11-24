package diplomacy

import (
	"context"
	"fmt"
	"math"
	"sort"
	"unicode/utf8"
)

type RegardCategory int

const (
	RegardScenario RegardCategory = iota
	RegardMilitaryPower
	RegardMilitarySafety
	RegardDiplomacy
	RegardGold
	RegardKnowledge
	RegardProduction
	RegardCategoryCount
)
const MaxDiplomaticRegardEvents = 1 << 16
const maxDiplomaticRegardBytes = 8 << 20

type RegardDecay struct{ Positive, Negative float64 }
type DiplomaticRegardEvent struct {
	Delta, Turn, Duration int64
	Explanation           string
}
type DiplomaticRegardState struct {
	Events           [RegardCategoryCount][]DiplomaticRegardEvent
	Public           [RegardCategoryCount]int64
	Total, Effective int64
	BestExplanation  string
	LastDecayRound   int64
}
type DiplomaticRegardRecompute struct {
	Round                   int64
	Decay                   bool // false is source UpdateRegard(-1), without decay/expiry
	Base, EffectiveModifier int64
	Decays                  [RegardCategoryCount]*RegardDecay
}
type DiplomaticTreaties struct{ Alliance, MilitaryPact, ResearchPact, TradePact, Peace bool }

func BaseDiplomaticRegard(treaties DiplomaticTreaties) int64 {
	switch {
	case treaties.Alliance:
		return DiplomaticAlliedRegard
	case treaties.MilitaryPact || treaties.ResearchPact || treaties.TradePact:
		return DiplomaticFriendRegard
	case !treaties.Peace:
		return DiplomaticColdwarRegard
	default:
		return DiplomaticNeutralRegard
	}
}
func ApplyDiplomaticTrustChange(current, delta int64) (int64, error) {
	if current < DiplomaticMinRegard || current > DiplomaticMaxRegard || delta < math.MinInt32 || delta > math.MaxInt32 {
		return 0, fmt.Errorf("invalid native trust/change")
	}
	return min(DiplomaticMaxRegard, max(DiplomaticMinRegard, current+delta)), nil
}
func validDiplomaticRegardEvent(event DiplomaticRegardEvent) bool {
	return event.Delta >= math.MinInt32 && event.Delta <= math.MaxInt32 && event.Turn >= 0 && event.Turn <= math.MaxInt32 && event.Duration >= math.MinInt32 && event.Duration <= math.MaxInt32 && len(event.Explanation) <= 512 && utf8.ValidString(event.Explanation)
}

// NewDiplomaticRegardEvent retains LogRegardEvent's currentRound+1 protection
// against immediate decay, not a delay in when the event contributes regard.
func NewDiplomaticRegardEvent(round, delta, duration int64, explanation string) (DiplomaticRegardEvent, error) {
	if round < 0 || round >= math.MaxInt32 {
		return DiplomaticRegardEvent{}, fmt.Errorf("invalid native regard event round")
	}
	event := DiplomaticRegardEvent{Delta: delta, Turn: round + 1, Duration: duration, Explanation: explanation}
	if !validDiplomaticRegardEvent(event) {
		return DiplomaticRegardEvent{}, fmt.Errorf("invalid native regard event")
	}
	return event, nil
}
func validateDiplomaticRegardState(ctx context.Context, state DiplomaticRegardState, facts DiplomaticRegardRecompute) error {
	if err := validateDiplomaticContext(ctx); err != nil {
		return err
	}
	if facts.Round < 0 || facts.Round > math.MaxInt32 || state.LastDecayRound < -1 || state.LastDecayRound > facts.Round || facts.Base < DiplomaticMinRegard || facts.Base > DiplomaticMaxRegard || facts.EffectiveModifier < math.MinInt32 || facts.EffectiveModifier > math.MaxInt32 {
		return fmt.Errorf("invalid native regard round/base/modifier")
	}
	count, bytes := 0, 0
	for category, events := range state.Events {
		decay := facts.Decays[category]
		if decay == nil || !finite(decay.Positive) || !finite(decay.Negative) || decay.Positive < 0 || decay.Positive > 1 || decay.Negative < 0 || decay.Negative > 1 {
			return fmt.Errorf("missing/invalid native regard decay")
		}
		if len(events) > MaxDiplomaticRegardEvents-count {
			return fmt.Errorf("native regard event count exceeds bound")
		}
		count += len(events)
		for _, event := range events {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !validDiplomaticRegardEvent(event) || event.Turn > facts.Round+1 {
				return fmt.Errorf("invalid/future native regard event")
			}
			size := 64 + len(event.Explanation)
			if size > maxDiplomaticRegardBytes-bytes {
				return fmt.Errorf("native regard event storage exceeds bound")
			}
			bytes += size
		}
	}
	return nil
}
func regardMagnitude(delta int64) int64 {
	if delta < 0 {
		return -delta
	}
	return delta
}

// RecomputeDiplomaticRegard ports owned source event decay/expiry/category
// chronology. AI-027 fixes ignored severe events, invalid comparator/stale empty
// explanations, repeated decay and narrow sums; no global/static mutable refs.
// Complete actor-authorized event production and command-coupled persistence
// remain separate; this component is not a second diplomatic authority.
func RecomputeDiplomaticRegard(ctx context.Context, state DiplomaticRegardState, facts DiplomaticRegardRecompute) (DiplomaticRegardState, error) {
	if err := validateDiplomaticRegardState(ctx, state, facts); err != nil {
		return DiplomaticRegardState{}, err
	}
	result := DiplomaticRegardState{Total: facts.Base, LastDecayRound: state.LastDecayRound}
	advance := facts.Decay && facts.Round > state.LastDecayRound
	if facts.Decay {
		result.LastDecayRound = facts.Round
	}
	bestMagnitude, bestTurn := int64(0), int64(-1)
	for category, events := range state.Events {
		sum := int64(0)
		owned := make([]DiplomaticRegardEvent, 0, len(events))
		decay := facts.Decays[category]
		for _, event := range events {
			if err := ctx.Err(); err != nil {
				return DiplomaticRegardState{}, err
			}
			if advance && event.Turn < facts.Round {
				if event.Delta == 0 {
					continue
				}
				if event.Duration <= 0 {
					coefficient := decay.Negative
					if event.Delta > 0 {
						coefficient = decay.Positive
					}
					event.Delta = int64(float64(event.Delta) * coefficient)
				} else if event.Turn+event.Duration < facts.Round {
					continue
				}
			}
			sum += event.Delta
			owned = append(owned, event)
			magnitude := regardMagnitude(event.Delta)
			if magnitude > bestMagnitude || magnitude > 0 && magnitude == bestMagnitude && event.Turn > bestTurn {
				bestMagnitude = magnitude
				bestTurn = event.Turn
				result.BestExplanation = event.Explanation
			}
		}
		// Source intended category influence at most +/-MAX_REGARD. Clamping the
		// wide sum replaces dropping an entire severe event at a strict boundary.
		delta := min(DiplomaticMaxRegard, max(-DiplomaticMaxRegard, sum))
		result.Public[category] = DiplomaticNeutralRegard + delta
		result.Total += delta
		sort.SliceStable(owned, func(i, j int) bool {
			left, right := regardMagnitude(owned[i].Delta), regardMagnitude(owned[j].Delta)
			if left != right {
				return left > right
			}
			return owned[i].Turn > owned[j].Turn
		})
		result.Events[category] = owned
	}
	result.Effective = min(DiplomaticMaxRegard, max(DiplomaticMinRegard, result.Total+facts.EffectiveModifier))
	return result, nil
}

const (
	DiplomaticMinRegard     int64 = 0
	DiplomaticHotwarRegard  int64 = 100
	DiplomaticColdwarRegard int64 = 300
	DiplomaticNeutralRegard int64 = 500
	DiplomaticFriendRegard  int64 = 700
	DiplomaticAlliedRegard  int64 = 900
	DiplomaticMaxRegard     int64 = 1000
)

func ValidateContext(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("diplomatic policy requires context")
	}
	return ctx.Err()
}
func finite(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func validateDiplomaticContext(ctx context.Context) error { return ValidateContext(ctx) }
