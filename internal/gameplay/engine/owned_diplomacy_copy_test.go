package engine

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
)

func checkOwnedDiplomacy(t *testing.T, p *NativeDiplomacyState) {
	t.Helper()
	s := State{NativeDiplomacy: p}
	var got State
	var ge, errorWire error
	var expected reflect.Value
	typed := func() { got, ge = copyOwnedStateFields(s) }
	wire := func() { expected, errorWire = jsonCodecCopy(reflect.ValueOf(p)) }
	typed()
	wire()
	if fmt.Sprint(ge) != fmt.Sprint(errorWire) {
		t.Fatalf("error mismatch got %v want %v", ge, errorWire)
	}
	if ge != nil {
		return
	}
	if !reflect.DeepEqual(got.NativeDiplomacy, expected.Interface()) {
		t.Fatal("copy differs from wire")
	}
	if len(p.Actors) > 0 {
		got.NativeDiplomacy.Actors[0].PlayerID = "changed"
		if p.Actors[0].PlayerID == "changed" {
			t.Fatal("actor alias")
		}
	}

}
func BenchmarkCapturedOwnedDiplomacy(b *testing.B) {
	s := capturedBatchState(b)
	p := reflect.ValueOf(s.NativeDiplomacy)
	b.Run("ordinary", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			if _, err := jsonCodecCopy(p); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("owned", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			if _, used, err := copyOwnedDiplomacy(p); !used || err != nil {
				b.Fatal(used, err)
			}
		}
	})
}
func TestCapturedOwnedDiplomacy(t *testing.T) {
	s := capturedBatchState(t)
	if s.NativeDiplomacy == nil || len(s.NativeDiplomacy.Actors) == 0 {
		t.Fatal("missing diplomacy")
	}
	checkOwnedDiplomacy(t, s.NativeDiplomacy)
}

// If a future required field can encode null, the fast path needs an
// explicit precondition before it can bypass the closed-object decoder.
func TestOwnedDiplomacyEnvelopeContract(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeFor[NativeDiplomacyState](), reflect.TypeFor[NativeDiplomaticParticipant]()} {
		if reflect.PointerTo(typ).Implements(reflect.TypeFor[json.Marshaler]()) {
			t.Fatal("custom envelope encoder", typ)
		}
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if strings.Contains(f.Tag.Get("json"), ",omitempty") || typ == reflect.TypeFor[NativeDiplomacyState]() && f.Name == "Actors" {
				continue
			}
			switch f.Type.Kind() {
			case reflect.String, reflect.Int, reflect.Int64, reflect.Uint64, reflect.Struct:
			default:
				t.Fatalf("review required %s.%s", typ, f.Name)
			}
			if reflect.PointerTo(f.Type).Implements(reflect.TypeFor[json.Marshaler]()) {
				t.Fatalf("review required encoder %s.%s", typ, f.Name)
			}
		}
	}
}
func TestOwnedDiplomacyBoundAndShape(t *testing.T) {
	core, err := diplomacy.NewParticipantCore([]string{"neighbor"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []*NativeDiplomacyState{{}, {Actors: []NativeDiplomaticParticipant{}}, {Actors: []NativeDiplomaticParticipant{{Core: core, PlayerID: "x\xff"}}}, {Actors: []NativeDiplomaticParticipant{{}}}, {Version: strings.Repeat("<", maxNativeDiplomacyBytes/6+1), Actors: []NativeDiplomaticParticipant{}}} {
		checkOwnedDiplomacy(t, p)
	}
}
