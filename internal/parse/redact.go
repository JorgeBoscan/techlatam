package parse

import (
	"encoding/json"
	"fmt"
	"io"
)

const redacted = "[redacted]"

// Rule patterns and red-flag phrases are private data, and job text is
// untrusted. Nothing here may print them through fmt, slog or encoding/json, so
// a stray %v or log field cannot leak them.

// hidden is embedded in the internal types that hold a pattern, a phrase or job
// text: its methods are promoted, so fmt, encoding/json, encoding/gob and slog
// (which use them) show only a placeholder for the whole value.
type hidden struct{}

func (hidden) Format(f fmt.State, _ rune)   { _, _ = io.WriteString(f, redacted) }
func (hidden) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }
func (hidden) GobEncode() ([]byte, error)   { return []byte(redacted), nil }

// The data-file entries are decoded by YAML, and Input is built as a plain
// struct literal by callers, so none of them can embed hidden: they get the
// methods directly.
func (ruleEntry) Format(f fmt.State, r rune)   { hidden{}.Format(f, r) }
func (ruleEntry) MarshalJSON() ([]byte, error) { return hidden{}.MarshalJSON() }
func (ruleEntry) GobEncode() ([]byte, error)   { return hidden{}.GobEncode() }
func (flagEntry) Format(f fmt.State, r rune)   { hidden{}.Format(f, r) }
func (flagEntry) MarshalJSON() ([]byte, error) { return hidden{}.MarshalJSON() }
func (flagEntry) GobEncode() ([]byte, error)   { return hidden{}.GobEncode() }
func (Input) Format(f fmt.State, r rune)       { hidden{}.Format(f, r) }
func (Input) MarshalJSON() ([]byte, error)     { return hidden{}.MarshalJSON() }
func (Input) GobEncode() ([]byte, error)       { return hidden{}.GobEncode() }

// Format prints only the version, for every verb, by value or by pointer. The
// compiled rules sit behind a func, because fmt's reflection cannot call
// methods on unexported fields and would otherwise walk into them.
func (p Parser) Format(f fmt.State, _ rune) {
	_, _ = fmt.Fprintf(f, "parse.Parser{version:%s}", p.version)
}

// MarshalJSON writes only the version.
func (p Parser) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Version string `json:"version"`
	}{p.version})
}
