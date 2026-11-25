package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
)

func TestSourceProductionOverflowRejectsBeforeStockOrPublicWorksMutation(t *testing.T) {
	s, r := productionQueueProgressFixture(t)
	s.Cities[0].Queue = nil
	s.Cities[0].StoredProduction = math.MaxInt32
	percent := 20
	s.Nations[0].PublicWorksPercent = &percent
	before, _ := json.Marshal(s)
	if err := completeProduction(&s, &s.Cities[0], r); err == nil {
		t.Fatal("source signed32 stock overflow accepted")
	}
	after, _ := json.Marshal(s)
	if !bytes.Equal(before, after) {
		t.Fatal("overflow partially consumed shields/public works")
	}
}

func TestSourceOwnerBeginCollectsProductionAndPublicWorksWithEmptyQueue(t *testing.T) {
	s, r := productionQueueProgressFixture(t)
	s.Cities[0].Queue = nil
	s.Cities[0].StoredProduction = 0
	percent := 20
	s.Nations[0].PublicWorksPercent = &percent
	if err := endOwnerProduction(&s, "player-a", r); err != nil {
		t.Fatal(err)
	}
	if s.Cities[0].StoredProduction != 0 || s.Nations[0].PublicWorks != 0 {
		t.Fatal("owner end must not allocate ordinary begin production")
	}
	if err := beginOwnerProduction(&s, "player-a", r); err != nil {
		t.Fatal(err)
	}
	if s.Cities[0].StoredProduction != 20 || s.Nations[0].PublicWorks != 5 {
		t.Fatal("empty queue withheld actual25production/20percentPW", s.Cities[0].StoredProduction, s.Nations[0].PublicWorks)
	}
	p := s.Cities[0].ProductionBaseline
	if p == nil || p.Stock != 20 || p.Category != "" {
		t.Fatal("empty owner-begin baseline wrong", p)
	}
}
