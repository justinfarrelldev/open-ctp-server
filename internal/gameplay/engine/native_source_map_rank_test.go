package engine

import (
	"encoding/json"
	"testing"
)

func TestObservedCityRankCannotDecodeMissingMetricAsZero(t *testing.T) {
	var r NativeObservedCityRank
	if err := json.Unmarshal([]byte(`{"city_id":"c","ranks":{"Production":1}}`), &r); err == nil {
		t.Fatal("partial rank accepted")
	}
}

func TestObservedOwnCityRanksSurviveRestartAndSnapshotCopy(t *testing.T) {
	var row NativeObservedCityRank
	err := json.Unmarshal([]byte(`{"city_id":"c","ranks":{"Production":0.25,"Growth":1,"Commerce":0,"Happiness":0.5,"Threat":0,"Power":1}}`), &row)
	if err != nil {
		t.Fatal(err)
	}
	n := int64(1)
	m := NativeParticipantMapAnalysis{OwnCityCount: &n, OwnCityRanks: []NativeObservedCityRank{row}}
	if err = m.validateObservedCityRanks(); err != nil {
		t.Fatal(err)
	}
	clone := cloneNativeParticipantMap(&m)
	m.OwnCityRanks[0].Ranks.Production = -1
	if err = m.validateObservedCityRanks(); err == nil {
		t.Fatal("out-of-range retained rank accepted")
	}
	r, ok := clone.ObservedOwnCityRanks("c")
	if !ok || r.Production != .25 {
		t.Fatal("rank alias or wrong owner")
	}
	if _, ok = clone.ObservedOwnCityRanks("other"); ok {
		t.Fatal("unknown city acquired a rank")
	}
}
