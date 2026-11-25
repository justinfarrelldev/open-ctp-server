package ai

import (
	"context"
	"testing"
)

func TestCoastalTransportActionRequiresReservation(t *testing.T) {
	var runtime SchedulerRuntime
	if err := validateSchedulerCoastalTransport(context.Background(), ControllerInput{}, runtime); err != nil {
		t.Fatal(err)
	}
	runtime.TransportAction = &SchedulerTransportAction{}
	if err := validateSchedulerCoastalTransport(context.Background(), ControllerInput{}, runtime); err == nil {
		t.Fatal("unreserved transport action accepted")
	}
}
