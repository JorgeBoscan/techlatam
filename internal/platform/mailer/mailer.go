// Package mailer sends mail behind the Mailer interface
// (docs/ARCHITECTURE.md §3). The local implementation talks to Mailpit
// over plain SMTP; an AWS implementation (SES) is a later mission's
// adapter behind this same interface. No product behaviour lives here
// (C-002): callers decide what to send and when.
package mailer

import (
	"context"
	"fmt"
	"net/smtp"
	"strings"
)

// Message is a plain-text email, the only shape this mission needs.
type Message struct {
	From    string
	To      []string
	Subject string
	Body    string
}

// Mailer sends a Message.
type Mailer interface {
	Send(ctx context.Context, msg Message) error
}

// sendFunc matches net/smtp.SendMail's signature. Injecting it lets tests
// exercise SMTPMailer.Send without a real SMTP listener.
type sendFunc func(addr string, a smtp.Auth, from string, to []string, msg []byte) error

// SMTPMailer sends mail over plain SMTP with no auth and no TLS — correct
// for the local Mailpit sink, never for a real mail provider.
type SMTPMailer struct {
	addr string
	send sendFunc
}

// NewSMTPMailer returns a Mailer that dials host:port with net/smtp.
func NewSMTPMailer(host string, port int) *SMTPMailer {
	return &SMTPMailer{addr: fmt.Sprintf("%s:%d", host, port), send: smtp.SendMail}
}

// Send implements Mailer. net/smtp has no context support, so ctx is
// unused here (ponytail: no cancellation mid-send; add a context-aware
// client if a later mission needs one).
func (m *SMTPMailer) Send(_ context.Context, msg Message) error {
	if err := m.send(m.addr, nil, msg.From, msg.To, buildMessage(msg)); err != nil {
		return fmt.Errorf("mailer: send via %s: %w", m.addr, err)
	}
	return nil
}

func buildMessage(msg Message) []byte {
	header := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\n\r\n",
		msg.From,
		strings.Join(msg.To, ", "),
		msg.Subject,
	)
	return []byte(header + msg.Body)
}
