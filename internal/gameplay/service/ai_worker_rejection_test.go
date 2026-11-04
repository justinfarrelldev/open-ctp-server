package service

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	gameplaystore "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

type repeatedWorkerStore struct {
	aggregates []gameplaystore.StartedAggregate
}

func (store *repeatedWorkerStore) FindStartedGameplayAggregates() ([]gameplaystore.StartedAggregate, error) {
	return append([]gameplaystore.StartedAggregate(nil), store.aggregates...), nil
}
func rejectedWorkerFixture(t *testing.T, status int) (*AIWorker, *fakeAIDriver, *repeatedWorkerStore) {
	t.Helper()
	state := aiWorkerState("sequential", 0, nil, []engine.Player{{ID: "account-2", Lifecycle: engine.PlayerActive, Controller: engine.ControllerAI}}, []string{"account-2"})
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	store := &repeatedWorkerStore{aggregates: []gameplaystore.StartedAggregate{{GameID: 44, Revision: 7, CanonicalStateJSON: raw}}}
	driver := &fakeAIDriver{err: commandError(status, "SECRET raw payload/backend rejection details")}
	return NewAIWorker(store, driver), driver, store
}
func captureWorkerDiagnostics(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&out, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &out
}
func TestAIWorkerRejectedUnchangedRevisionAttemptedOncePerRunWithoutPassing(t *testing.T) {
	captureWorkerDiagnostics(t)
	worker, driver, store := rejectedWorkerFixture(t, 422)
	other := store.aggregates[0]
	other.GameID = 45
	store.aggregates = append(store.aggregates, other)
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(driver.calls) != 2 || driver.calls[0].gameID != 44 || driver.calls[1].gameID != 45 {
		t.Fatal("unchanged rejected actor burned drive budget/starved another game", driver.calls)
	}
}
func TestAIWorkerRejectedSameRevisionAcrossAllFourTurnModes(t *testing.T) {
	captureWorkerDiagnostics(t)
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		t.Run(mode, func(t *testing.T) {
			worker, driver, store := rejectedWorkerFixture(t, 422)
			var state engine.State
			if err := json.Unmarshal(store.aggregates[0].CanonicalStateJSON, &state); err != nil {
				t.Fatal(err)
			}
			state.Phase.Mode = mode
			state.Policy.Stage = "planning"
			raw, err := json.Marshal(state)
			if err != nil {
				t.Fatal(err)
			}
			store.aggregates[0].CanonicalStateJSON = raw
			if err := worker.RunOnce(context.Background()); err != nil {
				t.Fatal(err)
			}
			if len(driver.calls) != 1 {
				t.Fatal("rejected unchanged phase retried in same run", mode, len(driver.calls))
			}
		})
	}
}

func TestAIWorkerRejectedChoiceDiagnosticsAreAggregatedSafeAndRevisionScoped(t *testing.T) {
	out := captureWorkerDiagnostics(t)
	worker, driver, store := rejectedWorkerFixture(t, 422)
	worker.MaxDrives = 1
	for n := 0; n < 11; n++ {
		if err := worker.RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatal("repeated planner rejection was silent or unbounded, expected attempts1/2/4/8", out.String())
	}
	for n, line := range lines {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatal(err)
		}
		if record["attempts"] != float64(uint64(1)<<uint(n)) || record["game_id"] != float64(44) || record["revision"] != float64(7) || record["status"] != float64(422) {
			t.Fatal("wrong aggregated rejection identity/counter", record)
		}
	}
	if strings.Contains(out.String(), "SECRET") || strings.Contains(out.String(), "payload") || strings.Contains(out.String(), "backend") {
		t.Fatal("diagnostic leaked private rejection details", out.String())
	}
	store.aggregates[0].Revision = 8
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(driver.calls) != 12 || strings.Count(out.String(), "\n") != 5 {
		t.Fatal("new revision failed to retry/reset diagnostics")
	}
}
func TestAIWorkerRejectionDiagnosticRetentionFIFOAndConcurrentCounters(t *testing.T) {
	var tracker aiRejectionDiagnostics
	for n := 0; n < maxAIRejectionDiagnostics; n++ {
		tracker.record(aiRejectionKey{gameID: int64(n), status: 422})
	}
	first := aiRejectionKey{gameID: 0, status: 422}
	tracker.record(first)
	tracker.record(aiRejectionKey{gameID: maxAIRejectionDiagnostics, status: 422})
	if len(tracker.attempts) != maxAIRejectionDiagnostics || len(tracker.order) != maxAIRejectionDiagnostics {
		t.Fatal("unbounded diagnostic retention")
	}
	if _, found := tracker.attempts[first]; found {
		t.Fatal("hit incorrectly promoted FIFO entry")
	}
	var concurrent aiRejectionDiagnostics
	key := aiRejectionKey{gameID: 44, revision: 7, status: 422}
	var wg sync.WaitGroup
	for n := 0; n < 64; n++ {
		wg.Add(1)
		go func() { defer wg.Done(); concurrent.record(key) }()
	}
	wg.Wait()
	if concurrent.attempts[key] != 64 {
		t.Fatal("concurrent diagnostic increments lost", concurrent.attempts[key])
	}
	concurrent.attempts[key] = ^uint64(0)
	if count, emit := concurrent.record(key); count != ^uint64(0) || emit {
		t.Fatal("saturated counter wrapped/spammed", count, emit)
	}
}

func TestAIWorkerRejectionHugeActorUsesBoundedDigestNotRawString(t *testing.T) {
	out := captureWorkerDiagnostics(t)
	worker, _, _ := rejectedWorkerFixture(t, 422)
	worker.recordRejectedChoice(dueAIPlayer{GameID: 44, Revision: 7, PlayerID: strings.Repeat("SECRET", 10000)}, 422)
	if strings.Contains(out.String(), "SECRET") || !strings.Contains(out.String(), "player_sha256") || out.Len() > 512 {
		t.Fatal("oversized actor retained/logged verbatim", out.Len())
	}
}

func TestAIWorkerTransientStaleConflictQuietButRepeatedSameRevisionVisible(t *testing.T) {
	out := captureWorkerDiagnostics(t)
	worker, _, _ := rejectedWorkerFixture(t, 409)
	worker.MaxDrives = 1
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatal("normal stale race should remain quiet", out.String())
	}
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if out.Len() == 0 {
		t.Fatal("repeated unchanged409 remained silent")
	}
}
