package gameplayhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestNativeResearchStopRoutesPreserveExactTermsAndOrdinaryActorAuthority(t *testing.T) {
	for _, tc := range []struct{ route, kind, terms string }{{"propose-agreement", engine.CommandProposeAgreement, `"proposal_id":"stop","target_player_id":"b","kind":"offer-stop-research","advance_id":"Z"`}, {"cancel-research-stop", engine.CommandCancelResearchStop, `"target_player_id":"b"`}} {
		t.Run(tc.route, func(t *testing.T) {
			executor := &recordingExecutor{}
			body := `{"session_id":1,"expected_revision":2,"idempotency_key":"key","command_id":"stop",` + tc.terms + `}`
			recorder := httptest.NewRecorder()
			authenticatedHandler(executor).ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/game/9/"+tc.route, strings.NewReader(body)))
			if recorder.Code != http.StatusOK || executor.calls != 1 || executor.request.Type != tc.kind {
				t.Fatal("native ordinary research-stop route/terms not admitted", recorder.Code, recorder.Body.String())
			}
			if tc.route == "propose-agreement" && !strings.Contains(string(executor.request.Payload), `"advance_id":"Z"`) {
				t.Fatal("HTTP route dropped exact native advance term")
			}
			bad := strings.TrimSuffix(body, "}") + `,"actor_player_id":"foreign"}`
			rejected := httptest.NewRecorder()
			authenticatedHandler(executor).ServeHTTP(rejected, httptest.NewRequest(http.MethodPost, "/game/9/"+tc.route, strings.NewReader(bad)))
			if rejected.Code != http.StatusBadRequest || executor.calls != 1 {
				t.Fatal("new route weakened closed/server-derived actor authority")
			}
		})
	}
}
