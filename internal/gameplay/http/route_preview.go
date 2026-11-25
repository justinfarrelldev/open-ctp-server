package gameplayhttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/justinfarrelldev/open-ctp-server/internal/auth"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type routePreviewReader interface {
	PreviewRoute(context.Context, *auth.Session, int64, visibility.RoutePreviewRequest) (*visibility.UnitRoutePreview, error)
}

// This POST carries a bounded authenticated read query, not a command envelope.
// It deliberately accepts no actor, execution ID, idempotency or source-work data.
func (h *Handler) serveRoutePreview(w http.ResponseWriter, r *http.Request, gameID int64) {
	w.Header().Set("Cache-Control", "no-store")
	reader, ok := h.executor.(routePreviewReader)
	if !ok {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	sessionID, q, err := decodeRoutePreviewRequest(r.Body)
	if err != nil {
		writeBodyError(w, err)
		return
	}
	session, err := h.authenticate(w, r, request{SessionID: &sessionID})
	if err != nil {
		return
	}
	result, err := reader.PreviewRoute(r.Context(), session, gameID, q)
	if r.Context().Err() != nil {
		return
	}
	if err != nil {
		writeRejection(w, err)
		return
	}
	raw, err := json.Marshal(result)
	if err != nil || len(raw) > 64<<20 {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	if err := r.Context().Err(); err != nil {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Gameplay-Read-Mode", "route-preview-v1")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}
func decodeRoutePreviewRequest(input io.Reader) (int64, visibility.RoutePreviewRequest, error) {
	var session int64
	var q visibility.RoutePreviewRequest
	fields := map[string]any{"session_id": &session, "expected_revision": &q.ExpectedRevision, "content_hash": &q.ContentHash, "unit_id": &q.UnitID, "target_x": &q.TargetX, "target_y": &q.TargetY}
	decoder := json.NewDecoder(input)
	token, err := decoder.Token()
	if err != nil {
		return 0, q, err
	}
	if token != json.Delim('{') {
		return 0, q, errors.New("route query requires object")
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return 0, q, err
		}
		key, ok := token.(string)
		if !ok {
			return 0, q, errors.New("invalid route query key")
		}
		target, known := fields[key]
		if !known {
			return 0, q, errors.New("unknown/duplicate route query field")
		}
		delete(fields, key)
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return 0, q, err
		}
		if string(raw) == "null" {
			return 0, q, errors.New("null route query field")
		}
		if err := json.Unmarshal(raw, target); err != nil {
			return 0, q, err
		}
	}
	if len(fields) != 0 {
		return 0, q, errors.New("missing route query field")
	}
	if _, err := decoder.Token(); err != nil {
		return 0, q, err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		var oversized *http.MaxBytesError
		if errors.As(err, &oversized) {
			return 0, q, err
		}
		return 0, q, errors.New("trailing route query data")
	}
	if session <= 0 {
		return 0, q, errors.New("invalid route session")
	}
	return session, q, nil
}
