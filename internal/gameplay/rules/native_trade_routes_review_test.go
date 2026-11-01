package rules

import (
	"testing"
)

func TestNativeTradeRouteSelectorCannotHideInUnprojectedRecords(t *testing.T) {
	raw := []byte(`{"records":[],"native_trade_routes":{"version":"` + NativeTradeRoutesVersion + `","geometry":"` + NativeTradeRoutesGeometry + `","const_source_hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","caravan_coefficient":0.04}}`)
	if err := validateNativeTradeRoutesJSON(raw); err == nil {
		t.Fatal("trade selector accepted beside an unprojected records catalog")
	}
}
