package memorysql

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"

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
func (c *conn) patchWorld(args []driver.NamedValue, batch bool) (driver.Result, error) {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	game := intArg(args, 2)
	rev := intArg(args, 3)
	turn, ok := c.store.turns[game]
	if !ok || intArgFromValue(turn[9]) != 1 || intArgFromValue(turn[10]) != rev || intArgFromValue(turn[11]) != intArg(args, 5) {
		return driver.RowsAffected(0), nil
	}
	if batch {
		if err := c.store.checkBatchHistory(game, rev, intArg(args, 5), intArg(args, 4), intArg(args, 1)); err != nil {
			return nil, err
		}
	} else if intArg(args, 4) != rev+1 || intArg(args, 1) < intArg(args, 5) {
		return nil, fmt.Errorf("memorysql: invalid single command frontier")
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
	turn[12], turn[11], turn[10] = restored, args[1].Value, intArg(args, 4)
	c.invalidateWorldToken(game)
	if c.tx != nil {
		c.tx.undo = append(c.tx.undo, func() { c.store.turns[game] = previous })
	}
	return driver.RowsAffected(1), nil
}

// Match gameplay_check_batch_history while store.mu protects the staged rows.
func (s *store) checkBatchHistory(game, baseRevision, baseSequence, finalRevision, finalSequence int64) error {
	if finalRevision <= baseRevision || finalSequence < baseSequence {
		return fmt.Errorf("memorysql: invalid batch frontier")
	}
	sequences := map[int64]int64{baseRevision: baseSequence}
	for _, receipt := range s.receipts {
		revision := intArgFromValue(receipt[5])
		if intArgFromValue(receipt[0]) != game || revision <= baseRevision || revision > finalRevision {
			continue
		}
		if _, ok := sequences[revision]; ok {
			return fmt.Errorf("memorysql: duplicate receipt at revision %d", revision)
		}
		sequences[revision] = intArgFromValue(receipt[6])
	}
	if int64(len(sequences)-1) != finalRevision-baseRevision || sequences[finalRevision] != finalSequence {
		return fmt.Errorf("memorysql: incomplete batch receipts")
	}
	counts := map[int64]int64{}
	for key, event := range s.events {
		revision, seq := intArgFromValue(event[2]), intArgFromValue(event[1])
		if intArgFromValue(event[0]) != game || revision <= baseRevision || revision > finalRevision {
			continue
		}
		eventID, _ := event[4].(string)
		previous := sequences[revision-1]
		if _, ok := s.outbox[key]; !ok || strings.TrimSpace(eventID) == "" || seq <= previous || seq > sequences[revision] || intArgFromValue(event[3]) != seq-previous-1 {
			return fmt.Errorf("memorysql: invalid batch event %s", key)
		}
		counts[revision]++
	}
	for revision, seq := range sequences {
		if revision != baseRevision && counts[revision] != seq-sequences[revision-1] {
			return fmt.Errorf("memorysql: nonconsecutive events at revision %d", revision)
		}
	}
	return nil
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
