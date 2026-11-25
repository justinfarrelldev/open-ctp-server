package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// This proof is coupled to these reviewed guard bodies, not just their names.
// A semantic guard change requires re-review of native-key absence safety.
// The extra reviewed bodies preserve newer working profiles without activating them.
var reviewedAbsenceGuardBodies = map[string][]string{
	"validateDiplomaticProtocolJSON":          {"eb70016788e494b665237becc41d274c4b2a45618a377025aae958605e01d026"},
	"validateNativeDiplomaticParticipantJSON": {"0f39b057d2b908d09659e047079aa02fa2ac086a0cc33c5409922e52c47711b1"},
	"validateNativeMapIntelligenceJSON":       {"afa153fceeffa0d96f57a22c9570c7e98477f66eb102ecdce671b99a4c2800cf"},
	"validateNativePhysicalOrderStateJSON":    {"be51d067df8417dc76e8c3425d4aa60c1fed59af099f1584d71c9d64dc16ed8a"},
	"validateNativeSourceTurnJSON":            {"0797802b05ff38ccc1d101cb34b9f220fbca8e64ecd70dd5f19501d0be78efd4"},
	"validateNativeTradeStateJSON":            {"77ebdbf8805746e9a6d13430ecc5ff5380dd28426279fd056eaa840dcdaab667"},
	"validateNativeTransitStateJSON":          {"a2b9d272a352663debe2eb405c19e14970f78d25f13e15340423e28039a081ed"},
	"validateNativeUnitHealthStateJSON":       {"165a1b3337b4c58526d7777d7ce0aad2c0f8d0cff991d241db47d229c6e15be5", "7603e66bc99f28c1e11eb79cc9866e285bfc856699bffb2f51c377dbd78e6cf5"},
	// Vision guards only optional unit child keys; plain typed Unit remains
	// the container-shape proof. No new custom Unit decoder/legacy parsing.
	"validateNativeUnitVisionStateJSON":   {"1c0f738c115ba0bd49a3f446d150cf738ce718d0a842b0669ba5d82393b7bd57"},
	"validateNativeUnitMovementStateJSON": {"39edb2793c29c91b1e06275c2c651766eef088a7686cddd3369c9f27527fe2bc"},
	"validateNativeWorldGoodsJSON":        {"900b2e02d13d780d614060ee6380e8ad98f5e4e0508b968e9920c334bf0d1644"},
	"validateNativeWorldStateJSON":        {"5b10d11319f0a3765354c875eddf455f919774aed5fcf2008021fc5f05866fab"},
	"validateSourceCellEnvironmentJSON":   {"cf92b85b085fcec61a37caaaf9d284a903f2d3b8b01d646015fb26d3b289be27"},
}

func TestCanonicalSourceAbsenceRawGuardDependencyAudit(t *testing.T) {
	funcs := map[string]*ast.FuncDecl{}
	sets := map[string]*token.FileSet{}
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok {
				funcs[fn.Name.Name] = fn
				sets[fn.Name.Name] = set
			}
		}
	}
	protected := map[string]bool{}
	for _, key := range canonicalSourceAbsenceKeys {
		protected[string(key)] = true
	}
	for _, guard := range canonicalSourceJSONGuards {
		full := runtime.FuncForPC(reflect.ValueOf(guard.validate).Pointer()).Name()
		name := full[strings.LastIndex(full, ".")+1:]
		fn := funcs[name]
		if fn == nil {
			t.Fatal("unreviewed raw guard implementation", name)
		}
		var formatted bytes.Buffer
		if err := format.Node(&formatted, sets[name], fn.Body); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(formatted.Bytes())
		digest := hex.EncodeToString(sum[:])
		known := false
		for _, allowed := range reviewedAbsenceGuardBodies[name] {
			known = known || digest == allowed
		}
		if !known {
			t.Fatal("raw guard changed: re-review complete absence proof and dependency inventory", name, digest)
		}
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			value, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatal(err)
			}
			identifier := len(value) > 0
			for _, r := range value {
				identifier = identifier && (r >= 'a' && r <= 'z' || r == '_')
			}
			if identifier && value != "null" && value != "units" && value != "tiles" && value != "pollution" && !protected[value] {
				t.Fatal("guard key absent from complete proof", name, value)
			}
			return true
		})
	}
	// The shape proof uses ordinary typed Units. A future custom decoder could
	// accept a non-object shape the earlier raw transit guard would reject.
	unmarshaller := reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()
	for _, typ := range []reflect.Type{reflect.TypeOf(State{}), reflect.TypeOf(Unit{}), reflect.TypeOf([]Unit{})} {
		if typ.Implements(unmarshaller) || reflect.PointerTo(typ).Implements(unmarshaller) {
			t.Fatal("typed shape proof requires custom-decoder review", typ)
		}
	}
}
