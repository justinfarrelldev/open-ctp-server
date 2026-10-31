package service

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
)

func TestNativeStoredReceiptExactIntegerRawProjectionAndLegacyBytes(t *testing.T) {
	projection := json.RawMessage(`{"revision":9007199254740993,"float":1e-7,"raw_action":{"value":9007199254740995,"coefficient":2.4e-12}}`)
	result := Result{ResultFormat: NativeGameplayResultVersion, Revision: 9007199254740993, EventCursor: 9007199254740995, ReceiptID: "native", ViewerProjection: projection}
	public, stored, err := encodeStoredResult(result)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(public, stored) || !bytes.Contains(public, []byte(`9007199254740993`)) || !bytes.Contains(public, []byte(`1e-7`)) {
		t.Fatal("native receipt lost exact first formation", string(public))
	}
	decoded, err := decodeStoredResult(stored)
	if err != nil || decoded.Revision != result.Revision || decoded.EventCursor != result.EventCursor || !bytes.Equal(public, decoded.Receipt) || !bytes.Equal(projection, decoded.ViewerProjection) {
		t.Fatal("native stored receipt lost exact integer/opaque JSON bytes", decoded, err)
	}
	legacy := []byte(`{ "revision":1,"receipt_id":"old","event_cursor":1,"viewer_projection":{} }`)
	old, err := decodeStoredResult(legacy)
	if err != nil || !bytes.Equal(old.Receipt, legacy) || old.ResultFormat != "" {
		t.Fatal("legacy raw receipt changed", err)
	}
	legacyResult := Result{Revision: 1, ReceiptID: "old", EventCursor: 1, ViewerProjection: json.RawMessage(`{}`)}
	legacyPublic, legacyStored, err := encodeStoredResult(legacyResult)
	original, _ := json.Marshal(legacyResult)
	if err != nil || !bytes.Equal(original, legacyPublic) || !bytes.Equal(original, legacyStored) || bytes.Contains(legacyStored, []byte("result_format")) {
		t.Fatal("legacy storage/wire format migrated", err)
	}
}
func TestNativeStoredReceiptClosedVersionedEnvelope(t *testing.T) {
	valid := Result{ResultFormat: NativeGameplayResultVersion, Revision: 1, EventCursor: 1, ReceiptID: "native", ViewerProjection: json.RawMessage(`{}`)}
	public, _, err := encodeStoredResult(valid)
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(public)
	for _, body := range []string{
		`{"result_format":"unknown","result_bytes":"` + encoded + `"}`,
		`{"result_format":null,"result_bytes":"` + encoded + `"}`,
		`{"result_format":"` + NativeGameplayResultVersion + `","result_bytes":null}`,
		`{"result_format":"` + NativeGameplayResultVersion + `","result_bytes":"!!!!"}`,
		`{"result_format":"` + NativeGameplayResultVersion + `","result_bytes":"` + encoded[:4] + `\n` + encoded[4:] + `"}`,
		`{"result_format":"` + NativeGameplayResultVersion + `","result_bytes":"` + encoded + `","extra":1}`,
		`{"result_format":"` + NativeGameplayResultVersion + `","result_format":"` + NativeGameplayResultVersion + `","result_bytes":"` + encoded + `"}`,
		string(public), // Native public result is NOT a stored envelope.
		`{"result_format":"` + NativeGameplayResultVersion + `","result_bytes":"` + encoded + `"} {}`,
	} {
		if _, err := decodeStoredResult([]byte(body)); err == nil {
			t.Fatal("malformed native receipt admitted", body)
		}
	}
	for _, inner := range []string{`{"result_format":"wrong"}`, `{"revision":1}`, strings.TrimSuffix(string(public), "}") + `,"result_format":"` + NativeGameplayResultVersion + `"}`, strings.TrimSuffix(string(public), "}") + `,"unknown":1}`} {
		envelope, _ := json.Marshal(map[string]string{"result_format": NativeGameplayResultVersion, "result_bytes": base64.StdEncoding.EncodeToString([]byte(inner))})
		if _, err := decodeStoredResult(envelope); err == nil {
			t.Fatal("malformed enclosed native result admitted", inner)
		}
	}
	oversized := valid
	oversized.ViewerProjection = json.RawMessage(`{"large":"` + strings.Repeat("x", MaxNativeReceiptBytes) + `"}`)
	if _, _, err := encodeStoredResult(oversized); err == nil {
		t.Fatal("oversized native receipt could commit")
	}
}
func TestNativeStoredReceiptActualTEMPJSONBPreservesFirstPublicBytes(t *testing.T) {
	dsn := os.Getenv("CTP_AI_HISTORY_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("select TEMP-only PostgreSQL connection")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.Exec(`CREATE TEMP TABLE native_receipt_exact(result JSONB)`); err != nil {
		t.Fatal(err)
	}
	projection := json.RawMessage(`{"raw_action":{"value":9007199254740995,"coefficient":2.4e-12},"float":1e-7}`)
	first := Result{ResultFormat: NativeGameplayResultVersion, Revision: 9007199254740993, EventCursor: 9007199254740995, ReceiptID: "native", ViewerProjection: projection}
	public, stored, err := encodeStoredResult(first)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO native_receipt_exact VALUES($1::jsonb)`, string(stored)); err != nil {
		t.Fatal(err)
	}
	var persisted []byte
	if err := db.Get(&persisted, `SELECT result::text FROM native_receipt_exact`); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(persisted, stored) {
		t.Fatal("test did not exercise actual JSONB formatting")
	}
	for n := 0; n < 2; n++ {
		replayed, err := decodeStoredResult(persisted)
		if err != nil || replayed.Revision != first.Revision || replayed.EventCursor != first.EventCursor || !bytes.Equal(replayed.ViewerProjection, projection) || !bytes.Equal(replayed.Receipt, public) {
			t.Fatal("actual JSONB changed native public receipt/raw payload", err)
		}
	}
}
