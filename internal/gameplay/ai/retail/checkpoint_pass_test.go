package retail

import (
	"bytes"
	"context"
	"testing"
)

func TestReadSchedulePassUsesOnlyExactCheckpoint(t *testing.T) {
	s := newTestSchedule(t, completionFixture())
	s.checkpoint.Identity.Pass = 123
	raw, hash, err := EncodeSchedule(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeSchedule(context.Background(), raw, hash, s.checkpoint.Identity); err != nil {
		t.Fatal(err)
	}
	n := testing.AllocsPerRun(5, func() {
		p, err := ReadSchedulePass(raw, hash)
		if err != nil || p != 123 {
			t.Fatal(p, err)
		}
	})
	if n != 0 {
		t.Fatalf("verified ordinal read allocated %.0f times", n)
	}
	changed := bytes.Replace(raw, []byte(`"pass":123`), []byte(`"pass":124`), 1)
	if p, err := ReadSchedulePass(changed, hash); p != 124 || err != nil {
		t.Fatalf("stale ordinal %d (%v)", p, err)
	}
	if _, err := ReadSchedulePass([]byte(`{"identity":{"pass":123},"cursor":"bad"}`), hash); err == nil {
		t.Fatal("lost malformed checkpoint error")
	}
}
