package retail

import (
	"context"
	"fmt"
	"math"
)

type CityGarrisonPolicy struct {
	Offensive, Defensive, Ranged int64
	DefenseMatch                 float64
}
type GarrisonThreatObservation struct {
	Value            float64
	Known, Estimated bool
}

// ComputeNeededCityGarrison is ComputeCityGarrisons's source reset requirement:
// max(offensive+defensive+ranged, slaves/2), threat*Defensive.DefenseMatch.
// Missing active strategy or observed threat is not an implicit zero getter.
func ComputeNeededCityGarrison(ctx context.Context, policy *CityGarrisonPolicy, slaves int64, threat GarrisonThreatObservation) (result GarrisonObservation, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = GarrisonObservation{}
				err = cancelled
			}
		}
	}()
	if err := scheduleContext(ctx); err != nil {
		return GarrisonObservation{}, err
	}
	if slaves < 0 || slaves > math.MaxInt32 || !threat.Known && threat.Estimated || threat.Known && (!finite(threat.Value) || threat.Value < 0) {
		return GarrisonObservation{}, fmt.Errorf("invalid own slave count/observed garrison threat")
	}
	if policy == nil {
		return GarrisonObservation{}, nil
	}
	for _, count := range []int64{policy.Offensive, policy.Defensive, policy.Ranged} {
		if count < 0 || count > math.MaxInt32 {
			return GarrisonObservation{}, fmt.Errorf("invalid active strategy garrison count")
		}
	}
	minimum := policy.Offensive + policy.Defensive + policy.Ranged
	if minimum > math.MaxInt32 || !finite(policy.DefenseMatch) || policy.DefenseMatch < 0 {
		return GarrisonObservation{}, fmt.Errorf("invalid/overflowing active garrison policy")
	}
	if !threat.Known {
		return GarrisonObservation{}, nil
	}
	strength := threat.Value * policy.DefenseMatch
	if !finite(strength) {
		return GarrisonObservation{}, fmt.Errorf("needed garrison threat product is nonfinite")
	}
	return GarrisonObservation{State: GarrisonState{Count: max(minimum, slaves/2), Strength: strength}, Known: true, Estimated: threat.Estimated}, nil
}

// NativeGarrisonDefense shares EXACTLY the compound conversion used by source
// cache setup AND departure: sint32 defense += double bonus*defenderCount.
// Truncate only the complete per-ARMY sum, keeping safe wide integer range.
func NativeGarrisonDefense(defenders, defense int64, bonus float64) (int64, error) {
	if defenders < 0 || defenders > math.MaxInt32 || defense < 0 || defense > maxGarrisonInteger || !finite(bonus) {
		return 0, fmt.Errorf("invalid own native garrison defense inputs")
	}
	product := bonus * float64(defenders)
	if !finite(product) || product < -float64(maxGarrisonInteger) || product > float64(maxGarrisonInteger) {
		return 0, fmt.Errorf("garrison defender bonus product exceeds exact range")
	}
	total := float64(defense) + product
	if !finite(total) || total < -float64(maxGarrisonInteger) || total > float64(maxGarrisonInteger) {
		return 0, fmt.Errorf("garrison defense contribution exceeds exact range")
	}
	return int64(math.Trunc(total)), nil
}
