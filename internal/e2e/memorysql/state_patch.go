package memorysql

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

func jsonParameter(v driver.Value) ([]byte, error) {
	switch x := v.(type) {
	case string:
		return []byte(x), nil
	case []byte:
		return x, nil
	default:
		return nil, fmt.Errorf("expected JSON, got %T", v)
	}
}
func (c *conn) patchWorld(args []driver.NamedValue) (driver.Result, error) {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	game := intArg(args, 2)
	rev := intArg(args, 3)
	turn, ok := c.store.turns[game]
	if !ok || intArgFromValue(turn[10]) != rev {
		return driver.RowsAffected(0), nil
	}
	raw, err := jsonParameter(turn[12])
	if err != nil {
		return nil, err
	}
	d, err := stateparts.Split(raw)
	if err != nil {
		return nil, err
	}
	raw, err = jsonParameter(args[0].Value)
	if err != nil {
		return nil, err
	}
	var p stateparts.Patch
	if err = json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	for _, k := range p.Delete {
		delete(d, k)
	}
	for _, r := range p.Set {
		d[r.Key] = r.Value
	}
	restored, err := stateparts.Join(d)
	if err != nil {
		return nil, err
	}
	previous := append([]driver.Value(nil), turn...)
	turn[12], turn[11], turn[10] = restored, args[1].Value, rev+1
	c.invalidateWorldToken(game)
	if c.tx != nil {
		c.tx.undo = append(c.tx.undo, func() { c.store.turns[game] = previous })
	}
	return driver.RowsAffected(1), nil
}

// Called with store.mu held. Rolled-back tokens are never reissued.
func (c *conn) invalidateWorldToken(gameID int64) {
	old, exists := c.store.worldTokens[gameID]
	c.store.nextWorldToken++
	c.store.worldTokens[gameID] = c.store.nextWorldToken
	if c.tx != nil {
		c.tx.undo = append(c.tx.undo, func() {
			if exists {
				c.store.worldTokens[gameID] = old
			} else {
				delete(c.store.worldTokens, gameID)
			}
		})
	}
}
