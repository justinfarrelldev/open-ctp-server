package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCapturedCountryFrameRead(t *testing.T) {
	dir := os.Getenv("CTP_COUNTRY_CURSOR_STEPS")
	if dir == "" {
		t.Skip("requires established country cursor steps")
	}
	for i := 1; i+1 < len(nativeCountryPhases); i++ {
		phase := nativeCountryPhases[i]
		t.Run(string(phase), func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(dir, string(phase)+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var s State
			if err := json.Unmarshal(raw, &s); err != nil {
				t.Fatal(err)
			}
			events := s.NativeSourceTurn.Events
			actor := events.SelectedActor
			ref, err := CurrentNativeSourceCallbackReference(s, actor, events.Current.Callback)
			if err != nil {
				t.Fatal(err)
			}
			pl, _ := playerByIDValue(s, actor)
			n := nationForID(&s, pl.NationID)
			c := cloneNativeParticipantCursor(n.NativeParticipant)
			a := &NativeParticipantProgressAdmission{origin: &nativeParticipantProgressOrigin{scope: NativeParticipantProgressRequest{Cursor: *c, SourceCallback: &ref}}}
			kind := map[NativeParticipantPhase]NativeSourceCallbackKind{NativeParticipantPhasePublicWorks: NativeSourceCallbackPublicWorks, NativeParticipantPhaseScience: NativeSourceCallbackScience, NativeParticipantPhaseResearch: NativeSourceCallbackResearch, NativeParticipantPhaseMap: NativeSourceCallbackMapAnalysis}[nativeCountryPhases[i+1]]
			run := func(fast bool) State {
				v := s
				v.Nations = append([]Nation(nil), s.Nations...)
				if fast {
					err = advanceNativeSourceCountry(&v, a)
				} else {
					if err = ValidateNativeSourceCallbackReference(v, ref, ref.Callback, actor); err == nil {
						n := nationForID(&v, pl.NationID)
						n.NativeParticipant = cloneNativeParticipantCursor(n.NativeParticipant)
						n.NativeParticipant.Phase = nativeCountryPhases[i+1]
						err = enterNativeSourceCallback(&v, kind)
					}
				}
				if err != nil {
					t.Fatal(err)
				}
				return v
			}
			want, got := run(false), run(true)
			if !reflect.DeepEqual(want, got) {
				t.Fatal("frontier differs")
			}
			cold := testing.AllocsPerRun(2, func() { run(false) })
			warm := testing.AllocsPerRun(2, func() { run(true) })
			t.Logf("frame allocations %.0f→%.0f", cold, warm)
			if warm >= cold*.9 {
				t.Fatalf("redundant sweep: %.0f vs %.0f allocations", warm, cold)
			}
		})
	}
}
