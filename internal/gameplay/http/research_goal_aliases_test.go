package gameplayhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestNativeResearchObjectGoalRoutePreservesTypedRecordAndServerActor(t *testing.T) {
	executor := &recordingExecutor{}
	body := `{"session_id":1,"expected_revision":2,"idempotency_key":"key","command_id":"alias","database":"building","record_id":"B_ALIAS"}`
	out := httptest.NewRecorder()
	authenticatedHandler(executor).ServeHTTP(out, httptest.NewRequest(http.MethodPost, "/game/9/set-research-object-goal", strings.NewReader(body)))
	if out.Code != http.StatusOK || executor.calls != 1 || executor.request.Type != engine.CommandSetResearchObjectGoal || !strings.Contains(string(executor.request.Payload), `"database":"building"`) || !strings.Contains(string(executor.request.Payload), `"record_id":"B_ALIAS"`) {
		t.Fatal("ordinary alias route lost bound terms", out.Code, out.Body.String())
	}
	for _, field := range []string{`"actor_player_id":"foreign"`, `"advance_id":"foreign"`} {
		bad := strings.TrimSuffix(body, "}") + "," + field + "}"
		rejected := httptest.NewRecorder()
		authenticatedHandler(executor).ServeHTTP(rejected, httptest.NewRequest(http.MethodPost, "/game/9/set-research-object-goal", strings.NewReader(bad)))
		if rejected.Code != http.StatusBadRequest || executor.calls != 1 {
			t.Fatal("alias route allowed payload authority injection")
		}
	}
}
