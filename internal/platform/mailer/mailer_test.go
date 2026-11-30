package mailer

import (
	"context"
	"errors"
	"net/smtp"
	"strings"
	"testing"
)

var _ Mailer = (*SMTPMailer)(nil) // compile-time interface conformance.

func TestNewSMTPMailer_SetsAddrAndDefaultSender(t *testing.T) {
	m := NewSMTPMailer("localhost", 1025)
	if m.addr != "localhost:1025" {
		t.Errorf("addr = %q, want %q", m.addr, "localhost:1025")
	}
	if m.send == nil {
		t.Error("send func is nil, want net/smtp.SendMail by default")
	}
}

func TestSend_CallsSendFuncWithBuiltMessage(t *testing.T) {
	var gotAddr, gotFrom string
	var gotTo []string
	var gotMsg []byte

	m := &SMTPMailer{
		addr: "localhost:1025",
		send: func(addr string, _ smtp.Auth, from string, to []string, msg []byte) error {
			gotAddr, gotFrom, gotTo, gotMsg = addr, from, to, msg
			return nil
		},
	}

	msg := Message{From: "hola@techlatam.dev", To: []string{"dev@example.com"}, Subject: "hi", Body: "hello"}
	if err := m.Send(context.Background(), msg); err != nil {
		t.Fatalf("Send(): %v", err)
	}

	if gotAddr != "localhost:1025" {
		t.Errorf("addr passed to send = %q", gotAddr)
	}
	if gotFrom != msg.From {
		t.Errorf("from passed to send = %q, want %q", gotFrom, msg.From)
	}
	if len(gotTo) != 1 || gotTo[0] != "dev@example.com" {
		t.Errorf("to passed to send = %v", gotTo)
	}
	body := string(gotMsg)
	if !strings.Contains(body, "Subject: hi") || !strings.Contains(body, "hello") {
		t.Errorf("built message missing subject or body: %q", body)
	}
}

func TestSend_WrapsSendFuncError(t *testing.T) {
	m := &SMTPMailer{
		addr: "localhost:1025",
		send: func(string, smtp.Auth, string, []string, []byte) error {
			return errors.New("connection refused")
		},
	}
	err := m.Send(context.Background(), Message{From: "a@b.com", To: []string{"c@d.com"}})
	if err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("Send() = %v, want an error naming the underlying failure", err)
	}
}
