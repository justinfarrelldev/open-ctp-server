package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// PlayerFiscalInitializationVersion binds new-game initialization to actual
// source DB order and MaterialPool's constructor default. It grants no actor,
// source callback, original-work or factory execution authority.
const PlayerFiscalInitializationVersion = "ctp2-player-fiscal-initialization-v1"

type RuntimePlayerFiscalInitialization struct {
	Version            string   `json:"version"`
	GovernmentOrder    []string `json:"government_order"`
	PublicWorksPercent int      `json:"public_works_percent"`
}

func (p *RuntimePlayerFiscalInitialization) UnmarshalJSON(raw []byte) error {
	var next RuntimePlayerFiscalInitialization
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "government_order": &next.GovernmentOrder, "public_works_percent": &next.PublicWorksPercent}, "player fiscal initialization"); err != nil {
		return err
	}
	if next.Version != PlayerFiscalInitializationVersion || len(next.GovernmentOrder) < 2 || next.PublicWorksPercent < 0 || next.PublicWorksPercent > 100 {
		return fmt.Errorf("invalid player fiscal initialization")
	}
	*p = next
	return nil
}

// Check the original root because canonicalization discards duplicate keys and
// record-wrapper decoding would ignore the explicit selector.
func validatePlayerFiscalInitializationJSON(raw []byte, top map[string]json.RawMessage) error {
	const field = "player_fiscal_initialization"
	for key := range top {
		if key != field && strings.EqualFold(key, field) {
			return fmt.Errorf("ambiguous player fiscal initialization declaration")
		}
	}
	if _, present := top[field]; !present {
		return nil
	}
	if _, records := top["records"]; records {
		return fmt.Errorf("player fiscal initialization requires explicit runtime projection")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return err
	}
	seen := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if key != field {
			continue
		}
		if seen || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("ambiguous/null player fiscal initialization declaration")
		}
		seen = true
	}
	return nil
}

func validatePlayerFiscalInitialization(runtime RuntimeRules) error {
	p := runtime.PlayerFiscalInitialization
	if p == nil {
		return nil
	}
	if p.Version != PlayerFiscalInitializationVersion || len(p.GovernmentOrder) < 2 || len(p.GovernmentOrder) != len(runtime.Governments) || p.PublicWorksPercent < 0 || p.PublicWorksPercent > 100 {
		return fmt.Errorf("invalid player fiscal initialization profile")
	}
	seen := map[string]bool{}
	for _, id := range p.GovernmentOrder {
		g, known := runtime.Government(id)
		if !known || seen[id] {
			return fmt.Errorf("invalid initial fiscal government order")
		}
		seen[id] = true
		if cap, exact := g.Fiscal.ExactSciencePercent(); !exact || g.MaxSciencePercent == nil || *g.MaxSciencePercent != cap {
			return fmt.Errorf("government %q requires a coherent exact source science cap", id)
		}
	}
	if runtime.NativeController != nil && !slices.Equal(runtime.NativeController.GovernmentOrder, p.GovernmentOrder) {
		return fmt.Errorf("inconsistent constructor government order")
	}
	return nil
}

// ProjectPlayerFiscalInitialization selects source-order new-game fiscal facts.
// Generic catalog projection does not activate a player constructor. Actual
// playable startup opts in explicitly and validates the complete runtime pin.
func ProjectPlayerFiscalInitialization(db RetailRules) (*RuntimePlayerFiscalInitialization, error) {
	if len(db.Governments) < 2 {
		return nil, fmt.Errorf("player fiscal initialization requires source government order")
	}
	p := &RuntimePlayerFiscalInitialization{
		Version:            PlayerFiscalInitializationVersion,
		GovernmentOrder:    make([]string, 0, len(db.Governments)),
		PublicWorksPercent: 20, // MaterialPool.h:16, k_DEFAULT_MATERIALS_TAX=.2.
	}
	for _, government := range db.Governments {
		caps := retailFieldsByKey(government.RawFields, "MaxScienceRate")
		if len(caps) != 1 || len(caps[0].Values) != 1 || len(caps[0].Fields) != 0 {
			return nil, fmt.Errorf("government %q requires one source science cap", government.ID)
		}
		p.GovernmentOrder = append(p.GovernmentOrder, government.ID)
	}
	return p, nil
}
