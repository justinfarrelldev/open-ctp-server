package gameplayhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/auth"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type routePreviewRecordingReader struct {
	recordingExecutor
	reads int
	query visibility.RoutePreviewRequest
	actor int
}

func (r *routePreviewRecordingReader) PreviewRoute(_ context.Context, s *auth.Session, _ int64, q visibility.RoutePreviewRequest) (*visibility.UnitRoutePreview, error) {
	r.reads++
	r.query = q
	r.actor = s.AccountID
	return &visibility.UnitRoutePreview{Version: visibility.UnitRoutePreviewVersion, Status: "unknown", Legs: []visibility.RoutePreviewLeg{}}, nil
}
func TestRoutePreviewHTTPStrictBoundedReadNeverDelegatesMutation(t *testing.T) {
	valid := `{"session_id":7,"expected_revision":0,"content_hash":"hash","unit_id":"unit","target_x":0,"target_y":0}`
	cases := []struct {
		name, body string
		status     int
	}{{"valid-zero-coordinates", valid, http.StatusOK}, {"duplicate", strings.Replace(valid, `"target_x":0`, `"target_x":1,"target_x":0`, 1), http.StatusBadRequest}, {"missing", strings.Replace(valid, `,"target_x":0`, "", 1), http.StatusBadRequest}, {"null", strings.Replace(valid, `"target_x":0`, `"target_x":null`, 1), http.StatusBadRequest}, {"alias", strings.Replace(valid, `"unit_id":`, `"Unit_ID":`, 1), http.StatusBadRequest}, {"actor", strings.TrimSuffix(valid, "}") + `,"actor_player_id":"victim"}`, http.StatusBadRequest}, {"controller", strings.TrimSuffix(valid, "}") + `,"controller":"ai"}`, http.StatusBadRequest}, {"command-authority", strings.TrimSuffix(valid, "}") + `,"idempotency_key":"key","command_id":"command"}`, http.StatusBadRequest}, {"trailing", valid + `{}`, http.StatusBadRequest}, {"array", `[]`, http.StatusBadRequest}, {"oversized", strings.Replace(valid, `"unit"`, `"`+strings.Repeat("x", 5000)+`"`, 1), http.StatusRequestEntityTooLarge}}
	for _, row := range cases {
		t.Run(row.name, func(t *testing.T) {
			reader := &routePreviewRecordingReader{}
			authCalls := 0
			handler := &Handler{executor: reader, authenticate: func(_ http.ResponseWriter, _ *http.Request, r request) (*auth.Session, error) {
				authCalls++
				if r.SessionID == nil || *r.SessionID != 7 {
					t.Fatal("query lost authenticated identity")
				}
				return &auth.Session{AccountID: 7, ExpiresAt: time.Now().Add(time.Hour)}, nil
			}}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/game/9/route-preview", strings.NewReader(row.body)))
			if response.Code != row.status || reader.calls != 0 || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("read query status/mutation dispatch changed", response.Code, response.Body.String(), reader.calls)
			}
			if row.status == http.StatusOK {
				if reader.reads != 1 || authCalls != 1 || reader.actor != 7 || reader.query.TargetX != 0 || reader.query.TargetY != 0 || response.Header().Get("Cache-Control") != "no-store" || strings.Contains(response.Body.String(), "receipt_id") {
					t.Fatal("read contract became command/cached response")
				}
			} else if reader.reads != 0 || authCalls != 0 {
				t.Fatal("malformed/authority data reached authenticated reader")
			}
		})
	}
}
