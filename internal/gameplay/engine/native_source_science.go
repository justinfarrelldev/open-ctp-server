package engine

import (
	"fmt"
	"math"
)

// nativeSourceScienceBalance is only Player::AddScience's integer transition
// (Player.cpp3936–3970). A true grant is ONE deferred GrantAdvance event, not
// permission to acquire advances synchronously or drain excess science here.
// The caller must supply the actual retained science and source research cost,
// perform the source wonder RNG branch, and publish gold statistics and the
// queued grant atomically. This arithmetic helper grants no callback authority.
func nativeSourceScienceBalance(level, delta, cost int32, randomAdvance bool) (int32, bool, error) {
	if level < 0 || delta < 0 || cost < 0 || int64(level)+int64(delta) > math.MaxInt32 {
		// Exclude the original unchecked signed addition/negative-cost behavior.
		return 0, false, fmt.Errorf("unsafe native source science balance")
	}
	next := level + delta
	grant := randomAdvance || next >= cost
	if grant {
		if next < cost {
			next = 0
		} else {
			next -= cost
		}
	}
	return next, grant, nil
}
