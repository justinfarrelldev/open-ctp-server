package mapview

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility/internal/mapmint"
)

func TestProjectorRequiresVisibilityMint(t *testing.T) {
	var zero Projector[int, int, int]
	invalid := New(mapmint.Token{}, func(int, int) (int, bool, error) { t.Fatal("zero token installed a projector"); return 0, true, nil })
	for _, p := range []Projector[int, int, int]{zero, invalid} {
		if _, ok, err := p.Project(1, 2); ok || err != nil {
			t.Fatalf("unminted projector: %v %v", ok, err)
		}
	}
}
