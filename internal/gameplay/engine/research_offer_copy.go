package engine

import (
	"math"
	"reflect"
	"unicode/utf8"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

var ownedResearchOfferCacheType = reflect.TypeOf(NativeResearchOfferCache{})
var ownedResearchOfferCachePointerType = reflect.TypeOf((*NativeResearchOfferCache)(nil))
var ownedResearchOfferCopyModelSupported = researchOfferCopyModelSupported(ownedResearchOfferCacheType)

// Type metadata only. Future fields/tags/leaf types/encoders/methods disable the
// shortcut, not typed or raw validation. The existing decoder's guard-only body
// and clone's ownership semantics are independently inventoried in tests.
func researchOfferCopyModelSupported(typ reflect.Type) bool {
	if typ != ownedResearchOfferCacheType || typ.Kind() != reflect.Struct || typ.NumField() != 6 || typ.NumMethod() != 0 {
		return false
	}
	ptr := reflect.PointerTo(typ)
	if ptr.NumMethod() != 1 {
		return false
	}
	method := ptr.Method(0)
	if method.Name != "UnmarshalJSON" || method.Type != reflect.TypeOf((*NativeResearchOfferCache).UnmarshalJSON) {
		return false
	}
	fields := []struct {
		name, tag string
		typ       reflect.Type
	}{
		{"Version", "version", reflect.TypeOf("")},
		{"Ages", "ages", reflect.TypeOf([]uint16(nil))},
		{"Offered", "offered", reflect.TypeOf([]bool(nil))},
		{"JustEnabled", "just_enabled", reflect.TypeOf(int(0))},
		{"ResetCount", "reset_count", reflect.TypeOf(int64(0))},
		{"LastAdvanceID", "last_advance_id", reflect.TypeOf((*string)(nil))},
	}
	for n, want := range fields {
		field := typ.Field(n)
		if field.Name != want.name || string(field.Tag) != "json:\""+want.tag+"\"" || field.Type != want.typ || field.Anonymous || field.PkgPath != "" {
			return false
		}
	}
	return true
}

// Pure JSON-semantic ownership copy, NEVER source/cache/game admission. Only
// values that would pass EVERY original typed guard use this path. Uncertain
// values retain the original codec, including its first error and UTF8 repair.
func copyOwnedResearchOfferCache(value reflect.Value) (reflect.Value, bool, error) {
	if !ownedResearchOfferCopyModelSupported {
		return reflect.Value{}, false, nil
	}
	var cache *NativeResearchOfferCache
	switch value.Type() {
	case ownedResearchOfferCachePointerType:
		if value.IsNil() {
			return reflect.Zero(value.Type()), true, nil
		}
		cache = value.Interface().(*NativeResearchOfferCache)
	case ownedResearchOfferCacheType:
		c := value.Interface().(NativeResearchOfferCache)
		cache = &c
	default:
		return reflect.Value{}, false, nil
	}
	if cache.Version != NativeResearchOfferCacheVersion || cache.Ages == nil || cache.Offered == nil || cache.LastAdvanceID == nil {
		return reflect.Value{}, false, nil
	}
	if len(cache.Ages) == 0 || len(cache.Ages) > rules.MaxResearchOfferAdvances || len(cache.Ages) != len(cache.Offered) {
		return reflect.Value{}, false, nil
	}
	if cache.ResetCount < 1 || cache.ResetCount > math.MaxInt32 || cache.JustEnabled < 0 || cache.JustEnabled > len(cache.Ages) || !utf8.ValidString(*cache.LastAdvanceID) {
		return reflect.Value{}, false, nil
	}
	for _, age := range cache.Ages {
		if age > rules.MaxResearchOfferAge {
			return reflect.Value{}, false, nil
		}
	}
	copied := cloneNativeResearchOffers(cache)
	if value.Type() == ownedResearchOfferCachePointerType {
		return reflect.ValueOf(copied), true, nil
	}
	return reflect.ValueOf(*copied), true, nil
}
