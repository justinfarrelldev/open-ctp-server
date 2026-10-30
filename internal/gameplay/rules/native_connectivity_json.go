package rules

// Native masks/false flags are positive knowledge. Omission, null, duplicate or
// unknown fields must not manufacture a complete current connectivity claim.
func decodeNativeConnectivityObject(raw []byte, fields map[string]any) error {
	return decodeRequiredRuntimeObject(raw, fields, "native connectivity")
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
