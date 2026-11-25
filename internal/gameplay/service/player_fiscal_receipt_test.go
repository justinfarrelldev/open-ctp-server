package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestFirstFiscalCommandReceiptsOnlyTheOwnersNewRate(t *testing.T) {
	db, err := rules.LoadRetailRulesFromDirectory(filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "gamedata"))
	if err != nil {
		t.Skip("released rules unavailable:", err)
	}
	runtime := rules.ProjectRetailRuntime(db)
	runtime.PlayerFiscalInitialization, err = rules.ProjectPlayerFiscalInitialization(db)
	if err != nil {
		t.Fatal(err)
	}
	runtime.ProductionTimingVersion = rules.OwnerProductionCadenceVersion
	runtime.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	defs, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state := testState()
	state.Rules = engine.RulesPin{Version: runtime.CompatibilityVersion, ContentHash: hash, Definitions: defs}
	state.Nations = []engine.Nation{{ID: "nation-a"}, {ID: "nation-b"}}
	state.Players = append(state.Players, engine.Player{ID: "8", NationID: "nation-b", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman})
	state.Phase.ActivePlayerOrder = append(state.Phase.ActivePlayerOrder, "8")
	state.StartingAdvancesInitialized = true
	state, err = engine.InitializePlayerFiscalState(state)
	if err != nil {
		t.Fatal(err)
	}
	before, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	svc, mock := newMockService(t)
	req := request()
	req.Type = engine.CommandSetPublicWorksRate
	req.Payload = json.RawMessage(`{"public_works_percent":30}`)
	mock.ExpectBegin()
	expectIdentity(mock, "human")
	mock.ExpectQuery(regexp.QuoteMeta(receiptQuery)).WithArgs(int64(44), int64(7), "key-1").WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(regexp.QuoteMeta(aggregateForUpdateQuery)).WithArgs(int64(44)).WillReturnRows(sqlmock.NewRows([]string{"game_id", "state_schema_version", "revision", "last_event_sequence", "canonical_state_json", "ruleset_canonical_json", "ruleset_content_hash", "ruleset_version"}).AddRow(44, 1, 0, 0, before, defs, hash, state.Rules.Version))
	for _, query := range []string{updateAggregateQuery, insertReceiptQuery, insertEventQuery, insertOutboxQuery, updateGameStatusQuery} {
		mock.ExpectExec(regexp.QuoteMeta(query)).WillReturnResult(sqlmock.NewResult(0, 1))
	}
	mock.ExpectCommit()
	result, err := svc.ExecuteCommand(context.Background(), testSession(), req)
	if err != nil {
		t.Fatal(err)
	}
	var projection visibility.Projection
	if err := json.Unmarshal(result.ViewerProjection, &projection); err != nil {
		t.Fatal(err)
	}
	if projection.Diplomacy == nil || projection.Diplomacy.FiscalRates == nil {
		t.Fatal("owner receipt omitted fiscal rates")
	}
	rates := projection.Diplomacy.FiscalRates
	if rates.PlayerID != "7" || rates.PublicWorksPercent == nil || *rates.PublicWorksPercent != 30 || rates.SciencePercent == nil || rates.MaxSciencePercent == nil || *rates.SciencePercent != *rates.MaxSciencePercent {
		t.Fatal("wrong owner or first-turn fiscal rates", rates)
	}
	_, stored, err := encodeStoredResult(result)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectBegin()
	expectIdentity(mock, "human")
	mock.ExpectQuery(regexp.QuoteMeta(receiptQuery)).WithArgs(int64(44), int64(7), "key-1").WillReturnRows(sqlmock.NewRows([]string{"game_id", "actor_player_id", "idempotency_key", "payload_sha256", "result_json", "resulting_revision", "resulting_event_sequence"}).AddRow(44, 7, "key-1", payloadHash(req), stored, result.Revision, result.EventCursor))
	mock.ExpectCommit()
	replay, err := svc.ExecuteCommand(context.Background(), testSession(), req)
	if err != nil || !bytes.Equal(replay.Receipt, result.Receipt) {
		t.Fatal("reconnected owner did not get exact fiscal command receipt", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
