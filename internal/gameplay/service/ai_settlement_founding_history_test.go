package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestSettlementFoundingHistoryRequiresExactNativeProfileAndClosedPostBodyEvidence(t *testing.T) {
	raw := `{"turn":12,"kind":"city-created","player_id":"account-7","city_id":"city","tile_id":"tile","position_known":true,"x":0,"y":0,"population":1,"founding":{"version":"` + rules.OriginalFoundingHistoryVersion + `","command_id":"actual-body","unit_id":"consumed-settler"}}`
	fact, err := admitActorCityFact(json.RawMessage(raw), "account-7", 0, 12, rules.OriginalFoundingHistoryVersion)
	if err != nil || fact.Founding == nil || fact.Founding.CommandID != "actual-body" {
		t.Fatal(fact, err)
	}
	if _, err := admitActorCityFact(json.RawMessage(raw), "account-7", 0, 12); err == nil {
		t.Fatal("unactivated legacy history gained founding authority")
	}
	for _, bad := range []string{strings.Replace(raw, `"city-created"`, `"city-captured"`, 1), strings.Replace(raw, `"unit_id":"consumed-settler"`, `"unit_id":null`, 1), strings.Replace(raw, `"unit_id":"consumed-settler"`, `"unit_id":"consumed-settler","unit_id":"replacement"`, 1), strings.Replace(raw, `"command_id":"actual-body"`, `"command_id":"actual-body","success":true`, 1), strings.Replace(raw, rules.OriginalFoundingHistoryVersion, "future", 1)} {
		if _, err := admitActorCityFact(json.RawMessage(bad), "account-7", 0, 12, rules.OriginalFoundingHistoryVersion); err == nil {
			t.Fatal("malformed/unrelated founding authority admitted", bad)
		}
	}
	if fact.Kind != engine.AICityCreated {
		t.Fatal("wrong source family")
	}
}
