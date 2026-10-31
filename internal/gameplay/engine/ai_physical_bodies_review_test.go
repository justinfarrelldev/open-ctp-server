package engine

import "testing"

func TestPhysicalBodyAdmissionRejectsImpossibleReferenceScalars(t *testing.T) {
	state := physicalBodyFixture(t)
	command := fixtureCommand()
	command.Type = CommandSleep
	command.Payload = []byte(`{"unit_id":"actor"}`)
	_, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	original := events[0].AIObservations.PhysicalBodies[0]
	for _, kind := range []string{"negative-before-movement", "negative-after-health"} {
		t.Run(kind, func(t *testing.T) {
			forged := cloneAIPhysicalBodies([]AIPhysicalBodyObservation{original})[0]
			switch kind {
			case "negative-before-movement":
				forged.OwnBefore[0].Movement = -1
			case "negative-after-health":
				forged.OwnAfter[0].Health = -1
			}
			if err := ValidateAIPhysicalBodyObservation(forged, command.ActorPlayerID, state.Phase.Turn); err == nil {
				t.Fatal("impossible actual physical reference admitted")
			}
		})
	}
}
