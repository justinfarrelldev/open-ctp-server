package main

import (
	"fmt"
	"go/types"
	"strings"
)

// Emit from the same exhaustively visited schema as the owned clone. Never
// treat a comparable pointer or a struct containing one as a scalar leaf.
func (g *generator) equalName(n *types.Named) string {
	if g.wire && g.floats[n] {
		return "runtimeWireEqual" + g.name(n.Obj().Pkg()) + n.Obj().Name()
	}
	return "runtimeEqual" + g.name(n.Obj().Pkg()) + n.Obj().Name()
}
func (g *generator) structComparison(s *types.Struct) string {
	var fields []string
	for i := 0; i < s.NumFields(); i++ {
		f := s.Field(i)
		fields = append(fields, g.equalExpr(f.Type(), "a."+f.Name(), "b."+f.Name()))
	}
	if len(fields) == 0 {
		return "true"
	}
	return strings.Join(fields, " &&\n")
}
func (g *generator) scalarEquality(t types.Type) bool {
	t = types.Unalias(t)
	return !g.refs[t] && !(g.wire && g.floats[t])
}
func (g *generator) comparator(t types.Type) string {
	if g.scalarEquality(t) {
		return "runtimeEqualValue[" + g.typeName(t) + "]"
	}
	if n, ok := types.Unalias(t).(*types.Named); ok {
		if _, ok := t.Underlying().(*types.Struct); ok {
			return g.equalName(n)
		}
	}
	return fmt.Sprintf("func(a,b %s)bool{return %s}", g.typeName(t), g.equalExpr(t, "a", "b"))
}
func (g *generator) equalExpr(t types.Type, a, b string) string {
	if g.scalarEquality(t) {
		return a + " == " + b
	}
	var helper string
	var elem types.Type
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch u.Kind() {
		case types.Float64:
			return fmt.Sprintf("runtimeFloat64Bits(%s) == runtimeFloat64Bits(%s)", a, b)
		case types.Float32:
			return fmt.Sprintf("runtimeFloat32Bits(%s) == runtimeFloat32Bits(%s)", a, b)
		}
		panic("unexpected wire scalar")
	case *types.Pointer:
		helper, elem = "runtimeEqualPointer", u.Elem()
	case *types.Slice:
		if types.Identical(u.Elem(), types.Typ[types.Uint8]) {
			return fmt.Sprintf("runtimeEqualBytes(%s,%s)", a, b)
		}
		helper, elem = "runtimeEqualSlice", u.Elem()
	case *types.Map:
		helper, elem = "runtimeEqualMap", u.Elem()
	case *types.Struct:
		if n, ok := types.Unalias(t).(*types.Named); ok {
			return fmt.Sprintf("%s(%s,%s)", g.equalName(n), a, b)
		}
		return fmt.Sprintf("func(a,b %s)bool{return %s}(%s,%s)", g.typeName(t), g.structComparison(u), a, b)
	default:
		panic("unexpected rule reference")
	}
	return fmt.Sprintf("%s(%s,%s,%s)", helper, a, b, g.comparator(elem))
}
