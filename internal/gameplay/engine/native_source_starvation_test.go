package engine

import (
	"strconv"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestCityBeginDefersStarvationLoss(t *testing.T) {
	for _, pop := range []int{3, 1} {
		t.Run(strconv.Itoa(pop), func(t *testing.T) {
			s, r := nativeSourceTradeCitiesFixture(t, func(r *rules.RuntimeRules) {
				for i := range r.Movement.Terrains {
					r.Movement.Terrains[i].Food = 0
				}
			})
			c, _ := cityByID(s, "source")
			c.Population = pop
			c.StarvationTurns = 0
			session := enterNativeSourceCityTradeBegin(t, &s, r)
			if err := session.runCityBeginEvent(callbackNeedsAdmission); err != nil {
				t.Fatal(err)
			}
			c, _ = cityByID(s, "source")
			q := s.NativeSourceTurn.Events.Queue
			if c.Population != pop || len(q) == 0 || q[len(q)-1].Kind != NativeSourceEventKillPop {
				t.Fatalf("missing deferred starvation: food %v growth %v queue %+v", c.NativeEconomy.FoodDelta, c.NativeEconomy.GrowthRate, q)
			}
			raw, err := CanonicalStateJSON(s)
			if err != nil {
				t.Fatal(err)
			}
			s, err = DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			session.processing = false
			if _, err = session.runInline(); err != nil {
				t.Fatal(err)
			}
			c, alive := cityByID(s, "source")
			if pop == 1 {
				if alive {
					t.Fatal("starving last citizen left city alive")
				}
				return
			}
			if !alive || c.Population != pop-1 || c.NativeEconomy.TurnState.StarvationSerial != 0 {
				t.Fatal("starvation did not consume one citizen")
			}
		})
	}
}
