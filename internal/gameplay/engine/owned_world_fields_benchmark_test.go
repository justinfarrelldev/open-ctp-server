package engine

import (
	"reflect"
	"testing"
)

// Compare the actual top-level copy costs at an established frontier. Run with
// CTP_VALIDATION_CAPTURE pointing to the canonical revision-97 capture.
func BenchmarkCapturedOwnedWorldFields(b *testing.B) {
	s := reflect.ValueOf(capturedBatchState(b))
	for i := 0; i < s.NumField(); i++ {
		f := s.Type().Field(i)
		if !f.IsExported() || f.Tag.Get("json") == "-" || s.Field(i).IsZero() {
			continue
		}
		b.Run(f.Name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				if _, err := ownedStateCopier.CopyReflect(s.Field(i)); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
