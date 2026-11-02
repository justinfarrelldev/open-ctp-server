package game

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func captureSetupWarnings(t *testing.T) *bytes.Buffer {
	t.Helper()
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &output
}
func TestSetupRejectionLogsProductionWarningAndPreservesResponse(t *testing.T) {
	output := captureSetupWarnings(t)
	request := httptest.NewRequest(http.MethodGet, "/game/update_rules?session_id=SECRET-SESSION", nil)
	request.Header.Set("Authorization", "Bearer SECRET-AUTH")
	response := httptest.NewRecorder()
	UpdateGameRulesHandler(response, request, nil, nil)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "POST") {
		t.Fatal(response.Code, response.Body.String())
	}
	var entry struct {
		Level, Msg, Operation, Reason string
		Status                        int
	}
	if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
		t.Fatal("setup refusal missing from production logs", output.String(), err)
	}
	if entry.Level != "WARN" || entry.Msg != "game setup request rejected" || entry.Operation != "update_rules" || entry.Status != 400 || !strings.Contains(entry.Reason, "POST") {
		t.Fatal(entry)
	}
	if strings.Contains(output.String(), "SECRET-") {
		t.Fatal("request credentials entered logs", output.String())
	}
}
func TestSetupRejectionNeverLogsBodyOrDecodeValue(t *testing.T) {
	output := captureSetupWarnings(t)
	request := httptest.NewRequest(http.MethodPost, "/game/update_rules", strings.NewReader(`{"PRIVATE-REQUEST-FIELD":"SECRET-BODY","session_id":123456789}`))
	response := httptest.NewRecorder()
	UpdateGameRulesHandler(response, request, nil, nil)
	if response.Code != 400 {
		t.Fatal(response.Code, response.Body.String())
	}
	if !strings.Contains(output.String(), "request body") || strings.Contains(output.String(), "PRIVATE-REQUEST-FIELD") || strings.Contains(output.String(), "SECRET-BODY") || strings.Contains(output.String(), "123456789") {
		t.Fatal("decode diagnostics absent or disclosed values", output.String())
	}
}
func TestSetupRejectionInternalStagesRedactBackendDetailsAndSuccessIsSilent(t *testing.T) {
	output := captureSetupWarnings(t)
	response := httptest.NewRecorder()
	tracked := &statusTrackingResponseWriter{ResponseWriter: response}
	handleGameSetupHandlerError(tracked, nil, "start_game")
	if output.Len() != 0 || response.Body.Len() != 0 {
		t.Fatal("successful request logged as refusal", output.String())
	}
	handleGameSetupHandlerError(tracked, errors.New("an error occurred while storing the initial world for game 44: postgres://SECRET-PASSWORD@db"), "start_game")
	if response.Code != 500 || !strings.Contains(output.String(), "storing the initial world") || strings.Contains(output.String(), "SECRET-PASSWORD") {
		t.Fatal(response.Code, output.String())
	}
	output.Reset()
	response = httptest.NewRecorder()
	tracked = &statusTrackingResponseWriter{ResponseWriter: response}
	handleGameSetupHandlerError(tracked, errors.New("SECRET-INTERNAL-DETAIL"), "start_game")
	if !strings.Contains(output.String(), "internal setup failure") || strings.Contains(output.String(), "SECRET-INTERNAL-DETAIL") {
		t.Fatal(output.String())
	}
}
func TestSetupRejectionRedactsQuotedPublicValuesAndBoundsReason(t *testing.T) {
	output := captureSetupWarnings(t)
	response := httptest.NewRecorder()
	tracked := &statusTrackingResponseWriter{ResponseWriter: response}
	err := writeGameStatusError(tracked, 400, `unsupported game style "PRIVATE-SETTING"`)
	handleGameSetupHandlerError(tracked, err, "update_style")
	if strings.Contains(output.String(), "PRIVATE-SETTING") || !strings.Contains(output.String(), "unsupported game style") {
		t.Fatal(output.String())
	}
	reason := setupRejectionReason(&statusError{message: strings.Repeat("x", 4096)}, 400)
	if len(reason) > 515 {
		t.Fatal("unbounded client-error log", len(reason))
	}
}
func TestSetupRejectionMissingSessionIsDiagnosedWithoutStore(t *testing.T) {
	output := captureSetupWarnings(t)
	request := httptest.NewRequest(http.MethodPost, "/game/update_rules", strings.NewReader(`{"game_id":44,"rules_json":[]}`))
	response := httptest.NewRecorder()
	UpdateGameRulesHandler(response, request, nil, nil)
	if response.Code != 401 || !strings.Contains(output.String(), "a valid session_id must be specified") {
		t.Fatal(response.Code, output.String())
	}
}
