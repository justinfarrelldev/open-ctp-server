package engine

import (
	"context"
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
)

// These are UpdateAttributes' own cached summaries, not a second Map brain or
// proof that the rest of UpdateAttributes/source DIP handlers completed.
type NativeDiplomaticAttributeSummary struct {
	TradeValues *[]NativeDiplomaticTradeValue `json:"trade_values,omitempty"`
	Callback    NativeSourceCallbackReference `json:"callback"`
	MapCallback NativeSourceCallbackReference `json:"map_callback"`
	FriendCount *int32                        `json:"friend_count,omitempty"`
	EnemyCount  *int32                        `json:"enemy_count,omitempty"`
	FriendPower *int32                        `json:"friend_power,omitempty"`
	EnemyThreat *int32                        `json:"enemy_threat,omitempty"`
	Estimated   bool                          `json:"estimated"`
}

func (p *NativeDiplomaticAttributeSummary) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticAttributeSummary
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeDiplomaticAttributeSummary(next)
	return nil
}
func cloneNativeDiplomaticAttributeSummary(p *NativeDiplomaticAttributeSummary) *NativeDiplomaticAttributeSummary {
	if p == nil {
		return nil
	}
	next := *p
	next.TradeValues = cloneNativeDiplomaticTradeValues(p.TradeValues)
	next.FriendCount = copyMapValue(p.FriendCount)
	next.EnemyCount = copyMapValue(p.EnemyCount)
	next.FriendPower = copyMapValue(p.FriendPower)
	next.EnemyThreat = copyMapValue(p.EnemyThreat)
	return &next
}

// References do not create the producer result. Only the canonical result
// installed by the existing engine-origin Map admission can satisfy this link.
func nativeDiplomaticMapForAttributes(state State, ref NativeSourceCallbackReference) (*NativeParticipantMapAnalysis, error) {
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	cursor, err := nativeParticipantCursorFor(state, ref.Actor, runtime)
	if err != nil || cursor == nil || cursor.MapAnalysis == nil {
		return nil, ErrNativeDiplomaticParticipantUnavailable
	}
	result := cursor.MapAnalysis
	if err := validateNativeParticipantMap(state, cursor); err != nil {
		return nil, err
	}
	before := result.Callback
	if !nativeAttributeMapReferencesMatch(before, ref) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return result, nil
}
func nativeAttributeMapReferencesMatch(before, after NativeSourceCallbackReference) bool {
	if before.Callback != NativeSourceCallbackMapAnalysis || after.Callback != NativeSourceCallbackDiplomatAttributes || before.EventKind != NativeSourceEventBeginTurn || before.FrameStage != NativeSourceStageCallback || before.EventActor != before.Actor || before.FrameGeneration >= after.FrameGeneration {
		return false
	}
	// Callback identity and generation change; every other source/actor/pin/
	// invocation field must remain identical, including future reference fields.
	expected := before
	expected.Callback, expected.CallbackOrdinal, expected.FrameGeneration = after.Callback, after.CallbackOrdinal, after.FrameGeneration
	return reflect.DeepEqual(expected, after)
}

// Numeric section model retained for arithmetic tests. Actual source callbacks
// supply the full ordinary contact predicate below, never these modeled bits.
func computeNativeDiplomaticAttributeSummary(ctx context.Context, state State, row NativeDiplomaticParticipant, analysis *NativeParticipantMapAnalysis) (NativeDiplomaticAttributeSummary, error) {
	return computeNativeDiplomaticAttributeSummaryWithContact(ctx, state, row, analysis, func(peer string) (bool, error) {
		relation := relationForPlayers(state, row.PlayerID, peer)
		return relation != nil && relation.Contact, nil
	})
}

func computeNativeDiplomaticAttributeSummaryWithContact(ctx context.Context, state State, row NativeDiplomaticParticipant, analysis *NativeParticipantMapAnalysis, contactWith func(string) (bool, error)) (NativeDiplomaticAttributeSummary, error) {
	var out NativeDiplomaticAttributeSummary
	if ctx == nil {
		return out, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if analysis == nil || contactWith == nil {
		return out, ErrNativeDiplomaticParticipantUnavailable
	}
	out.MapCallback = analysis.Callback
	zero := int32(0)
	out.FriendCount, out.EnemyCount = copyMapValue(&zero), copyMapValue(&zero)
	out.FriendPower, out.EnemyThreat = copyMapValue(&zero), copyMapValue(&zero)
	totals := make(map[string]NativeObservedActorTotals, len(analysis.PeerTotals))
	for _, total := range analysis.PeerTotals {
		if _, dup := totals[total.PlayerID]; dup || total.PlayerID == "" || total.Threat < 0 || total.Threat > math.MaxInt32 || total.Value < 0 || total.Value > math.MaxInt32 {
			return out, fmt.Errorf("invalid observed attribute total")
		}
		totals[total.PlayerID] = total
	}
	add := func(value **int32, amount int64) error {
		if *value == nil {
			return nil
		}
		if amount < 0 || amount > math.MaxInt32-int64(**value) {
			return fmt.Errorf("source attribute summary overflow")
		}
		**value += int32(amount)
		return nil
	}
	for _, peer := range row.Core.Peers {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		player, known := playerByIDValue(state, peer.PlayerID)
		if !known || player.NativeIndex == nil {
			return out, ErrNativeDiplomaticParticipantUnavailable
		}
		if *player.NativeIndex == 0 || player.Lifecycle != PlayerActive {
			continue
		}
		contact, err := contactWith(peer.PlayerID)
		if err != nil {
			return out, err
		}
		if !contact {
			continue
		}
		enemy := playersAtWar(state, row.PlayerID, peer.PlayerID)
		if !enemy && !peer.RegardComplete {
			// The source enemy branch precedes the friend/alliance branch. Unknown
			// regard cannot be bypassed by an independently known alliance.
			out.EnemyCount, out.FriendCount, out.EnemyThreat, out.FriendPower = nil, nil, nil, nil
			continue
		}
		enemy = enemy || peer.Regard.Effective <= diplomacy.DiplomaticColdwarRegard
		friend := !enemy && (peer.Regard.Effective >= diplomacy.DiplomaticFriendRegard || NativeDiplomaticPactActive(state, row.PlayerID, peer.PlayerID, "alliance") || NativeDiplomaticPactActive(state, row.PlayerID, peer.PlayerID, "military-pact"))
		if !enemy && !friend {
			continue
		}
		count, power := &out.FriendCount, &out.FriendPower
		if enemy {
			count, power = &out.EnemyCount, &out.EnemyThreat
		}
		if err := add(count, 1); err != nil {
			return out, err
		}
		total, known := totals[peer.PlayerID]
		if !known {
			*power = nil
			continue
		}
		out.Estimated = out.Estimated || total.Estimated
		if err := add(power, total.Threat); err != nil {
			return out, err
		}
	}
	return out, nil
}

func validateNativeDiplomaticAttributeSummary(state State, row NativeDiplomaticParticipant, cursor *NativeParticipantCursor) error {
	p := row.Attributes
	if p == nil {
		return nil
	}
	if row.LastCallback == nil || cursor == nil || cursor.SourceRound == nil || !nativeAttributeMapReferencesMatch(p.MapCallback, p.Callback) {
		return fmt.Errorf("attribute summary lacks source Map/attribute entry")
	}
	if err := validateNativeDiplomaticTradeValues(state, p); err != nil {
		return err
	}
	ref := p.Callback
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	mapOrdinal, mapKnown := nativeSourceCallbackOrdinal(p.MapCallback.EventKind, p.MapCallback.Callback)
	if !known || !mapKnown || ref.Version != row.LastCallback.Version || ordinal != ref.CallbackOrdinal || mapOrdinal != p.MapCallback.CallbackOrdinal || ref.Actor != row.PlayerID || ref.NativeIdentityHash != row.NativeIdentityHash || ref.RulesHash != state.Rules.ContentHash || state.NativeDiplomacy == nil || ref.ProgramHash != state.NativeDiplomacy.CatalogHash || ref.FrameGeneration == 0 || p.MapCallback.FrameGeneration == 0 || ref.FrameGeneration > row.LastCallback.FrameGeneration || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation || ref.FrameTurn < row.BirthTurn || ref.FrameTurn > state.Phase.Turn || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || ref.EventSerial == 0 || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial {
		return fmt.Errorf("invalid retained attribute summary frontier")
	}
	for _, count := range []*int32{p.FriendCount, p.EnemyCount} {
		if count != nil && (*count < 0 || int(*count) > len(row.Core.Peers)) {
			return fmt.Errorf("invalid diplomatic attribute count")
		}
	}
	if p.FriendCount != nil && p.EnemyCount != nil && int64(*p.FriendCount)+int64(*p.EnemyCount) > int64(len(row.Core.Peers)) {
		return fmt.Errorf("attribute classifications exceed actual peer cohort")
	}
	for _, section := range []struct{ count, power *int32 }{{p.FriendCount, p.FriendPower}, {p.EnemyCount, p.EnemyThreat}} {
		if section.count == nil && section.power != nil || section.count != nil && *section.count == 0 && (section.power == nil || *section.power != 0) {
			return fmt.Errorf("attribute power contradicts classification knownness")
		}
	}
	for _, value := range []*int32{p.FriendPower, p.EnemyThreat} {
		if value != nil && *value < 0 {
			return fmt.Errorf("invalid diplomatic attribute power")
		}
	}
	return nil
}
