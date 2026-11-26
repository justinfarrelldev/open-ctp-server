package turnlatency

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOptionalRoundProfileClosesReadableFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CTP_HUGE_SEVEN_PROFILE_DIR", dir)
	stop := profileRound(t, 2)
	stop()
	stat, err := os.Stat(filepath.Join(dir, "round-2.pprof"))
	if err != nil || stat.Size() == 0 {
		t.Fatal("missing CPU profile", err)
	}
}

func TestHugeRoundBudgetAndHandoffAreIndependent(t *testing.T) {
	s := roundSample{elapsed: 500*time.Millisecond - time.Nanosecond, revision: 44, receipts: 44, actor: "account-7", selected: "account-7", cells: 9800, cities: 7, turn: 2, hash: "9618e93a033891be3cf15a866414e60c9dc0c6b0dd27b09f5e66e68276e1ac6f", participants: []int64{8, 9, 10, 11, 12, 13, 14, 900}}
	if err := s.check(1); err != nil {
		t.Fatal(err)
	}
	for _, corrupt := range []func(*roundSample){func(p *roundSample) { p.elapsed++ }, func(p *roundSample) { p.participants = []int64{8, 9, 10, 11, 12, 13, 14, 15} }, func(p *roundSample) { p.selected = "account-8" }, func(p *roundSample) { p.hash = "different" }, func(p *roundSample) { p.receipts-- }} {
		bad := s
		corrupt(&bad)
		if bad.check(1) == nil {
			t.Fatal("accepted incomplete, changed or slow handoff")
		}
	}
}
