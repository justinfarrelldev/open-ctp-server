package service

import "testing"

func TestAIPrivateReadRejectsNilContextBeforeDatabase(t *testing.T) {
	svc, mock := newMockService(t)
	if _, err := NewAIGateway(svc).ControllerInput(nil, 44, "account-7"); err == nil {
		t.Fatal("nil private-read context admitted")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
