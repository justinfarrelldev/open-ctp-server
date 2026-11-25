package engine

import (
	"fmt"
	"math"
)

// Pure duration section of Diplomat::BeginTurn769–810. Qualification must be
// supplied by the REAL pinned-object/alliance-coverage producer; these scalar
// inputs are not a callback seal, terminal verdict or historical completion.
// AI107 correction: loss of the alliance/leader/coverage resets the clock too,
// not only the inner population test, so a later coalition cannot inherit time.
func advanceNativeWorldUnionClock(completionRound, round int32, qualified bool, activation *int32) (int32, bool, error) {
	if completionRound < -1 || completionRound == 0 || round < 1 {
		return completionRound, false, fmt.Errorf("unknown/invalid source World Union chronology")
	}
	if activation != nil && *activation < 0 {
		return completionRound, false, fmt.Errorf("negative source World Union activation duration")
	}
	if !qualified {
		return -1, false, nil
	}
	if completionRound > 0 {
		return completionRound, completionRound <= round, nil
	}
	delay := int64(1)
	if activation != nil {
		delay = int64(*activation)
	}
	next := int64(round) + delay
	if next > math.MaxInt32 {
		return completionRound, false, fmt.Errorf("source World Union activation date overflow")
	}
	// An explicitly present zero duration still only schedules this round. The
	// original first-qualification branch does not immediately call GameOver.
	return int32(next), false, nil
}
