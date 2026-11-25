package engine

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceRunNewYearMessagesPublishesScoreAtConfiguredDeadline(t *testing.T) {
	state, runtime := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) {
		r.DifficultyEffects().Score = &rules.DifficultyScoreFactors{Feats: 100}
		r.NativeTurnConstants.NewYear.EndYear = 2200 // Same callback as the first warning.
		r.Victory = []rules.RuntimeVictory{{ID: "score_2300"}}
	})
	legacy := state
	legacy.Phase.Turn = runtime.Calendar.FinalTurn
	if scoreWinner(legacy, runtime) != "normal" {
		t.Fatal("fixture did not exercise the legacy yield winner")
	}
	if got, reason := evaluateVictory(legacy, runtime); got != "" || reason != "" {
		t.Fatalf("legacy evaluator selected a native victory: %q %q", got, reason)
	}
	state.Cities = nil
	feat := rules.RuntimeFeatDefinition{ID: "TEST", Duration: 1, Effects: []rules.RuntimeStarterEffect{{Kind: EffectHappiness, Value: 1}}}
	if !applyRuntimeFeat(&state, nationForID(&state, "nation-robot"), feat) {
		t.Fatal("failed to award retained feat")
	}
	nationForID(&state, "nation-robot").Effects = nil // Scoring survives effect expiry.
	state.AIControl.Players = []AIPlayerWork{aiWork(t, "robot", 1, 1, "pending")}
	for turn := 1; turn <= 2; turn++ {
		session, ref := nativeSourceYearCallback(t, &state, runtime, turn)
		if err := session.startNativeSourceYear(ref); err != nil {
			t.Fatalf("StartNewYear turn %d: %v", turn, err)
		}
		if turn == 1 && state.Terminal.Ended {
			t.Fatal("ended on the incoming rather than retained source round")
		}
		if turn == 2 {
			if err := session.finishNativeSourceScoreEnd(ref); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := state.Terminal; got != (TerminalState{Ended: true, Reason: "score_2300", WinningPlayerID: "robot"}) || state.Victory.WinnerNationID != "nation-robot" || !state.Phase.ResolutionLocked || state.NativeSourceTurn.Events.Current != nil || len(state.NativeSourceTurn.Events.Queue) != 0 || len(state.Notifications) != 1 || state.Pollution.History[0] != 54 {
		t.Fatalf("wrong canonical terminal outcome: %+v %+v %+v", got, state.Victory, state.NativeSourceTurn.Events)
	}
	if err := validateNativeSourceScoreState(state, runtime); err == nil {
		t.Fatal("annual terminal receipt passed without the ending actor's PlayerEnd record")
	}
	// This scoped callback fixture skipped the ordinary PASS prefix. Supply
	// structurally bound PlayerBegin/PlayerEnd receipts for the codec check.
	robot := nationForID(&state, "nation-robot")
	round := int32(1)
	robot.NativeParticipant.SourceRound = &round
	lastEnd := *state.Pollution.Native.SourceEnd
	lastEnd.Actor, lastEnd.EventActor = "robot", "robot"
	lastEnd.NativeIdentityHash, lastEnd.ParticipantInvocation = robot.NativeParticipant.NativeIdentityHash, robot.NativeParticipant.Invocation
	lastEnd.Callback, lastEnd.CallbackOrdinal = NativeSourceCallbackPlayerEnd, 0
	lastEnd.FrameGeneration--
	lastBegin := lastEnd
	lastBegin.EventKind, lastBegin.Callback = NativeSourceEventBeginTurn, NativeSourceCallbackPlayerBegin
	lastBegin.EventSerial--
	lastBegin.FrameGeneration--
	robot.NativeEconomy.TurnFlags = &NativePlayerTurnFlags{Version: nativePlayerTurnFlagsVersion, IsTurnOver: true, LastBegin: &lastBegin, LastEnd: &lastEnd}
	next, events, _, err := finalizeNativeSourceActorEnd(state, Command{Type: CommandPass, ActorPlayerID: "robot", ID: "pass"}, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(next.AIControl.Players) != 0 || len(events) != 1 || events[0].Type != EventTerminal || !reflect.DeepEqual(events[0].Payload, terminalPayload(&next)) {
		t.Fatalf("score did not use canonical cleanup and safe terminal envelope: %+v %+v", next.AIControl, events)
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	torn, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	flags := nationForID(&torn, "nation-robot").NativeEconomy.TurnFlags
	endReceipt := flags.LastEnd
	flags.LastEnd, flags.IsTurnOver = nil, false
	if err := ValidateState(torn); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatalf("reloaded terminal lost its ending actor receipt: %v", err)
	}
	flags.LastEnd, flags.IsTurnOver = endReceipt, true
	torn.Terminal.WinningPlayerID, torn.Victory.WinnerNationID = "normal", "nation-normal"
	if err := ValidateState(torn); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatalf("contradictory score outcome was accepted: %v", err)
	}
}

func TestNativeSourceScoreKnownFactsAndNativeSlotTie(t *testing.T) {
	state, runtime := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) {
		r.DifficultyEffects().Score = &rules.DifficultyScoreFactors{CitiesRecaptured: 50}
	})
	state.Cities = nil
	state.Players[1], state.Players[2] = state.Players[2], state.Players[1] // Canonical slice order is not source order.
	winner, err := nativeSourceScoreWinner(context.Background(), state, runtime)
	if err != nil || winner != "normal" {
		t.Fatalf("valid all-zero score must still choose the first live non-neutral slot: %q %v", winner, err)
	}
	recordNativeScoreCityTransfer(&state, City{OwnerID: "robot", FounderID: "robot"}, "normal", true, runtime)
	if winner, err := nativeSourceScoreWinner(context.Background(), state, runtime); winner != "robot" || err != nil {
		t.Fatalf("first recapture did not change the authoritative winner: %q %v", winner, err)
	}
	nation := nationForID(&state, "nation-robot")
	nation.NativeScoreHistory = nil // Old history cannot be populated during a scoring read.
	if winner, err := nativeSourceScoreWinner(context.Background(), state, runtime); winner != "" || !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) {
		t.Fatalf("unknown cumulative category selected a winner: %q %v", winner, err)
	}
}

func TestNativeSourceScoreShareRejectsUnrepresentableSourceNumerator(t *testing.T) {
	const largest = 21_474_836
	if _, err := nativeScoreShare(largest, largest+1, 10); err != nil {
		t.Fatalf("representable numerator rejected: %v", err)
	}
	if _, err := nativeScoreShare(largest+1, largest+1, 10); err == nil {
		t.Fatal("source score numerator wrapped beyond its signed width")
	}
}

func TestNativeSourceScoreRankUsesRetainedScoreCppSectionsAndTruncation(t *testing.T) {
	round := int32(3)
	cursor := NativeParticipantCursor{SourceRound: &round, Strengths: &NativeParticipantStrengths{Records: []NativeStrengthRecord{{Callback: NativeSourceCallbackReference{PlayerRound: round}}}}}
	last := &cursor.Strengths.Records[0]
	for _, k := range []int{1, 4, 10, 11, 12, 13} {
		last.Sections[k].Value = copyMapValue(&round)
	}
	strength, known := nativeScoreRetainedStrength(&cursor)
	share, shareErr := nativeScoreShare(strength, 22, 105)
	if !known || strength != 15 || share != 71 || shareErr != nil {
		t.Fatalf("incorrect retained rank or percent truncation: %d %v", strength, known)
	}
	last.Sections[13].Value = nil
	if _, known := nativeScoreRetainedStrength(&cursor); known {
		t.Fatal("unavailable production was treated as zero")
	}
}
