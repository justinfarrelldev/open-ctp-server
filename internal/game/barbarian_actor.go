package game

import (
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const insertBarbarianActorQuery = `INSERT INTO game_players (game_id, account_id, country, controller_kind, is_barbarian) VALUES ($1, $2, 'Barbarians', 'ai', TRUE)`

// The ordinary AI gateway requires persisted membership and command receipts.
// Provision a passwordless system account in the SAME startup transaction rather
// than introducing a privileged bypass for synthetic/non-member command actors.
func provisionBarbarians(tx *sqlx.Tx, gameID int64, state *engine.State, runtime *rules.RuntimeRules) error {
	if runtime == nil || runtime.Risk == nil || runtime.Risk.MaxHutBarbarians == 0 && runtime.Risk.MaxSpontaneousBarbarians == 0 {
		return nil
	}
	var accountID int64
	if err := tx.QueryRowx(insertManagedAIAccountQuery, "Barbarians", fmt.Sprintf("barbarians-game-%d@open-ctp.local", gameID)).Scan(&accountID); err != nil {
		return fmt.Errorf("provision barbarian account: %w", err)
	}
	if _, err := tx.Exec(insertBarbarianActorQuery, gameID, accountID); err != nil {
		return fmt.Errorf("provision barbarian controller: %w", err)
	}
	playerID := fmt.Sprintf("account-%d", accountID)
	if state.Barbarians == nil {
		initialized, err := engine.InitializeBarbarianPolicy(*state, runtime, playerID, nil)
		if err != nil {
			return fmt.Errorf("initialize barbarian civilization: %w", err)
		}
		*state = initialized
	} else {
		previousID := state.Barbarians.PlayerID
		metadata := *state.Barbarians
		metadata.PlayerID = playerID
		state.Barbarians = &metadata
		state.Fog = append([]engine.FogObservation(nil), state.Fog...)
		for i := range state.Fog {
			if state.Fog[i].PlayerID == previousID {
				state.Fog[i].PlayerID = playerID
			}
		}
	}
	return nil
}
