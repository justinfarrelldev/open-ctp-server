package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// Native masks/false flags are positive knowledge. Omission, null, duplicate or
// unknown fields must not manufacture a complete current connectivity claim.
func decodeNativeConnectivityObject(raw []byte, fields map[string]any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("native connectivity requires object")
	}
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok {
			return fmt.Errorf("invalid native connectivity key")
		}
		target, ok := fields[key]
		if !ok {
			return fmt.Errorf("unknown/duplicate native connectivity field %q", key)
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("null native connectivity field %q", key)
		}
		if err := json.Unmarshal(value, target); err != nil {
			return err
		}
		delete(fields, key)
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if len(fields) != 0 {
		return fmt.Errorf("missing native connectivity fields")
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing native connectivity data")
	}
	return nil
}
func (p *RuntimeNativeConnectivity) UnmarshalJSON(raw []byte) error {
	var v RuntimeNativeConnectivity
	if err := decodeNativeConnectivityObject(raw, map[string]any{"version": &v.Version, "terrains": &v.Terrains, "improvements": &v.Improvements}); err != nil {
		return err
	}
	*p = v
	return nil
}
func (p *NativeConnectivityTerrain) UnmarshalJSON(raw []byte) error {
	var v NativeConnectivityTerrain
	if err := decodeNativeConnectivityObject(raw, map[string]any{"id": &v.ID, "movement": &v.Movement}); err != nil {
		return err
	}
	*p = v
	return nil
}
func (p *NativeConnectivityImprovement) UnmarshalJSON(raw []byte) error {
	var v NativeConnectivityImprovement
	if err := decodeNativeConnectivityObject(raw, map[string]any{"id": &v.ID, "adds_land": &v.AddsLand, "canal_tunnel": &v.CanalTunnel}); err != nil {
		return err
	}
	*p = v
	return nil
}
func (p *NativeConnectivityCell) UnmarshalJSON(raw []byte) error {
	var v NativeConnectivityCell
	if err := decodeNativeConnectivityObject(raw, map[string]any{"version": &v.Version, "movement": &v.Movement, "canal_tunnel": &v.CanalTunnel}); err != nil {
		return err
	}
	*p = v
	return nil
}
