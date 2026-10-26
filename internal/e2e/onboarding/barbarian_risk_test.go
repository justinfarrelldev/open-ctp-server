package onboarding

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/memorysql"
	"github.com/justinfarrelldev/open-ctp-server/internal/game"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestPublicBarbarianRiskSpawnsPersistedNeutralAIWithoutTakingEmpireSlot(t *testing.T) {
	t.Setenv("OPEN_CTP_RULES_MODE", "retail")
	t.Setenv("OPEN_CTP_RETAIL_GAMEDATA", filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "gamedata"))
	database, telemetry, err := memorysql.Open(t.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	db := sqlx.NewDb(database, memorysql.DriverName)
	seed := func() (int64, error) { return 101, nil }
	runtime := NewPublicRuntime(db, deterministicSources(t), seed)
	server := httptest.NewServer(runtime.Handler)
	defer server.Close()
	client := HTTPClient{BaseURL: server.URL, Client: &http.Client{}}
	ctx := context.Background()
	owner, err := client.Signup(ctx, "risk-owner", "risk-owner@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	lobbyID, err := client.CreateLobby(ctx, owner, "risk-lobby")
	if err != nil {
		t.Fatal(err)
	}
	guest, err := client.Signup(ctx, "risk-guest", "risk-guest@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.JoinLobby(ctx, guest, lobbyID); err != nil {
		t.Fatal(err)
	}
	gameID, err := client.CreateGame(ctx, owner, lobbyID, "risk-game")
	if err != nil {
		t.Fatal(err)
	}
	wet := 50
	if err := client.ConfigureGame(ctx, owner, gameID, GameSetup{Style: "sequential", MapSize: "duel", Climate: "temperate", Wetness: &wet, RulesJSON: `["barbarian-risk:raging-hordes","bloodlust:on","pollution:off"]`}); err != nil {
		t.Fatal(err)
	}
	if err := client.SelectCountry(ctx, owner, gameID, "Greeks"); err != nil {
		t.Fatal(err)
	}
	if err := client.SelectCountry(ctx, guest, gameID, "Romans"); err != nil {
		t.Fatal(err)
	}
	var roster game.Game
	if err := client.request(ctx, "POST", "/game/start_game", map[string]any{"session_id": owner.Session, "game_id": gameID}, &roster); err != nil {
		t.Fatal(err)
	}
	if len(roster.Players) != 2 {
		t.Fatalf("neutral controller consumed an empire slot: %+v", roster.Players)
	}
	actors := map[string]Actor{fmt.Sprintf("account-%d", roster.Players[0].AccountID): owner, fmt.Sprintf("account-%d", roster.Players[1].AccountID): guest}
	read := func() engine.State {
		t.Helper()
		var raw string
		if err := db.GetContext(ctx, &raw, `SELECT canonical_state_json::text FROM world_turn_states WHERE game_id = $1 AND state_schema_version = 1`, gameID); err != nil {
			t.Fatal(err)
		}
		state, err := engine.DecodeCanonicalStateJSON([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	state := read()
	if state.Barbarians == nil {
		t.Fatal("risk setup didn't persist neutral controller metadata")
	}
	for commands := 0; commands < 240 && len(state.Players) == 2; commands++ {
		active := state.Phase.ActivePlayerOrder[state.Phase.ActivePlayerIndex]
		actor, ok := actors[active]
		if !ok {
			t.Fatalf("unexpected active actor %s", active)
		}
		if _, err := client.GameplayCommand(ctx, actor, gameID, "pass", state.Revision, fmt.Sprintf("risk-pass-%d", commands), nil); err != nil {
			t.Fatal(err)
		}
		state = read()
		if state.Phase.Turn <= 20 && len(state.Players) != 2 {
			t.Fatal("barbarians appeared before original first round 20")
		}
	}
	if len(state.Players) != 3 {
		t.Fatalf("no deterministic risk spawn by turn %d", state.Phase.Turn)
	}
	neutral := state.Barbarians.PlayerID
	if state.Phase.ActivePlayerOrder[state.Phase.ActivePlayerIndex] != neutral {
		t.Fatal("new-year barbarian actor was not scheduled first")
	}
	restarted := RestartPublicRuntime(db, deterministicSources(t), seed)
	if _, err := restarted.Driver.Drive(ctx, gameID, neutral, state.Revision); err != nil {
		t.Fatalf("neutral actor cannot use ordinary persisted AI command gateway: %v", err)
	}
	after := read()
	if after.Revision <= state.Revision {
		t.Fatal("neutral AI did not execute commands after restart")
	}
	if after.Phase.Turn == state.Phase.Turn && after.Phase.ActivePlayerOrder[after.Phase.ActivePlayerIndex] == neutral {
		t.Fatal("neutral AI failed to close its turn")
	}

	if telemetry.Unknown != nil {
		t.Fatal(telemetry.Unknown)
	}
}
