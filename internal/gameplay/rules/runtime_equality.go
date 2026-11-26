package rules

import (
	"bytes"
	"reflect"
)

// EqualRuntimeRules compares all rule inputs with DeepEqual semantics. In
// particular nil and empty slices, and a missing key vs its zero value, are
// distinct. Map/slice identity preserves reflexivity for shared NaN leaves.
func EqualRuntimeRules(a, b *RuntimeRules) bool {
	return runtimeEqualPointer(a, b, runtimeEqualRuntimeRules)
}
func runtimeEqualValue[T comparable](a, b T) bool { return a == b }
func runtimeEqualBytes(a, b []byte) bool          { return (a == nil) == (b == nil) && bytes.Equal(a, b) }
func runtimeEqualPointer[T any](a, b *T, equal func(T, T) bool) bool {
	return a == b || a != nil && b != nil && equal(*a, *b)
}
func runtimeEqualSlice[T any](a, b []T, equal func(T, T) bool) bool {
	if len(a) != len(b) || (a == nil) != (b == nil) {
		return false
	}
	if len(a) == 0 || &a[0] == &b[0] {
		return true
	}
	for i := range a {
		if !equal(a[i], b[i]) {
			return false
		}
	}
	return true
}
func runtimeEqualMap[K comparable, V any](a, b map[K]V, equal func(V, V) bool) bool {
	if len(a) != len(b) || (a == nil) != (b == nil) {
		return false
	}
	if len(a) == 0 || reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer() {
		return true
	}
	for k, x := range a {
		y, ok := b[k]
		if !ok || !equal(x, y) {
			return false
		}
	}
	return true
}
