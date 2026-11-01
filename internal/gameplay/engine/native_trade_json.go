package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

func validateNativeTradeStateJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	headerSeen, unitClassFound := false, false
	unitArrays := 0
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		name := key.(string)
		if strings.EqualFold(name, "native_trade_routes") {
			if headerSeen || name != "native_trade_routes" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("ambiguous/null native trade pool root")
			}
			headerSeen = true
			var p NativeTradeRouteState
			if err := json.Unmarshal(value, &p); err != nil {
				return err
			}
		}
		if !strings.EqualFold(name, "units") {
			continue
		}
		unitArrays++
		var units []json.RawMessage
		if json.Unmarshal(value, &units) != nil {
			continue
		}
		for _, rawUnit := range units {
			u := json.NewDecoder(bytes.NewReader(rawUnit))
			token, err := u.Token()
			if err != nil || token != json.Delim('{') {
				continue
			}
			seen := false
			for u.More() {
				key, err := u.Token()
				if err != nil {
					return err
				}
				var child json.RawMessage
				if err := u.Decode(&child); err != nil {
					return err
				}
				if !strings.EqualFold(key.(string), "native_trader_position") {
					continue
				}
				if seen || key.(string) != "native_trader_position" || bytes.Equal(bytes.TrimSpace(child), []byte("null")) {
					return fmt.Errorf("ambiguous/null source unit trader position")
				}
				seen, unitClassFound = true, true
				var p NativeTraderPosition
				if err := json.Unmarshal(child, &p); err != nil {
					return err
				}
			}
		}
	}
	if unitClassFound && unitArrays > 1 {
		return fmt.Errorf("ambiguous source unit pool envelope")
	}
	return nil
}
func (p *NativeTraderFact) UnmarshalJSON(raw []byte) error {
	type plain NativeTraderFact
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeTraderFact(next)
	return nil
}
func (p *NativeTraderObservation) UnmarshalJSON(raw []byte) error {
	type plain NativeTraderObservation
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeTraderObservation(next)
	return nil
}
