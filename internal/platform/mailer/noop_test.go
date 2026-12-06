package mailer

import (
	"context"
	"testing"
)

func TestNoop_SendsNothingAndSucceeds(t *testing.T) {
	var m Mailer = Noop{}
	if err := m.Send(context.Background(), Message{To: []string{"a@example.com"}}); err != nil {
		t.Fatalf("Send: %v", err)
	}
}
