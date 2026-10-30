package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// AIFoundingEvidence is private POST-SUCCESS consumed-unit authority, not a
// proposed command, city presence, captured city or inferred missing army.
type AIFoundingEvidence struct {
	Version   string `json:"version"`
	CommandID string `json:"command_id"`
	UnitID    string `json:"unit_id"`
}

func (e AIFoundingEvidence) Validate() error {
	if e.Version != rules.OriginalFoundingHistoryVersion || e.CommandID == "" || e.UnitID == "" {
		return fmt.Errorf("invalid founding body evidence")
	}
	return nil
}
func (e *AIFoundingEvidence) UnmarshalJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("founding evidence requires closed object")
	}
	fields := map[string]string{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		name, ok := key.(string)
		if !ok {
			return fmt.Errorf("invalid founding evidence key")
		}
		if _, dup := fields[name]; dup {
			return fmt.Errorf("duplicate founding evidence field")
		}
		if name != "version" && name != "command_id" && name != "unit_id" {
			return fmt.Errorf("unknown founding evidence field")
		}
		var value *string
		if err := d.Decode(&value); err != nil || value == nil {
			return fmt.Errorf("null/invalid founding evidence field")
		}
		fields[name] = *value
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing founding evidence JSON")
	}
	if len(fields) != 3 {
		return fmt.Errorf("missing founding evidence field")
	}
	next := AIFoundingEvidence{Version: fields["version"], CommandID: fields["command_id"], UnitID: fields["unit_id"]}
	if err := next.Validate(); err != nil {
		return err
	}
	*e = next
	return nil
}
func annotateActualAIFounding(state *State, command Command, payload FoundCityPayload, runtime *rules.RuntimeRules, first int) error {
	if runtime == nil || runtime.FoundingHistoryVersion == "" || !observesAIOwner(state, command.ActorPlayerID) {
		return nil
	}
	if runtime.FoundingHistoryVersion != rules.OriginalFoundingHistoryVersion || state.AIObservationTrace == nil {
		return fmt.Errorf("founding evidence lacks actual city trace")
	}
	trace := state.AIObservationTrace
	for index := first; index < len(trace.cities); index++ {
		fact := &trace.cities[index]
		if fact.Kind == AICityCreated && fact.PlayerID == command.ActorPlayerID && fact.CityID == payload.CityID {
			evidence := AIFoundingEvidence{Version: rules.OriginalFoundingHistoryVersion, CommandID: command.ID, UnitID: payload.UnitID}
			if err := evidence.Validate(); err != nil {
				return err
			}
			fact.Founding = &evidence
			return nil
		}
	}
	return fmt.Errorf("actual successful founding lacks matching owner creation")
}
func cloneAICityObservations(facts []AICityObservation) []AICityObservation {
	if facts == nil {
		return nil
	}
	out := append([]AICityObservation{}, facts...)
	for i := range out {
		if out[i].Founding != nil {
			copy := *out[i].Founding
			out[i].Founding = &copy
		}
	}
	return out
}
