package engine

import (
	"context"
	"fmt"
	"math"
)

// Private source-list computation, not callback authority. The owning callback
// supplies source dates and already validated history, then publishes atomically.
// Keep source push_front ordering without a quadratic slice prepend per route.
type nativePiracyAccumulator struct {
	retained []*NativeDiplomaticPiracyEvent
	births   []*NativeDiplomaticPiracyEvent
	lookup   map[nativePiracyKey]*NativeDiplomaticPiracyEvent
}

func prepareNativePiracyAccumulator(ctx context.Context, history []NativeDiplomaticPiracyEvent, round int32, memory int64) (*nativePiracyAccumulator, error) {
	if ctx == nil || round < 1 || memory < math.MinInt32 || memory > math.MaxInt32 {
		return nil, ErrNativeSourceFrameUnavailable
	}
	acc := &nativePiracyAccumulator{lookup: make(map[nativePiracyKey]*NativeDiplomaticPiracyEvent, len(history))}
	for _, old := range history {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if old.LastRound < 1 || old.LastRound > round || old.AccumulatedEvents < 1 {
			return nil, fmt.Errorf("invalid source piracy history date/count")
		}
		if int64(round)-int64(old.LastRound) > memory {
			continue
		}
		event := old
		key := nativePiracyEventKey(event)
		if acc.lookup[key] != nil {
			return nil, fmt.Errorf("duplicate source piracy history tuple")
		}
		acc.retained = append(acc.retained, &event)
		acc.lookup[key] = &event
	}
	return acc, nil
}
func (acc *nativePiracyAccumulator) record(key nativePiracyKey, round int32) error {
	if prior := acc.lookup[key]; prior != nil {
		if prior.AccumulatedEvents == math.MaxInt32 {
			return fmt.Errorf("source piracy event count exhausted")
		}
		prior.AccumulatedEvents++
		prior.LastRound = round
		return nil
	}
	if len(acc.retained)+len(acc.births) >= MaxNativeSourceEvents {
		return fmt.Errorf("source piracy history exceeds bound")
	}
	event := &NativeDiplomaticPiracyEvent{SourceCityID: key.source, DestinationCityID: key.destination, PiratingPlayerID: key.pirate, AccumulatedEvents: 1, LastRound: round}
	acc.lookup[key] = event
	acc.births = append(acc.births, event)
	return nil
}
func (acc *nativePiracyAccumulator) events() []NativeDiplomaticPiracyEvent {
	events := make([]NativeDiplomaticPiracyEvent, 0, len(acc.births)+len(acc.retained))
	for n := len(acc.births) - 1; n >= 0; n-- {
		events = append(events, *acc.births[n])
	}
	for _, event := range acc.retained {
		events = append(events, *event)
	}
	return events
}
