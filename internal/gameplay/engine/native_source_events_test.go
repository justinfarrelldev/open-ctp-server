package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceEventFrontierRequiresActualEnqueueNotPhysicalStagePermission(t *testing.T) {
	state := nativeSourceTurnFixture(t, turns.ModeSequential)
	if _, err := CurrentNativeSourceCallbackReference(state, "zzz", NativeSourceCallbackMatchResources); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatal("three-stage frame minted scheduler context", err)
	}
	rt, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	rt.NativeSourceEventsVersion = rules.NativeSourceEventsVersion
	// Fixture opt-in is before replaying the genuine initial constructor; it
	// does not repin existing actual birth/callback state.
	fresh := nativeParticipantLifecycleFixture(t)
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*rt)
	if err != nil {
		t.Fatal(err)
	}
	fresh.Rules.Definitions, fresh.Rules.ContentHash, fresh.AIControl.RulesHash = raw, hash, hash
	fresh.Phase.Mode = turns.ModeSequential
	fresh.Tiles = state.Tiles
	for n, actor := range []string{"zzz", "aaa"} {
		fresh, err = ConstructNativeParticipant(context.Background(), fresh, NativeParticipantSetup{PlayerID: actor, NationID: "nation-" + actor, CivilizationID: "CIV", NativeIndex: n + 1, Controller: ControllerHuman})
		if err != nil {
			t.Fatal(err)
		}
	}
	program, err := rt.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeDiplomaticGenesis(&fresh, program); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativePhysicalOrder(&fresh); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeSourceTurn(&fresh); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeSourceEvents(&fresh); err != nil {
		t.Fatal(err)
	}
	frontier := fresh.NativeSourceTurn.Events
	if frontier == nil || frontier.Current != nil || len(frontier.Queue) != 1 || frontier.Queue[0].Kind != NativeSourceEventBeginTurn || frontier.Queue[0].Actor != "zzz" || frontier.Queue[0].Turn != 1 || frontier.Queue[0].Serial != 1 || frontier.NextSerial != 2 || frontier.Consumed != 0 {
		t.Fatal("not genuine pending first BeginTurn", frontier)
	}
	if _, err := CurrentNativeSourceCallbackReference(fresh, "zzz", NativeSourceCallbackMatchResources); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatal("pending Begin became task issuance", err)
	}
	raw, err = CanonicalStateJSON(fresh)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	loaded.NativeSourceTurn.Events.Queue[0].Actor = "aaa"
	if fresh.NativeSourceTurn.Events.Queue[0].Actor != "zzz" {
		t.Fatal("source queue aliases clone")
	}
	if err := InitializeNativeSourceEvents(&fresh); err == nil {
		t.Fatal("source event queue initialized twice")
	}
	for _, change := range [][2]string{{`"source_round":0`, `"source_round":null`}, {`"source_round":0`, `"source_round":-1`}, {`"source_round":0`, `"source_round":0,"source_round":0`}, {`"events":{`, `"events":null,"events":{`}, {`"next_serial":2`, `"next_serial":null`}, {`"kind":"begin-turn"`, `"kind":"caller-handler"`}} {
		bad := bytes.Replace(raw, []byte(change[0]), []byte(change[1]), 1)
		if bytes.Equal(raw, bad) {
			t.Fatal("fixture did not alter source event graph")
		}
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("malformed event graph admitted", change)
		}
	}
	for _, change := range [][2]string{{`"native_source_events_version":"ctp2-source-event-frontier-v1"`, `"native_source_events_version":null`}, {`"native_source_events_version":"ctp2-source-event-frontier-v1"`, `"Native_Source_Events_Version":"ctp2-source-event-frontier-v1"`}, {`"native_source_events_version":"ctp2-source-event-frontier-v1"`, `"native_source_events_version":"ctp2-source-event-frontier-v1","native_source_events_version":"ctp2-source-event-frontier-v1"`}} {
		bad := bytes.Replace(fresh.Rules.Definitions, []byte(change[0]), []byte(change[1]), 1)
		if bytes.Equal(bad, fresh.Rules.Definitions) {
			t.Fatal("selector test did not mutate rules")
		}
		sum := sha256.Sum256(bad)
		if _, err := rules.CompileRuntime(bad, fmt.Sprintf("%x", sum)); err == nil {
			t.Fatal("ambiguous event selector accepted", change)
		}
	}
	if _, err := prepareNativeParticipantProgress(fresh, Command{ActorPlayerID: "zzz", Type: CommandSetGovernment}, rt, Sources{}); !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) {
		t.Fatal("human body bypassed pending genuine Begin", err)
	}
	if _, err := CurrentNativeSourceClock(fresh); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatal("pending begin supplied clock", err)
	}
	prior := nationForID(&fresh, nationForPlayer(fresh, "zzz")).NativeParticipant
	if err := beginNativeSourceEvent(&fresh); err != nil {
		t.Fatal(err)
	}
	if *prior.SourceRound != 0 || nationForID(&fresh, nationForPlayer(fresh, "zzz")).NativeParticipant == prior {
		t.Fatal("BeginTurn advanced its predecessor's participant in place")
	}
	clock, err := CurrentNativeSourceClock(fresh)
	if err != nil {
		t.Fatal(err)
	}
	if clock.LogicalTurn() != 1 || clock.PlayerRound() != 1 || clock.Actor() != "zzz" || clock.Callback() != NativeSourceCallbackPlayerBegin {
		t.Fatal("not actual Begin event entry clock", clock)
	}
	if err := ValidateNativeSourceClock(fresh, clock, NativeSourceCallbackPlayerBegin, "zzz"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateNativeSourceClock(fresh, clock, NativeSourceCallbackDiplomatAttributes, "zzz"); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatal("clock granted future DIP callback", err)
	}
	if _, err := CurrentNativeSourceCallbackReference(fresh, "zzz", NativeSourceCallbackMatchResources); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatal("Begin entry supplied scheduling permission", err)
	}
	if err := beginNativeSourceEvent(&fresh); err == nil {
		t.Fatal("source Begin round assigned twice")
	}
	if actual := nationForID(&fresh, "nation-aaa").NativeParticipant.SourceRound; actual == nil || *actual != 0 {
		t.Fatal("queued first actor advanced another actor round", actual)
	}
	probe, err := cloneOwnedState(fresh)
	if err != nil {
		t.Fatal(err)
	}
	probe.NativeSourcePreflight = true
	if _, err := CurrentNativeSourceClock(probe); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatal("probe obtained source clock", err)
	}
	if err := enterNativeSourceFrame(&fresh, NativeSourceStagePhysicalResolution, "zzz"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateNativeSourceClock(fresh, clock, NativeSourceCallbackPlayerBegin, "zzz"); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatal("stale callback clock survived physical frame", err)
	}
	var ref NativeSourceCallbackReference
	if err := json.Unmarshal([]byte(`{}`), &ref); err == nil {
		t.Fatal("empty callback reference admitted")
	}
}

// This is the genuine late-birth leaf, not a claim that missing intervening
// source events have run. Logical DOB stays9/R42/S71; Player ctor round is0.
func TestNativeSourceRoundActualLateConstructorDistinctFromBirthFrontier(t *testing.T) {
	base := nativeSourceTurnFixture(t, turns.ModeSequential)
	rt := mustNativeBirthRuntime(t, base)
	rt.NativeSourceEventsVersion = rules.NativeSourceEventsVersion
	state := nativeParticipantLifecycleFixture(t)
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*rt)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash, state.AIControl.RulesHash = raw, hash, hash
	state, err = ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rt.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeDiplomaticGenesis(&state, program); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativePhysicalOrder(&state); err != nil {
		t.Fatal(err)
	}
	state.Phase.Turn = 9
	state.Revision = 42
	state.EventSequence = 71
	state.Barbarians = &BarbarianState{PlayerID: "actual-managed-neutral"}
	if err := ensureBarbarianActor(&state, mustNativeBirthRuntime(t, state)); err != nil {
		t.Fatal(err)
	}
	cursor, err := OwnNativeParticipantCursor(state, "actual-managed-neutral")
	if err != nil {
		t.Fatal(err)
	}
	if cursor == nil || cursor.SourceRound == nil || *cursor.SourceRound != 0 || cursor.Turn != 9 || cursor.Genesis.Turn != 9 || cursor.Genesis.Revision != 42 || cursor.Genesis.Sequence != 71 {
		t.Fatal("ctor/source round laundered logical birth", cursor)
	}
	*cursor.SourceRound = 12
	actual, err := OwnNativeParticipantCursor(state, "actual-managed-neutral")
	if err != nil || *actual.SourceRound != 0 {
		t.Fatal("source clock aliases owned cursor", err)
	}
	if _, err := CurrentNativeSourceClock(state); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatal("ctor0 alone minted active clock", err)
	}
}
