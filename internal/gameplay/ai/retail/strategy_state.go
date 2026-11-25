package retail

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Personality flags deliberately remain independent source bit predicates, not
// mutually exclusive invented enums. Barbarian denotes personality ordinal0.
type StrategicPersonality = rules.OriginalAIStrategicPersonality
type StrategicUnitDemand struct {
	BestAvailable    bool
	Desired, Maximum int64
}
type StrategicOpponent struct {
	PlayerID           string
	Contact, Barbarian bool
	NuclearCount       *int64
	Complete           bool
}

// All facts must come from this actor's authorized observation/own history.
// Pointers preserve unknown versus known zero/false. Fractions retain signed
// unmet demand; source inactive/missing best types yield zero demand fraction.
type StrategicObservation struct {
	ViewerID                                   string
	Round, AtWarCount                          int64
	Personality                                StrategicPersonality
	RecentWarIncursion                         *bool
	Offense, Defense, Ranged                   *StrategicUnitDemand
	OwnNuclearCount                            *int64
	Opponents                                  []StrategicOpponent
	AverageSettledContinentSize, MaximumThreat *int64
	ThreatEstimate                             *int64 `json:",omitempty"`
	SettledContinentSizeEstimate               *int64 `json:",omitempty"`
	Incomplete                                 bool
}
type StrategicState struct {
	Strategy  string
	Priority  int64
	Estimated bool `json:",omitempty"`
}
type StrategicSelection struct {
	Base   string
	States []StrategicState
	// Observation-scoped only: this never certifies an unseen world census.
	Incomplete bool
}

func PrioritizeStrategicStates(states []StrategicState) ([]StrategicState, error) {
	if len(states) > 1024 {
		return nil, fmt.Errorf("strategic state candidates exceed bound")
	}
	result := append([]StrategicState(nil), states...)
	for _, state := range result {
		if strings.TrimSpace(state.Strategy) == "" || state.Priority < math.MinInt32 || state.Priority > math.MaxInt32 {
			return nil, fmt.Errorf("invalid strategic state")
		}
	}
	// AI-023: repair the source decrement-before-insert priority inversion.
	sort.SliceStable(result, func(i, j int) bool { return result[i].Priority < result[j].Priority })
	if len(result) > 10 {
		result = append([]StrategicState(nil), result[len(result)-10:]...)
	}
	return result, nil
}

// InitialStrategicBase is also used at genuine constructor boundaries, where
// no dynamic NextStrategicState callbacks run. During the actual Next event,
// InitSState PRE runs last and SetStrategy replaces this base; PRIMARY then
// merges THIS event's selected overlays. Do not accumulate previous overlays.
func InitialStrategicBase(p StrategicPersonality) string { return strategicBase(p) }
func strategicBase(p StrategicPersonality) string        { return rules.InitialStrategicBase(p) }
func validateStrategicObservation(ctx context.Context, input StrategicObservation) error {
	if ctx == nil {
		return fmt.Errorf("strategic selection requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(input.ViewerID) == "" || input.Round < 0 || input.Round > math.MaxInt32 || input.AtWarCount < 0 || input.AtWarCount > int64(len(input.Opponents)) || len(input.Opponents) > 63 {
		return fmt.Errorf("invalid strategic observation identity/round/roster")
	}
	if input.AtWarCount == 0 && input.RecentWarIncursion != nil && *input.RecentWarIncursion {
		return fmt.Errorf("recent war incursion without a war")
	}
	// Aggregate observed threat can exceed one source sint32 actor-cell; only
	// compare it against thresholds, without narrowing the prepared int64 sum.
	if input.MaximumThreat != nil && (*input.MaximumThreat < 0 || input.ThreatEstimate != nil) || input.ThreatEstimate != nil && *input.ThreatEstimate < 0 {
		return fmt.Errorf("invalid observed strategic threat")
	}
	if input.AverageSettledContinentSize != nil && input.SettledContinentSizeEstimate != nil {
		return fmt.Errorf("ambiguous strategic continent size")
	}
	for _, number := range []*int64{input.OwnNuclearCount, input.AverageSettledContinentSize, input.SettledContinentSizeEstimate} {
		if number != nil && (*number < 0 || *number > math.MaxInt32) {
			return fmt.Errorf("invalid strategic observation count")
		}
	}
	for _, demand := range []*StrategicUnitDemand{input.Offense, input.Defense, input.Ranged} {
		if demand != nil && (demand.Desired < math.MinInt32 || demand.Desired > math.MaxInt32 || demand.Maximum < -1 || demand.Maximum > math.MaxInt32) {
			return fmt.Errorf("invalid strategic unit demand")
		}
	}
	seen := make(map[string]bool, len(input.Opponents))
	for _, opponent := range input.Opponents {
		if err := ctx.Err(); err != nil {
			return err
		}
		if strings.TrimSpace(opponent.PlayerID) == "" || opponent.PlayerID == input.ViewerID || seen[opponent.PlayerID] {
			return fmt.Errorf("invalid/duplicate strategic opponent")
		}
		seen[opponent.PlayerID] = true
		if opponent.NuclearCount == nil {
			if opponent.Complete {
				return fmt.Errorf("unknown arsenal claimed complete")
			}
		} else if *opponent.NuclearCount < 0 || *opponent.NuclearCount > math.MaxInt32 {
			return fmt.Errorf("invalid observed strategic arsenal")
		}
	}
	return nil
}

// StrategicWarIncursion is own event/history intelligence for a CURRENT declared
// war opponent. The producer, not a hidden global query, supplies that war set.
type StrategicWarIncursion struct {
	PlayerID  string
	Barbarian bool
	LastRound *int64 // nil is unknown; -1 is the source's never-incurred sentinel.
}
type StrategicIncursionKnowledge struct{ Recent, Known bool }

func ObserveStrategicWarIncursions(round int64, incursions []StrategicWarIncursion) (StrategicIncursionKnowledge, error) {
	if round < 0 || round > math.MaxInt32 || len(incursions) > 63 {
		return StrategicIncursionKnowledge{}, fmt.Errorf("invalid strategic incursion round/roster")
	}
	result := StrategicIncursionKnowledge{Known: true}
	seen := make(map[string]bool, len(incursions))
	for _, incursion := range incursions {
		if strings.TrimSpace(incursion.PlayerID) == "" || seen[incursion.PlayerID] {
			return StrategicIncursionKnowledge{}, fmt.Errorf("invalid/duplicate strategic war opponent")
		}
		seen[incursion.PlayerID] = true
		if incursion.LastRound != nil && (*incursion.LastRound < math.MinInt32 || *incursion.LastRound > round) {
			return StrategicIncursionKnowledge{}, fmt.Errorf("invalid/future strategic incursion")
		}
		if incursion.Barbarian {
			continue
		}
		if incursion.LastRound == nil {
			result.Known = false
			continue
		}
		if *incursion.LastRound != -1 && round-*incursion.LastRound < 15 {
			result.Recent = true
		}
	}
	result.Known = result.Known || result.Recent
	return result, nil
}

// Real division repairs source PercentUnbuilt's integer-before-double bug.
func strategicUnbuilt(demand *StrategicUnitDemand) (float64, bool) {
	if demand == nil {
		return 0, false
	}
	if !demand.BestAvailable || demand.Maximum <= 0 {
		return 0, true
	}
	return float64(demand.Desired) / float64(demand.Maximum), true
}
