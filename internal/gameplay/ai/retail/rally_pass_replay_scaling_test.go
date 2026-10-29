package retail

import (
	"context"
	"fmt"
	"testing"
)

func TestRallyPassHistoricalCursorReplayIsLinearNotRepeatedRosterCopies(t *testing.T) {
	const count = 10000
	ids := make([]string, count)
	for i := range ids {
		ids[i] = fmt.Sprintf("army-%d", i)
	}
	advances := []RallyPassAdvance{{PrimaryID: ids[0], PartnerID: ids[1], Promote: true}}
	for i := 2; i < count; i++ {
		advances = append(advances, RallyPassAdvance{PrimaryID: ids[i], PartnerID: ids[1], Promote: true})
	}
	order, cursor, pairs, work, err := replayRallyPassProgress(context.Background(), ids, advances)
	if err != nil || cursor != count || pairs != count-1 || len(order) != count || order[0] != ids[1] || order[1] != ids[0] || order[count-1] != ids[count-1] || work > uint64(count)*10 {
		t.Fatalf("source temporary linked-list replay order/cursor/work incorrect cursor=%d pairs=%d work=%d err=%v", cursor, pairs, work, err)
	}
}
