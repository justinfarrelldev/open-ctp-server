package onboarding

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/memorysql"
	"github.com/justinfarrelldev/open-ctp-server/internal/game"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestPublicCivilizationLeaderPersistsAcrossSetupStartupAndRestart(t *testing.T) {
	t.Setenv("OPEN_CTP_RULES_MODE", "retail")
	t.Setenv("OPEN_CTP_RETAIL_GAMEDATA", filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "gamedata"))
	database, _, err := memorysql.Open(t.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	db := sqlx.NewDb(database, memorysql.DriverName)
	seed := func() (int64, error) { return 808, nil }
	runtime := NewPublicRuntime(db, deterministicSources(t), seed)
	server := httptest.NewServer(runtime.Handler)
	defer server.Close()
	client := HTTPClient{BaseURL: server.URL, Client: &http.Client{}}
	ctx := context.Background()
	owner, err := client.Signup(ctx, "Account name, not leader", "leader-owner@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	gameID, err := client.CreateGame(ctx, owner, 0, "Title, not leader")
	if err != nil {
		t.Fatal(err)
	}
	var roster game.Game
	body := map[string]any{"game_id": gameID, "session_id": owner.Session, "country": "Greeks", "leader_name": "  Queen Zoë  "}
	if err := client.request(ctx, "POST", "/game/select_country", body, &roster); err != nil {
		t.Fatal(err)
	}
	if len(roster.Players) != 1 || roster.Players[0].LeaderName != "Queen Zoë" {
		t.Fatalf("setup leader missing: %+v", roster.Players)
	}
	delete(body, "leader_name")
	if err := client.request(ctx, "POST", "/game/select_country", body, &roster); err != nil {
		t.Fatal(err)
	}
	if roster.Players[0].LeaderName != "Queen Zoë" {
		t.Fatal("omitted leader cleared persisted name")
	}
	body["leader_name"] = ""
	if err := client.request(ctx, "POST", "/game/select_country", body, &roster); err != nil {
		t.Fatal(err)
	}
	if roster.Players[0].LeaderName != "" {
		t.Fatal("empty leader didn't restore default")
	}
	body["leader_name"] = "Queen Zoë"
	if err := client.request(ctx, "POST", "/game/select_country", body, nil); err != nil {
		t.Fatal(err)
	}
	if err := client.request(ctx, "POST", "/game/add_ai", map[string]any{"game_id": gameID, "session_id": owner.Session, "country": "Romans", "name": "Separate AI account", "leader_name": "Livia"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := client.StartGame(ctx, owner, gameID); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := db.GetContext(ctx, &raw, `SELECT canonical_state_json::text FROM world_turn_states WHERE game_id = $1 AND state_schema_version = 1`, gameID); err != nil {
		t.Fatal(err)
	}
	state, err := engine.DecodeCanonicalStateJSON([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, n := range state.Nations {
		names[n.LeaderName] = true
	}
	if !names["Queen Zoë"] || !names["Livia"] {
		t.Fatalf("started leader names=%v", names)
	}
	// Reconstruct the runtime from persisted SQL, not a cached startup object.
	restarted := NewPublicRuntime(db, deterministicSources(t), seed)
	restartServer := httptest.NewServer(restarted.Handler)
	defer restartServer.Close()
	client.BaseURL = restartServer.URL
	projected, err := client.ReadProjectedWorld(ctx, owner, gameID)
	if err != nil {
		t.Fatal(err)
	}
	var p visibility.Projection
	if err := json.Unmarshal(projected, &p); err != nil {
		t.Fatal(err)
	}
	names = map[string]bool{}
	for _, player := range p.Players {
		names[player.LeaderName] = true
	}
	if !names["Queen Zoë"] || !names["Livia"] {
		t.Fatalf("restart projection leaders=%v", names)
	}
	if err := client.request(ctx, "POST", "/game/select_country", body, nil); err == nil {
		t.Fatal("leader mutated after start")
	}
}
