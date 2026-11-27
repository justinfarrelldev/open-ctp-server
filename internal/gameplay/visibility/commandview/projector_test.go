package commandview

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility/internal/commandmint"
)

func TestUnmintedCommandSightCannotReadOriginal(t *testing.T) {
	projector := New(commandmint.Token{}, func(int) (int, []int, error) { t.Fatal("unminted code received original"); return 0, nil, nil })
	if _, fog, ok, err := projector.Project(1); ok || fog != nil || err != nil {
		t.Fatal("unminted projection", ok, fog, err)
	}
}
