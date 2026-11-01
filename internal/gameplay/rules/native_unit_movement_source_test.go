package rules

import "testing"

func TestNativeUnitMovementSourceTokenShapesNotLossyRawFieldLines(t *testing.T) {
	t.Run("source parser admits same-line assignments", func(t *testing.T) {
		p, err := CompileNativeUnitMovement([]byte("UNIT_A { MaxMovePoints 2.25 LossMoveToDmgNone }"))
		if err != nil || len(p) != 1 || p[0].Maximum != 2.25 || !p[0].LossMoveNone {
			t.Fatal(p, err)
		}
	})
	for name, raw := range map[string]string{
		"flag block":                "UNIT_A { LossMoveToDmgNone {} }",
		"numeric value block":       "UNIT_A { MaxMovePoints 2.25 {} }",
		"duplicate source identity": "UNIT_A {MaxMovePoints 1}\nUNIT_A {MaxMovePoints 2}",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := CompileNativeUnitMovement([]byte(raw)); err == nil {
				t.Fatal("source shape collapsed into an admitted record", raw)
			}
		})
	}
}
