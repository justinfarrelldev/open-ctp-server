package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type researchObjectGoalPayload struct {
	Database string `json:"database"`
	RecordID string `json:"record_id"`
}

func (p *researchObjectGoalPayload) UnmarshalJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("research DB goal must be an object")
	}
	seen := map[string]bool{}
	var next researchObjectGoalPayload
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok || seen[key] {
			return fmt.Errorf("invalid/duplicate research DB goal field")
		}
		seen[key] = true
		var value *string
		if err := d.Decode(&value); err != nil || value == nil || *value == "" {
			return fmt.Errorf("missing/null research DB goal field")
		}
		switch key {
		case "database":
			next.Database = *value
		case "record_id":
			next.RecordID = *value
		default:
			return fmt.Errorf("unknown research DB goal field")
		}
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing research DB goal data")
	}
	if len(seen) != 2 {
		return fmt.Errorf("missing research DB goal fields")
	}
	*p = next
	return nil
}
func setResearchObjectGoal(state *State, actor string, raw json.RawMessage, runtime *rules.RuntimeRules) (string, json.RawMessage, error) {
	if err := activeActor(*state, actor); err != nil {
		return "", nil, err
	}
	if runtime == nil || runtime.ResearchGoalAliasesVersion != rules.OriginalResearchGoalAliasesVersion {
		return "", nil, fmt.Errorf("native research DB goal aliases unavailable")
	}
	var payload researchObjectGoalPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", nil, err
	}
	nation := nationForID(state, nationForPlayer(*state, actor))
	if nation == nil || nation.ResearchOffers == nil {
		return "", nil, fmt.Errorf("native research DB goal needs actual offered cache")
	}
	advance, err := rules.ResolveResearchGoalAlias(*runtime, payload.Database, payload.RecordID)
	if err != nil {
		return "", nil, err
	}
	event, _, err := setResearchGoal(state, actor, setResearchPayload{AdvanceID: advance}, runtime)
	if err != nil {
		return "", nil, err
	}
	details, _ := json.Marshal(struct {
		Database  string `json:"database"`
		RecordID  string `json:"record_id"`
		AdvanceID string `json:"advance_id"`
	}{payload.Database, payload.RecordID, advance})
	return event, details, nil
}
