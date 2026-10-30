package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

const OriginalUnitBuildPolicyVersion = "ctp2-source-player-unit-build-v1"

// A complete raw DB flag set, not inferred from role/domain or legacy effect
// aliases. The root policy version explicitly activates the entire closure.
// Excluded models the native game-exclusion bit; new server imports exclude none.
type RuntimeUnitBuildability struct {
	Excluded          bool `json:"excluded"`
	CantBuild         bool `json:"cant_build"`
	NuclearAttack     bool `json:"nuclear_attack"`
	SlaveRaids        bool `json:"slave_raids"`
	SettlerSlaveRaids bool `json:"settler_slave_raids"`
	SlaveUprising     bool `json:"slave_uprising"`
	NoSlaves          bool `json:"no_slaves"`
	CreateParks       bool `json:"create_parks"`
}

// Explicit false is knowledge; an omitted/null/duplicate/unknown source flag is
// not. Keep this closed decoder when reading raw pins or cached deep copies.
func (p *RuntimeUnitBuildability) UnmarshalJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("unit buildability must be an object")
	}
	var next RuntimeUnitBuildability
	targets := map[string]*bool{"excluded": &next.Excluded, "cant_build": &next.CantBuild, "nuclear_attack": &next.NuclearAttack, "slave_raids": &next.SlaveRaids, "settler_slave_raids": &next.SettlerSlaveRaids, "slave_uprising": &next.SlaveUprising, "no_slaves": &next.NoSlaves, "create_parks": &next.CreateParks}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok {
			return fmt.Errorf("invalid unit build flag key")
		}
		target, known := targets[key]
		if !known || target == nil {
			return fmt.Errorf("unknown/duplicate unit build flag %q", key)
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		switch string(bytes.TrimSpace(value)) {
		case "true":
			*target = true
		case "false":
			*target = false
		default:
			return fmt.Errorf("unit build flag %q must be explicit boolean", key)
		}
		delete(targets, key)
	}
	if _, err := decoder.Token(); err != nil {
		return err
	}
	if len(targets) != 0 {
		return fmt.Errorf("incomplete original unit build flags")
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("trailing unit buildability data")
	}
	*p = next
	return nil
}

func projectOriginalUnitBuildability(unit RetailUnit) *RuntimeUnitBuildability {
	present := func(key string) bool { return len(unit.FieldsByKey(key)) > 0 || retailContainsString(unit.Flags, key) }
	return &RuntimeUnitBuildability{CantBuild: present("CantBuild"), NuclearAttack: present("NuclearAttack"), SlaveRaids: present("SlaveRaids"), SettlerSlaveRaids: present("SettlerSlaveRaids"), SlaveUprising: present("SlaveUprising"), NoSlaves: present("NoSlaves"), CreateParks: present("CreateParks")}
}
func validateOriginalUnitBuildability(runtime RuntimeRules) error {
	if runtime.UnitBuildPolicyVersion != "" && runtime.UnitBuildPolicyVersion != OriginalUnitBuildPolicyVersion {
		return fmt.Errorf("unsupported player unit build policy")
	}
	for _, unit := range runtime.Units {
		if (runtime.UnitBuildPolicyVersion == OriginalUnitBuildPolicyVersion) != (unit.Buildability != nil) {
			return fmt.Errorf("unbound/incomplete original unit build profile for %q", unit.ID)
		}
	}
	return nil
}
