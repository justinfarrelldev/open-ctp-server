package memorysql

import (
	"database/sql/driver"
	"encoding/json"
	"sort"
)

// Deliberately spell out the supported production SQL rather than accepting a
// broad prefix or importing the query constant: new/changed SQL stays fail-closed
// until this adapter implements its exact semantics. Discovery reveals only
// scheduling fields; returning whole worlds would mask privacy/performance bugs.
const aiSchedulingSQL = `SELECT state.game_id, state.revision,
 COALESCE(state.canonical_state_json->>'diplomatic_reply_actor', '') AS diplomatic_reply_actor,
 COALESCE(NOT (state.canonical_state_json ? 'diplomatic_reply_actor')
 AND state.canonical_state_json #>> '{native_source_turn,stage}' = 'source-dispatch'
 AND ((state.canonical_state_json->'diplomatic_proposals'->0) IS NOT NULL
 OR jsonb_path_exists(state.canonical_state_json, '$.native_diplomacy.actors[*].negotiations ? (@.outstanding_proposals > 0)')), false) AS recover_diplomatic_reply,
 jsonb_build_object(
 'players', state.canonical_state_json->'players',
 'barbarians',jsonb_build_object('player_id',state.canonical_state_json #> '{barbarians,player_id}'),
 'phase', state.canonical_state_json->'phase',
 'policy', jsonb_build_object(
 'stage', state.canonical_state_json #> '{policy,stage}',
 'early_ends', state.canonical_state_json #> '{policy,early_ends}'),
 'terminal', state.canonical_state_json->'terminal'
 )::text AS canonical_state_json,
 COALESCE(state.canonical_state_json #>> '{native_source_turn,events,selected_actor}','') AS native_selected_actor
 FROM gameplay_ai_discovery_sections AS state JOIN games ON games.id = state.game_id
 WHERE state.state_schema_version = 1 AND games.status = 'started'`

type aiSchedulingJSON struct {
	Barbarians struct {
		PlayerID string `json:"player_id"`
	} `json:"barbarians"`
	Players json.RawMessage `json:"players"`
	Phase   json.RawMessage `json:"phase"`
	Policy  struct {
		Stage     json.RawMessage `json:"stage"`
		EarlyEnds json.RawMessage `json:"early_ends"`
	} `json:"policy"`
	Terminal json.RawMessage `json:"terminal"`
}

// query holds the store mutex before entering this read-only adapter.
func (c *conn) aiSchedulingRows(targeted bool, args []driver.NamedValue) (driver.Rows, error) {
	values := make([][]driver.Value, 0)
	for gameID, turn := range c.store.turns {
		game, ok := c.store.games[gameID]
		if !ok || game.status != "started" || targeted && gameID != intArg(args, 0) {
			continue
		}
		canonical, ok := turn[12].(string)
		if !ok {
			canonical = string(turn[12].([]byte))
		}
		var metadata aiSchedulingJSON
		if err := json.Unmarshal([]byte(canonical), &metadata); err != nil {
			return nil, err
		}
		var selection struct {
			Reply     *string           `json:"diplomatic_reply_actor"`
			Proposals []json.RawMessage `json:"diplomatic_proposals"`
			Diplomacy struct {
				Actors []struct {
					Negotiations struct {
						Outstanding int `json:"outstanding_proposals"`
					} `json:"negotiations"`
				} `json:"actors"`
			} `json:"native_diplomacy"`
			Turn struct {
				Stage  string `json:"stage"`
				Events struct {
					SelectedActor string `json:"selected_actor"`
				} `json:"events"`
			} `json:"native_source_turn"`
		}
		if err := json.Unmarshal([]byte(canonical), &selection); err != nil {
			return nil, err
		}
		raw, err := json.Marshal(metadata)
		if err != nil {
			return nil, err
		}
		reply := ""
		if selection.Reply != nil {
			reply = *selection.Reply
		}
		pending := len(selection.Proposals) > 0
		for _, actor := range selection.Diplomacy.Actors {
			pending = pending || actor.Negotiations.Outstanding > 0
		}
		recoverReply := selection.Reply == nil && selection.Turn.Stage == "source-dispatch" && pending
		values = append(values, []driver.Value{int64(gameID), turn[10], reply, recoverReply, string(raw), selection.Turn.Events.SelectedActor})
	}
	sort.Slice(values, func(i, j int) bool { return intArgFromValue(values[i][0]) < intArgFromValue(values[j][0]) })
	return &rows{columns: []string{"game_id", "revision", "diplomatic_reply_actor", "recover_diplomatic_reply", "canonical_state_json", "native_selected_actor"}, values: values}, nil
}
