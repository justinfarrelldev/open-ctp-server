package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// Frozen original ten guards/root dependencies, independent of production
// dispatch: omitting a production guard cannot silently shrink the oracle.
var tenSourceGuardReferenceSpecs = []struct {
	fields   []string
	validate func([]byte) error
}{
	{[]string{"diplomatic_protocol"}, validateDiplomaticProtocolJSON},
	{[]string{"native_good_values"}, validateNativeWorldGoodsJSON},
	{[]string{"native_trade_routes", "units"}, validateNativeTradeStateJSON},
	{[]string{"units"}, validateNativeUnitMovementStateJSON},
	{[]string{"units"}, validateNativeUnitHealthStateJSON},
	{[]string{"tiles"}, validateSourceCellEnvironmentJSON},
	{[]string{"pollution"}, validateNativeWorldStateJSON},
	{[]string{"native_source_turn"}, validateNativeSourceTurnJSON},
	{[]string{"units"}, validateNativeTransitStateJSON},
	{[]string{"native_physical_order", "native_observer_lifecycle", "native_lifecycle_journal", "native_army_roster"}, validateNativePhysicalOrderStateJSON},
}

func originalTenSourceJSONGuards(raw []byte) error {
	for _, guard := range tenSourceGuardReferenceSpecs {
		if err := guard.validate(raw); err != nil {
			return err
		}
	}
	return nil
}

func TestPreparedSourceJSONPreservesAllEnvelopeGuards(t *testing.T) {
	corpus := []string{
		`{}`, `{"rules":{"units":[{"native_health":null}],"native_source_turn":null}}`,
		`{"units":[],"units":[]}`, `{"Units":[]}`, `{"pollution":null}`, `{"tiles":[],"TILES":[]}`,
		`{"units":[{"native_health":{}}],"units":[]}`, `{"units":[{"native_movement":{}}],"UNITS":[]}`,
		`{"units":[{"native_transit":{}}],"units":[]}`, `{"Units":[{"native_transit":{}}]}`,
		`{"units":[{"native_trader_position":{}}],"units":[]}`,
		`{"tiles":[{"native_environment":{}}],"tiles":[]}`, `{"tiles":[{"native_cell_objects":{}}],"TILES":[]}`,
		`{"pollution":{"native":{}},"pollution":{}}`,
		`{"native_army_roster":{},"natıve_army_roster":{}}`,
		`{"natİve_physical_order":{}}`, `{"natİve_physical_order":{},"native_physical_order":{}}`,
	}
	for _, guard := range tenSourceGuardReferenceSpecs {
		for _, field := range guard.fields {
			if field == "units" || field == "tiles" || field == "pollution" {
				continue
			}
			name, _ := json.Marshal(field)
			upper, _ := json.Marshal(strings.ToUpper(field))
			corpus = append(corpus, `{`+string(upper)+`:{}}`, `{`+string(upper)+`:{},`+string(name)+`:{}}`)
			escaped := strings.Replace(string(name), "_", `\u005f`, 1)
			corpus = append(corpus, `{`+escaped+`:{},`+string(name)+`:{}}`)
			for _, value := range []string{"null", `{}`, `{"unknown":true}`} {
				corpus = append(corpus, `{`+string(name)+`:`+value+`}`, `{`+string(name)+`:{},`+string(name)+`:`+value+`}`)
			}
		}
	}
	for _, child := range []string{"native_movement", "native_health", "native_transit", "native_trader_position"} {
		corpus = append(corpus, `{"units":[{"`+child+`":null}]}`, `{"units":[{"`+child+`":{},"`+child+`":{}}]}`)
	}
	for _, raw := range corpus {
		if !json.Valid([]byte(raw)) {
			t.Fatal("invalid corpus fixture", raw)
		}
		want, got := originalTenSourceJSONGuards([]byte(raw)), validateCanonicalSourceJSON([]byte(raw))
		if (want == nil) != (got == nil) {
			t.Fatalf("guard behavior changed for %s: original=%v optimized=%v", raw, want, got)
		}
	}
}

func TestPreparedSourceJSONRejectsMalformedOrTrailingRoot(t *testing.T) {
	for _, raw := range []string{"", "null", "[]", "{", `{"units":`, `{"units":[]`, `{} {}`, `{} trailing`} {
		if err := validateCanonicalSourceJSON([]byte(raw)); err == nil {
			t.Fatal("strict root projection accepted malformed input", raw)
		}
		if _, err := DecodeCanonicalStateJSON([]byte(raw)); err == nil {
			t.Fatal("accepted malformed source envelope", raw)
		}
	}
}

// Frozen public decoding pipeline: unchanged old guards, typed codecs, validated
// owned normalization. The optimized pipeline must not manufacture source data.
func originalSourceGuardDecode(raw []byte) (State, error) {
	if err := originalTenSourceJSONGuards(raw); err != nil {
		return State{}, err
	}
	var state State
	if err := json.Unmarshal(raw, &state); err != nil {
		return State{}, fmt.Errorf("decode canonical state: %w", err)
	}
	return canonicalClone(state)
}

func TestPreparedSourceJSONInvalidAdmissionPreservesOriginalFirstError(t *testing.T) {
	for _, raw := range []string{"", `null`, `[]`, `42`, `true`, `"string"`, `{`, `{"units":`, `{"units":[]`, `{} {}`, `{} trailing`, `{"native_good_values":null,"unfinished":}`, `{"diplomatic_protocol":{},"unfinished":}`} {
		// Error order follows the currently selected raw guards, including newer
		// independently added profiles in mixed integrations. The positive/raw
		// dependency oracle above remains frozen to the original ten guards.
		var oldErr error
		for _, guard := range canonicalSourceJSONGuards {
			if oldErr = guard.validate([]byte(raw)); oldErr != nil {
				break
			}
		}
		if oldErr == nil {
			var state State
			if err := json.Unmarshal([]byte(raw), &state); err != nil {
				oldErr = fmt.Errorf("decode canonical state: %w", err)
			} else {
				_, oldErr = canonicalClone(state)
			}
		}
		_, newErr := decodeCanonicalStateJSON([]byte(raw))
		if oldErr == nil || newErr == nil || oldErr.Error() != newErr.Error() {
			t.Fatalf("first admission error changed for %q: old=%v new=%v", raw, oldErr, newErr)
		}
	}
}

func TestPreparedSourceJSONCompletePositiveStateAndLastFieldAttackEquivalence(t *testing.T) {
	cases := map[string]func(*testing.T) State{
		"legacy": func(t *testing.T) State { return fixtureState() },
		"protocol": func(t *testing.T) State {
			s, p := diplomaticProtocolFixture(t)
			next, err := InitializeDiplomaticProtocol(s, p)
			if err != nil {
				t.Fatal(err)
			}
			return next
		},
		"goods": func(t *testing.T) State { s, _ := nativeGoodsWorldState(t); return s },
		"trade": func(t *testing.T) State {
			s, _ := nativeRoutesState(t)
			appendNativeTrader(t, &s, "source-trader", "player-a")
			return s
		},
		"health":   func(t *testing.T) State { s, _ := nativeExactHealthState(t); return s },
		"movement": func(t *testing.T) State { s, _ := nativeExactMovementState(t); return s },
		"cells":    func(t *testing.T) State { s, _ := nativeCellObjectsFixture(t); return s },
		"world":    func(t *testing.T) State { s, _ := nativeWorldHistoryState(t); return s },
		"turn":     func(t *testing.T) State { return nativeSourceTurnFixture(t, "simultaneous") },
		"transit":  func(t *testing.T) State { return nativeTransitFixture(t) },
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			state := build(t)
			raw, err := CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			want, err := originalSourceGuardDecode(raw)
			if err != nil {
				t.Fatal("original fixture admission", err)
			}
			got, err := decodeCanonicalStateJSON(raw)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("complete selected state changed", err)
			}
			// Duplicate optional roots and physical member arrays cannot hide their first
			// selected occurrence behind a clean final field. Preserve every raw envelope.
			for _, suffix := range []string{`,"units":[]}`, `,"Units":[]}`, `,"tiles":[]}`, `,"native_source_turn":null}`, `,"native_good_values":null}`, `,"native_army_roster":null}`, `,"pollution":{}}`} {
				attack := append(append([]byte(nil), raw[:len(raw)-1]...), suffix...)
				before, oldErr := originalSourceGuardDecode(attack)
				after, newErr := decodeCanonicalStateJSON(attack)
				if (oldErr == nil) != (newErr == nil) || oldErr == nil && !reflect.DeepEqual(before, after) {
					t.Fatal("last-field admission changed", suffix, oldErr, newErr)
				}
			}
		})
	}
}

func BenchmarkPreparedSourceJSONGuards(b *testing.B) {
	raw := append([]byte(`{"rules":{"definitions":"`), bytes.Repeat([]byte("a"), 1<<20)...)
	raw = append(raw, []byte(`"},"units":[],"tiles":[]}`)...)
	b.Run("OriginalTenScans", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			if err := originalTenSourceJSONGuards(raw); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("ProjectedOneScan", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			if err := validateCanonicalSourceJSON(raw); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// Serially rescanning the large unrelated rules pin for every native guard is
// not acceptable. Keep all guard semantics, but limit cost to a few root scans.
func TestPreparedSourceJSONEnvelopeScanBudget(t *testing.T) {
	raw := append([]byte(`{"rules":{"definitions":"`), bytes.Repeat([]byte("a"), 1<<20)...)
	raw = append(raw, []byte(`"},"units":[],"tiles":[]}`)...)
	measure := func(fn func() error) uint64 {
		t.Helper()
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for n := 0; n < 3; n++ {
			if err := fn(); err != nil {
				t.Fatal(err)
			}
		}
		runtime.ReadMemStats(&after)
		return (after.TotalAlloc - before.TotalAlloc) / 3
	}
	baseline := measure(func() error {
		d := json.NewDecoder(bytes.NewReader(raw))
		var value json.RawMessage
		return d.Decode(&value)
	})
	guarded := measure(func() error { return validateCanonicalSourceJSON(raw) })
	t.Logf("one root=%dB/op; source guards=%dB/op", baseline, guarded)
	if guarded > 4*baseline {
		t.Fatalf("native envelope guards repeatedly copy unrelated rules: root=%dB guarded=%dB", baseline, guarded)
	}
}
