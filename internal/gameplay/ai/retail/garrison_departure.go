package retail

import (
	"context"
	"fmt"
	"math"
)

type GarrisonState struct {
	Count    int64
	Strength float64
}
type GarrisonObservation struct {
	State            GarrisonState
	Known, Estimated bool
}
type GarrisonDepartureFacts struct {
	CityPresent, GroundMovement, SamePosition *bool
	Class                                     *Class
	Current, Needed                           GarrisonObservation
	DefenseCount, DefenseStrength             *int64
	CityDefenderBonus                         *float64
}
type GarrisonDeparture struct {
	Required RallyDecision
	Update   *GarrisonObservation // ONLY relevant allowed departure; never an unset output
}

const maxGarrisonInteger int64 = 1<<53 - 1

func validateGarrisonDeparture(ctx context.Context, facts GarrisonDepartureFacts) error {
	if err := scheduleContext(ctx); err != nil {
		return err
	}
	if facts.Class != nil && *facts.Class&^allClasses != 0 {
		return fmt.Errorf("invalid native garrison squad class")
	}
	for _, observation := range []GarrisonObservation{facts.Current, facts.Needed} {
		if observation.Known && (observation.State.Count < 0 || observation.State.Count > math.MaxInt32 || !finite(observation.State.Strength)) {
			return fmt.Errorf("invalid own garrison state/requirement")
		}
		if !observation.Known && observation.Estimated {
			return fmt.Errorf("unknown garrison cannot certify an estimate")
		}
	}
	if facts.DefenseCount != nil && (*facts.DefenseCount < 0 || *facts.DefenseCount > math.MaxInt32) || facts.DefenseStrength != nil && (*facts.DefenseStrength < 0 || *facts.DefenseStrength > maxGarrisonInteger) || facts.CityDefenderBonus != nil && !finite(*facts.CityDefenderBonus) {
		return fmt.Errorf("invalid own garrison contribution")
	}
	return nil
}

// AssessGarrisonDeparture ports NeededForGarrison without AI-042's uninitialized
// output writes. It prepares a cache transition ONLY for a relevant, allowed
// departure. Bid evaluation/rejected mechanics cannot mutate that cache, and
// unknown own state is not zero. Both count and strength must remain >= needed.
func AssessGarrisonDeparture(ctx context.Context, facts GarrisonDepartureFacts) (result GarrisonDeparture, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = GarrisonDeparture{}
				err = cancelled
			}
		}
	}()
	if err := validateGarrisonDeparture(ctx, facts); err != nil {
		return GarrisonDeparture{}, err
	}
	classKnown := facts.Class != nil
	eligibleClass := false
	if classKnown {
		eligibleClass = *facts.Class&ClassDefend != 0 && *facts.Class&(ClassSpecial|ClassTransport) == 0
	}
	// These source branches independently agree that no garrison is required.
	// Do NOT emit a cache write on no-city/non-ground/no-displacement/nondefender.
	if facts.CityPresent != nil && !*facts.CityPresent || facts.GroundMovement != nil && !*facts.GroundMovement || facts.SamePosition != nil && *facts.SamePosition || classKnown && !eligibleClass {
		return GarrisonDeparture{Required: RallyDecision{Known: true}}, nil
	}
	if !facts.Current.Known || !facts.Needed.Known || facts.DefenseCount == nil || facts.DefenseStrength == nil || facts.CityDefenderBonus == nil {
		return GarrisonDeparture{}, nil
	}
	// Native CityData bonus is double (effective building * government), then
	// sint32 defense_strength += bonus*count truncates the COMPLETE sum. Keep
	// that mixed arithmetic/negative truncation but reject nonfinite or unsafe
	// wide conversions instead of original int32 overflow/sint8 cache narrowing.
	bonus := *facts.CityDefenderBonus * float64(*facts.DefenseCount)
	if !finite(bonus) || bonus < -float64(maxGarrisonInteger) || bonus > float64(maxGarrisonInteger) {
		return GarrisonDeparture{}, fmt.Errorf("garrison defender bonus product exceeds exact range")
	}
	defense := float64(*facts.DefenseStrength) + bonus
	if !finite(defense) || defense < -float64(maxGarrisonInteger) || defense > float64(maxGarrisonInteger) {
		return GarrisonDeparture{}, fmt.Errorf("garrison defense contribution exceeds exact range")
	}
	defense = math.Trunc(defense)
	remaining := GarrisonState{Count: facts.Current.State.Count - *facts.DefenseCount, Strength: facts.Current.State.Strength - defense}
	if !finite(remaining.Strength) {
		return GarrisonDeparture{}, fmt.Errorf("remaining garrison strength is nonfinite")
	}
	enough := remaining.Count >= facts.Needed.State.Count && remaining.Strength >= facts.Needed.State.Strength
	relevant := facts.CityPresent != nil && *facts.CityPresent && facts.GroundMovement != nil && *facts.GroundMovement && facts.SamePosition != nil && !*facts.SamePosition && classKnown && eligibleClass
	estimated := facts.Current.Estimated || facts.Needed.Estimated
	if !relevant {
		if enough {
			return GarrisonDeparture{Required: RallyDecision{Known: true, Estimated: estimated}}, nil
		}
		return GarrisonDeparture{}, nil
	}
	if !enough {
		return GarrisonDeparture{Required: RallyDecision{Value: true, Known: true, Estimated: estimated}}, nil
	}
	update := GarrisonObservation{State: remaining, Known: true, Estimated: facts.Current.Estimated}
	return GarrisonDeparture{Required: RallyDecision{Known: true, Estimated: estimated}, Update: &update}, nil
}
