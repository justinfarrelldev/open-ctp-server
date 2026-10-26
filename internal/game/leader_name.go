package game

import (
	"fmt"
	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Called only after the game row is locked and setup/actor authorization has
// succeeded. Nil preserves an existing custom name; empty restores the default.
func updateSetupLeaderName(tx *sqlx.Tx, gameID, accountID int64, name *string) error {
	if name == nil {
		return nil
	}
	normalized, err := rules.NormalizeLeaderName(*name)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE game_players SET leader_name = $1, updated_at = NOW() WHERE game_id = $2 AND account_id = $3`, normalized, gameID, accountID); err != nil {
		return fmt.Errorf("update civilization leader name: %w", err)
	}
	return nil
}
