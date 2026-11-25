package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
)

const NativeTradeLifecycleVersion = "ctp2-source-resource-route-lifecycle-v1"

type NativeTradeGovernmentCaps struct {
	ID          string `json:"id"`
	MaxIncoming int32  `json:"max_incoming"`
	MaxOutgoing int32  `json:"max_outgoing"`
}
type RuntimeNativeTradeLifecycle struct {
	Version              string                      `json:"version"`
	GovernmentSourceHash string                      `json:"government_source_hash"`
	WonderSourceHash     string                      `json:"wonder_source_hash"`
	Governments          []NativeTradeGovernmentCaps `json:"governments"`
	FreeTradeWonderIDs   []string                    `json:"free_trade_wonder_ids"`
}

func (p *RuntimeNativeTradeLifecycle) UnmarshalJSON(raw []byte) error {
	type plain RuntimeNativeTradeLifecycle
	var next plain
	if err := nativeJSONShape(raw, reflect.TypeOf(next)); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	value := RuntimeNativeTradeLifecycle(next)
	if err := validateNativeTradeLifecycle(&value); err != nil {
		return err
	}
	*p = value
	return nil
}
func (p *NativeTradeGovernmentCaps) UnmarshalJSON(raw []byte) error {
	type plain NativeTradeGovernmentCaps
	var next plain
	if err := nativeJSONShape(raw, reflect.TypeOf(next)); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	*p = NativeTradeGovernmentCaps(next)
	return nil
}
func validateNativeTradeLifecycle(p *RuntimeNativeTradeLifecycle) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeTradeLifecycleVersion || !validOriginalAIHash(p.GovernmentSourceHash) || !validOriginalAIHash(p.WonderSourceHash) || p.Governments == nil || len(p.Governments) == 0 || len(p.Governments) > 256 || p.FreeTradeWonderIDs == nil || len(p.FreeTradeWonderIDs) > 256 {
		return fmt.Errorf("invalid native trade lifecycle metadata")
	}
	seen := map[string]bool{}
	for _, g := range p.Governments {
		if g.ID == "" || seen[g.ID] || g.MaxIncoming < 0 || g.MaxOutgoing < 0 {
			return fmt.Errorf("invalid native trade government cap")
		}
		seen[g.ID] = true
	}
	seen = map[string]bool{}
	for _, id := range p.FreeTradeWonderIDs {
		if id == "" || seen[id] {
			return fmt.Errorf("invalid free-trade wonder metadata")
		}
		seen[id] = true
	}
	return nil
}
func CompileNativeTradeLifecycle(governments, wonders []byte) (*RuntimeNativeTradeLifecycle, error) {
	if len(governments) == 0 || len(wonders) == 0 || len(governments) > 8<<20 || len(wonders) > 8<<20 {
		return nil, fmt.Errorf("native trade lifecycle input bound")
	}
	govs, err := ParseRetailRawRecords("govern.txt", governments, RetailCatalog{Prefixes: []string{""}})
	if err != nil {
		return nil, err
	}
	assets, err := ParseRetailRawRecords("Wonder.txt", wonders, RetailCatalog{Prefixes: []string{""}})
	if err != nil {
		return nil, err
	}
	gh, wh := sha256.Sum256(governments), sha256.Sum256(wonders)
	p := &RuntimeNativeTradeLifecycle{Version: NativeTradeLifecycleVersion, GovernmentSourceHash: hex.EncodeToString(gh[:]), WonderSourceHash: hex.EncodeToString(wh[:]), Governments: []NativeTradeGovernmentCaps{}, FreeTradeWonderIDs: []string{}}
	for _, row := range govs {
		cap := NativeTradeGovernmentCaps{ID: row.ID} // GovernmentRecord constructor85–86 literals0.
		for _, target := range []struct {
			key   string
			value *int32
		}{{"MaxIncomingTrade", &cap.MaxIncoming}, {"MaxOutgoingTrade", &cap.MaxOutgoing}} {
			seen := false
			for _, field := range row.Fields {
				if field.Key != target.key {
					continue
				}
				if seen || len(field.Values) != 1 || len(field.Fields) != 0 {
					return nil, fmt.Errorf("ambiguous native trade cap %s", target.key)
				}
				seen = true
				value, err := strconv.ParseInt(field.Values[0], 10, 32)
				if err != nil || value < 0 || value > math.MaxInt32 {
					return nil, fmt.Errorf("invalid native trade cap %s", target.key)
				}
				*target.value = int32(value)
			}
		}
		p.Governments = append(p.Governments, cap)
	}
	ids := map[string]bool{}
	for _, row := range assets {
		if ids[row.ID] {
			return nil, fmt.Errorf("duplicate source wonder")
		}
		ids[row.ID] = true
		found := false
		for _, field := range row.Fields {
			if field.Key != "FreeTradeRoutes" {
				continue
			}
			if found || len(field.Values) != 0 || len(field.Fields) != 0 {
				return nil, fmt.Errorf("invalid free-trade wonder flag")
			}
			found = true
		}
		if found {
			p.FreeTradeWonderIDs = append(p.FreeTradeWonderIDs, row.ID)
		}
	}
	if err := validateNativeTradeLifecycle(p); err != nil {
		return nil, err
	}
	return p, nil
}
func ImportNativeTradeLifecycle(directory string) (*RuntimeNativeTradeLifecycle, error) {
	g, err := os.ReadFile(filepath.Join(directory, "govern.txt"))
	if err != nil {
		return nil, err
	}
	w, err := os.ReadFile(filepath.Join(directory, "Wonder.txt"))
	if err != nil {
		return nil, err
	}
	return CompileNativeTradeLifecycle(g, w)
}
