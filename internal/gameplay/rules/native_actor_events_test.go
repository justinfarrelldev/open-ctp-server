package rules

import "testing"

func TestNativeActorEventsSelector(t *testing.T) {
	for _, raw := range []string{`{"native_actor_events_version":null}`, `{"native_actor_eventſ_version":"ctp2-actor-events-v1"}`, `{"NATIVE_ACTOR_EVENTS_VERSION":"ctp2-actor-events-v1"}`, `{"native_actor_events_version":"ctp2-actor-events-v1","native_actor_events_version":"ctp2-actor-events-v1"}`} {
		if validateNativeSourceEventsJSON([]byte(raw)) == nil {
			t.Fatalf("accepted ambiguous pin: %s", raw)
		}
	}
	if err := validateNativeSourceEventsJSON([]byte(`{}`)); err != nil {
		t.Fatal(err)
	}
}
