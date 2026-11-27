package engine

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestHistoricalExploreLimitsTileReadsNotPolls(t *testing.T) {
	session := hugeExploreBids(t, context.Background())
	state := *session.state
	read := historicalBidRead{observation: state, visible: map[string]bool{state.Tiles[0].ID: true, state.Tiles[3].ID: true}}
	mask := read.visibleCellMask()
	if len(mask) != len(state.Tiles) {
		t.Fatalf("historical search still reads %d tile records for two visible cells", len(state.Tiles))
	}
	for i, ok := range mask {
		if ok != (i == 0 || i == 3) {
			t.Fatalf("wrong visibility at ordinal %d", i)
		}
	}
}

type historicalSearchPoll struct {
	context.Context
	calls, stop int
	at          func(int)
}

func (p *historicalSearchPoll) Err() error {
	p.calls++
	if p.at != nil {
		p.at(p.calls)
	}
	if p.stop == p.calls {
		return context.Canceled
	}
	return nil
}

// This observation's cells have independent IDs/coordinates but still read
// the mutable grid, rules, movement budget and visible tile subrecords.
// The historical optimization must not change the point of a borrowed poll.
func TestHistoricalVisibleSearchKeepsEveryCancellationCheckpoint(t *testing.T) {
	for _, stop := range []int{0, 2, 15, 511, 3000, 9800} {
		run := func(historical bool) (Tile, bool, error, int) {
			c := &historicalSearchPoll{Context: context.Background(), stop: stop}
			b := hugeExploreBids(t, c)
			order := MovementOrder{PlayerID: b.actor, UnitID: "u", ArmyID: "army", UnitIDs: []string{"u"}, TileID: b.state.Units[0].TileID, TargetX: 90}
			r, ok := b.route(order)
			if !ok {
				t.Fatal("fixture has no route")
			}
			c.at = func(n int) {
				if n == 4 {
					r.state.Topology.Height++
				}
			}
			var mask []bool
			if historical {
				mask = (historicalBidRead{observation: r.state, visible: r.visible}).visibleCellMask()
			}
			tile, ready, err := explorePreparedWithCellMask(c, r, true, mask)
			return tile, ready, err, c.calls
		}
		cold, cok, ce, cn := run(false)
		warm, wok, we, wn := run(true)
		if cn != wn || cok != wok || !reflect.DeepEqual(cold, warm) || !errors.Is(we, ce) {
			t.Fatalf("stop %d: historic %s/%t/%v after %d polls, cold %s/%t/%v after %d", stop, warm.ID, wok, we, wn, cold.ID, cok, ce, cn)
		}
		if stop == 0 && cn < 9800 {
			t.Fatal("fixture did not enter borrowed tile scan", cn)
		}
	}
}
