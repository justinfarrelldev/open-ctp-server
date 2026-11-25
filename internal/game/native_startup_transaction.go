package game

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/world"
)

// The caller owns the ORIGINAL startup transaction and must roll it back on ANY
// constructor/canonical/persistence failure. No independently committed account,
// placeholder identity rebinding or later pin/profile inference is permitted.
func initialNativeGameplayStateInTx(ctx context.Context, tx *sqlx.Tx, snapshot world.WorldSnapshot, style string, pin engine.RulesPin, players []GamePlayer) (engine.State, error) {
	if ctx == nil || tx == nil {
		return engine.State{}, fmt.Errorf("native startup requires original transaction/context")
	}
	if err := ctx.Err(); err != nil {
		return engine.State{}, err
	}
	runtime, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
	if err != nil {
		return engine.State{}, err
	}
	if snapshot.GameID < 1 || runtime.NativeController == nil || runtime.NativeController.Version != rules.NativeParticipantLifecycleVersion || runtime.NativePhysicalOrderVersion != rules.NativePhysicalOrderVersion {
		return engine.State{}, fmt.Errorf("native startup source/physical profile unavailable")
	}
	// Native source0 InitPlayer happens even in Risk0. This dormant managed
	// membership grants no units, extra resources, knowledge or physical action.
	var accountID int64
	if err := tx.QueryRowxContext(ctx, insertManagedAIAccountQuery, "Barbarians", fmt.Sprintf("barbarians-game-%d@open-ctp.local", snapshot.GameID)).Scan(&accountID); err != nil {
		return engine.State{}, fmt.Errorf("provision native source0 account: %w", err)
	}
	if accountID < 1 {
		return engine.State{}, fmt.Errorf("native source0 managed account identity invalid")
	}
	if _, err := tx.ExecContext(ctx, insertBarbarianActorQuery, snapshot.GameID, accountID); err != nil {
		return engine.State{}, fmt.Errorf("provision native source0 membership: %w", err)
	}
	options := NativeConstructionOptions{NeutralPlayerID: fmt.Sprintf("account-%d", accountID)}
	// Explicit trusted server-source-v1 adapter policy, independent of HTTP turn
	// style and the roster-derived NetworkGame victory restriction.
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		options.SourceHostPolicy = engine.NativeSourceHostStandaloneHeadless
	}
	return initialGameplayStateWithNativeSetup(ctx, snapshot, style, pin, players, options)
}
