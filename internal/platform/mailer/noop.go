package mailer

import "context"

// Noop is the Mailer when no mail server is configured (AWS): it sends nothing and reports success.
// Email returns with the monthly digest (docs/DECISIONS.md, 2026-12-05).
type Noop struct{}

// Send does nothing.
func (Noop) Send(context.Context, Message) error { return nil }
