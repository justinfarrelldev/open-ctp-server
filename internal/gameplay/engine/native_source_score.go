package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const sourceCalendarVictory = "score_2300"

// NativeScoreHistory is written from the real constructor and score-producing
// mutations, not reconstructed from surviving cities, feats or timed effects.
// Nil is unknown. Opponents conquered is counted from retained StartDeath
// records, so no current roster census can award or double-count a conquest.
type NativeScoreHistory struct {
	Feats            int32 `json:"feats"`
	CitiesRecaptured int32 `json:"cities_recaptured"`
}

func (h *NativeScoreHistory) UnmarshalJSON(raw []byte) error {
	type plain NativeScoreHistory
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.Feats < 0 || next.CitiesRecaptured < 0 {
		return ErrNativeSourceFrameUnavailable
	}
	*h = NativeScoreHistory(next)
	return nil
}

func recordNativeScoreFeat(n *Nation) {
	if n.NativeScoreHistory == nil {
		return
	}
	if n.NativeScoreHistory.Feats == math.MaxInt32 {
		n.NativeScoreHistory = nil
		return
	}
	n.NativeScoreHistory = copyMapValue(n.NativeScoreHistory)
	n.NativeScoreHistory.Feats++
}

func recordNativeScoreCityTransfer(state *State, city City, oldOwner string, conquest bool, runtime *rules.RuntimeRules) {
	if city.OwnerID == oldOwner {
		return
	}
	n := nationForID(state, nationForPlayer(*state, city.OwnerID))
	if n == nil || n.NativeScoreHistory == nil {
		return
	}
	if city.FounderID == "" {
		n.NativeScoreHistory = nil
		return
	}
	if city.OwnerID != city.FounderID {
		return
	}
	// ResetCityOwner awards the recapture feat even for peaceful transfers.
	// Only the conquest path currently invokes that award writer.
	if _, known := runtime.Feat("FEAT_CITY_RECAPTURED"); (!conquest && known && !containsString(state.AchievedFeatIDs, "FEAT_CITY_RECAPTURED")) || n.NativeScoreHistory.CitiesRecaptured == math.MaxInt32 {
		n.NativeScoreHistory = nil
		return
	}
	n.NativeScoreHistory = copyMapValue(n.NativeScoreHistory)
	n.NativeScoreHistory.CitiesRecaptured++
}

// Unjoined loss writers must not certify an incomplete score history.
func invalidateNativeScoreAfterAssetLoss(state *State, owner string) {
	if isBarbarianPlayer(*state, owner) {
		return
	}
	n := nationForID(state, nationForPlayer(*state, owner))
	if n != nil && n.NativeScoreHistory != nil && (n.NativeEconomy == nil || n.NativeEconomy.CityOrder == nil || len(n.NativeEconomy.CityOrder.IDs) == 0) {
		n.NativeScoreHistory = nil
	}
}

type nativePlayerScoreFacts struct {
	player                 Player
	pop, strength, wonders int64
	cities                 [4]int64
	nation                 *Nation
}

// Score::GetTotalScore is for server-owned annual resolution only. Neither
// this cross-player census nor its partial scores are viewer-facing facts.
func nativeSourceScoreWinner(ctx context.Context, state State, runtime *rules.RuntimeRules) (string, error) {
	diff := runtime.DifficultyEffects()
	if diff == nil || diff.Score == nil {
		return "", fmt.Errorf("missing DiffDB score factors: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	f := *diff.Score
	var slots [rules.OriginalMaxPlayers]*nativePlayerScoreFacts
	byOwner := make(map[string]*nativePlayerScoreFacts, len(state.Players))
	var population, strength, feats int64
	conquered := make(map[string]int64)
	for _, p := range state.Players {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= len(slots) || slots[*p.NativeIndex] != nil || byOwner[p.ID] != nil {
			return "", fmt.Errorf("incomplete live score roster: %w", ErrNativeSourceTurnCallbacksUnavailable)
		}
		n := nationForID(&state, p.NationID)
		cursor, err := nativeParticipantCursorFor(state, p.ID, runtime)
		if err != nil || n == nil || cursor == nil {
			return "", ErrNativeSourceTurnCallbacksUnavailable
		}
		fact := &nativePlayerScoreFacts{player: p, nation: n}
		slot := *p.NativeIndex
		death := nativePlayerDeath(n)
		if (p.Lifecycle != PlayerActive && p.Lifecycle != PlayerLeft) || (p.Lifecycle == PlayerLeft) != (death != nil) || death != nil && death.Removed == nil {
			return "", fmt.Errorf("incomplete score death roster: %w", ErrNativeSourceTurnCallbacksUnavailable)
		}
		slots[slot] = fact
		if death == nil {
			byOwner[p.ID] = fact
		} else if death.KillerID != "" {
			conquered[death.KillerID]++
		}
		if n.NativeScoreHistory == nil || n.NativeScoreHistory.Feats < 0 || n.NativeScoreHistory.CitiesRecaptured < 0 {
			return "", fmt.Errorf("missing cumulative score or live roster proof: %w", ErrNativeSourceTurnCallbacksUnavailable)
		}
		feats += int64(n.NativeScoreHistory.Feats)
		if slot != 0 && f.Rank > 0 {
			// Score::GetPlayerStrength reads GetLast: income, not treasury;
			// unit/building/wonder cost and the retained net production sum.
			v, known := nativeScoreRetainedStrength(cursor)
			if !known {
				return "", fmt.Errorf("missing retained score strength: %w", ErrNativeSourceTurnCallbacksUnavailable)
			}
			fact.strength = v
			strength += v
		}
	}
	if slots[0] == nil || !isBarbarianPlayer(state, slots[0].player.ID) || f.Feats > 0 && feats != int64(len(state.AchievedFeatIDs)) {
		return "", fmt.Errorf("unbound score roster or feat history: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	if _, err := nativePipelineCityOrder(state); err != nil {
		return "", fmt.Errorf("score city roster: %w", err)
	}
	for _, city := range state.Cities {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		fact := byOwner[city.OwnerID]
		if fact == nil || city.Population < 1 || city.Population > math.MaxInt32 {
			return "", ErrNativeSourceTurnCallbacksUnavailable
		}
		if *fact.player.NativeIndex == 0 {
			continue
		}
		pop := int64(city.Population)
		fact.pop += pop
		population += pop
		switch {
		case pop < 30:
			fact.cities[0]++
		case pop < 100:
			fact.cities[1]++
		case pop < 500:
			fact.cities[2]++
		default:
			fact.cities[3]++
		}
	}
	if f.Wonders > 0 {
		seen := make(map[string]bool, len(state.Wonders))
		for _, wonder := range state.Wonders {
			if wonder.Destroyed {
				continue
			}
			fact := byOwner[wonder.OwnerID]
			definition, known := runtime.ProductionDefinition(wonder.ID)
			if fact == nil || !known || definition.Kind != ProductionWonder || seen[wonder.ID] {
				return "", ErrNativeSourceTurnCallbacksUnavailable
			}
			seen[wonder.ID] = true
			fact.wonders++ // Obsolescence doesn't clear Player::m_builtWonders.
		}
	}
	if population > math.MaxInt32 || strength < math.MinInt32 || strength > math.MaxInt32 {
		return "", ErrNativeSourceTurnCallbacksUnavailable
	}
	winner, best := "", int64(-1)
	for _, fact := range slots[1:] {
		if fact == nil || fact.player.Lifecycle != PlayerActive {
			continue
		}
		n := fact.nation
		if f.Advances > 0 {
			seen := make(map[string]bool, len(n.Advances))
			for _, id := range n.Advances {
				if _, known := runtime.Advance(id); !known || seen[id] {
					return "", ErrNativeSourceTurnCallbacksUnavailable
				}
				seen[id] = true
			}
		}
		score := nativeScorePoints(int64(len(n.Advances)), f.Advances) + nativeScorePoints(fact.wonders, f.Wonders)
		score += nativeScorePoints(int64(n.NativeScoreHistory.Feats), f.Feats) + nativeScorePoints(int64(n.NativeScoreHistory.CitiesRecaptured), f.CitiesRecaptured)
		for i, factor := range [...]int32{f.Cities0To30, f.Cities30To100, f.Cities100To500, f.Cities500Plus} {
			score += nativeScorePoints(fact.cities[i], factor)
		}
		popShare, err := nativeScoreShare(fact.pop, population, f.Population)
		if err != nil {
			return "", err
		}
		rankShare, err := nativeScoreShare(fact.strength, strength, f.Rank)
		if err != nil {
			return "", err
		}
		score += popShare + rankShare
		score += nativeScorePoints(conquered[fact.player.ID], f.OpponentsConquered)
		// Victory type is still game-in-progress.
		if score > math.MaxInt32 {
			return "", ErrNativeSourceTurnCallbacksUnavailable
		}
		if score > best { // Retail only replaces the incumbent on strict >.
			winner, best = fact.player.ID, score
		}
	}
	if winner == "" {
		return "", ErrNativeSourceTurnCallbacksUnavailable
	}
	return winner, nil
}

func nativeScoreRetainedStrength(cursor *NativeParticipantCursor) (int64, bool) {
	if cursor.Strengths == nil || cursor.SourceRound == nil {
		return 0, false
	}
	records := cursor.Strengths.Records
	if len(records) == 0 {
		return 0, *cursor.SourceRound == 0 // Genuine untouched constructor (CTP-STRENGTH-001).
	}
	last := records[len(records)-1]
	if last.Callback.PlayerRound != *cursor.SourceRound {
		return 0, false
	}
	var total int64
	for _, category := range [...]int{10, 4, 11, 12, 13} {
		value := last.Sections[category].Value
		if value == nil {
			return 0, false
		}
		total += int64(*value)
	}
	return total, total >= math.MinInt32 && total <= math.MaxInt32
}

func nativeScorePoints(count int64, factor int32) int64 {
	return nativeScoreWeighted(count, factor, 1)
}

func nativeScoreShare(value, total int64, factor int32) (int64, error) {
	if total <= 0 || factor == 0 {
		return 0, nil
	}
	if value > math.MaxInt32/100 || value < math.MinInt32/100 {
		return 0, fmt.Errorf("source score share exceeds signed numerator: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	return nativeScoreWeighted(100*value/total, factor, 100), nil
}

func nativeScoreWeighted(count int64, factor int32, divisor int64) int64 {
	if count <= 0 || factor <= 0 {
		return 0
	}
	const overflow = math.MaxInt32 + 1
	if count > (overflow*divisor-1)/int64(factor) {
		return overflow // The winner calculation rejects a total this large.
	}
	return count * int64(factor) / divisor
}
