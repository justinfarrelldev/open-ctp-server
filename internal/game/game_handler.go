package game

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/jmoiron/sqlx"
	auth "github.com/justinfarrelldev/open-ctp-server/internal/auth"
)

type statusTrackingResponseWriter struct {
	http.ResponseWriter
	statusCode  int
	wroteHeader bool
	wroteBody   bool
}

func (w *statusTrackingResponseWriter) WriteHeader(statusCode int) {
	if !w.wroteHeader {
		w.statusCode = statusCode
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *statusTrackingResponseWriter) Write(body []byte) (int, error) {
	if !w.wroteHeader {
		w.statusCode = http.StatusOK
		w.wroteHeader = true
	}
	w.wroteBody = true
	return w.ResponseWriter.Write(body)
}

func handleGameHandlerError(w *statusTrackingResponseWriter, err error) {
	if err == nil || w.wroteBody {
		return
	}

	if w.wroteHeader {
		_, _ = w.ResponseWriter.Write([]byte(err.Error()))
		return
	}

	http.Error(w.ResponseWriter, err.Error(), http.StatusInternalServerError)
}

func writeGameStatusError(w http.ResponseWriter, status int, message string) error {
	w.WriteHeader(status)
	return &statusError{message: message}
}

type statusError struct {
	message string
}

func (e *statusError) Error() string {
	return e.message
}

var setupQuotedValue = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|'[^']*'`)

// Setup refusals must be diagnosable in full builds, not only debug logs. Do
// not pass requests here: URLs, query sessions, headers and bodies are secrets.
func handleGameSetupHandlerError(w *statusTrackingResponseWriter, err error, operation string) {
	if err != nil {
		status := w.statusCode
		if !w.wroteHeader {
			status = http.StatusInternalServerError
		}
		slog.Warn("game setup request rejected", "operation", operation, "status", status, "reason", setupRejectionReason(err, status), "error_type", fmt.Sprintf("%T", err))
	}
	handleGameHandlerError(w, err)
}

func setupRejectionReason(err error, status int) string {
	for _, safe := range []error{auth.ErrSessionIDRequired, auth.ErrInvalidSessionID, auth.ErrInvalidBodySessionID, auth.ErrSessionNotFound, auth.ErrSessionExpired} {
		if errors.Is(err, safe) {
			return safe.Error()
		}
	}
	var public *statusError
	if status < 500 && errors.As(err, &public) {
		message := public.Error()
		if strings.HasPrefix(message, "an error occurred while decoding the request body:") {
			return "invalid request body (JSON syntax, types or unknown fields)"
		}
		// Validation messages are public, but quoted client-supplied values are not
		// useful diagnostics. Bound and redact them, including escaped JSON strings.
		message = setupQuotedValue.ReplaceAllString(message, "<redacted>")
		const limit = 512
		if len(message) > limit {
			return message[:limit] + "..."
		}
		return message
	}
	// Arbitrary database/internal error strings can contain credentials, SQL or
	// request values. Report the known server stage, NEVER raw backend detail.
	for _, stage := range []string{"an error occurred while retrieving the session", "an error occurred while starting game creation", "an error occurred while storing the game", "an error occurred while starting game update", "an error occurred while getting the game", "an error occurred while locking the game", "an error occurred while getting game players", "an error occurred while generating the initial world seed", "an error occurred while normalizing world generation input", "an error occurred while generating world", "an error occurred while storing the initial world", "an error occurred while updating the game", "an error occurred while finalizing game update", "an error occurred while finalizing game creation"} {
		if strings.HasPrefix(err.Error(), stage) {
			return stage
		}
	}
	return "internal setup failure"
}

func CreateGameHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := CreateGame(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "create_game")
}

func GetGameHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := GetGame(trackedWriter, r, db, store)
	handleGameHandlerError(trackedWriter, err)
}

func UpdateGameHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := UpdateGame(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "update_game")
}

func DeleteGameHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := DeleteGame(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "delete_game")
}

func RenameGameHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := RenameGame(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "rename_game")
}

func LockGameHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := LockGame(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "lock_game")
}

func SetGamePublicHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := SetPublic(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "set_public")
}

func UpdateGameStyleHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := UpdateStyle(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "update_style")
}

func UpdateGameRulesHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := UpdateRules(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "update_rules")
}

func UpdateGameExclusionsHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := UpdateExclusions(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "update_exclusions")
}

func AddAIHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := AddAI(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "add_ai")
}

func KickGamePlayerHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := KickGamePlayer(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "kick_player")
}

func SelectGameCountryHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := SelectGameCountry(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "select_country")
}

func UpdateGameStartingSettlersHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := UpdateGameStartingSettlers(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "update_starting_settlers")
}

func UpdateGameStartingGoldHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := UpdateGameStartingGold(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "update_starting_gold")
}

func UpdateGamePingHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := UpdateGamePing(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "update_ping")
}

func StartGameHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := StartGame(trackedWriter, r, db, store)
	handleGameSetupHandlerError(trackedWriter, err, "start_game")
}

func GetWorldHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := GetWorld(trackedWriter, r, db, store)
	handleGameHandlerError(trackedWriter, err)
}

func GetWorldSpaceLayerHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := GetWorldSpaceLayer(trackedWriter, r, db, store)
	handleGameHandlerError(trackedWriter, err)
}

func GetWorldRatingsHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := GetWorldRatings(trackedWriter, r, db, store)
	handleGameHandlerError(trackedWriter, err)
}

func GetWorldPollutionHandler(w http.ResponseWriter, r *http.Request, db *sqlx.DB, store *auth.SessionStore) {
	trackedWriter := &statusTrackingResponseWriter{ResponseWriter: w}
	err := GetWorldPollution(trackedWriter, r, db, store)
	handleGameHandlerError(trackedWriter, err)
}
