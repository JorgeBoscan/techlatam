package tracing

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

// The X-Ray daemon protocol: one UDP datagram per document, led by this header line.
const (
	protocolHeader = `{"format":"json","version":1}` + "\n"
	writeTimeout   = 100 * time.Millisecond // a send never holds a request longer than this
	warnEvery      = time.Minute
)

// A trace header is only trusted when it has the documented shape: its ids are copied into our documents.
var (
	rootPattern   = regexp.MustCompile(`^1-[0-9a-f]{8}-[0-9a-f]{24}$`)
	parentPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)
)

// XRay sends finished spans to the X-Ray daemon over UDP, fire-and-forget: a failed send is dropped (NFR-002).
type XRay struct {
	conn     net.Conn
	lastWarn atomic.Int64 // unix seconds of the last warning, to log at most one a minute
}

// xraySpan is one span in flight. SetAttr and End are for one goroutine at a time.
type xraySpan struct {
	x                 *XRay
	name, id, traceID string
	parentID          string // empty for a root segment
	start             time.Time
	attrs             map[Key]string
	ended             atomic.Bool
}

type spanKey struct{}

// document is the X-Ray segment document. Annotations are the allowlisted attributes and nothing else.
type document struct {
	Name        string         `json:"name"`
	ID          string         `json:"id"`
	TraceID     string         `json:"trace_id"`
	ParentID    string         `json:"parent_id,omitempty"`
	Type        string         `json:"type,omitempty"`
	StartTime   float64        `json:"start_time"`
	EndTime     float64        `json:"end_time"`
	Fault       bool           `json:"fault,omitempty"`
	Annotations map[Key]string `json:"annotations,omitempty"`
}

// NewXRay connects to the daemon at addr (host:port). UDP does not connect to anything, so an unreachable daemon is
// found, and ignored, at send time.
func NewXRay(addr string) (*XRay, error) {
	// The address is the Lambda runtime's own (AWS_XRAY_DAEMON_ADDRESS), never a request value.
	conn, err := net.Dial("udp", addr) //nolint:gosec,noctx // fixed by configuration; UDP dial makes no connection
	if err != nil {
		return nil, fmt.Errorf("tracing: dial the daemon: %w", err)
	}

	return &XRay{conn: conn}, nil
}

func contextWithSpan(ctx context.Context, s *xraySpan) context.Context {
	return context.WithValue(ctx, spanKey{}, s)
}

func spanFromContext(ctx context.Context) *xraySpan {
	s, _ := ctx.Value(spanKey{}).(*xraySpan)

	return s
}

// Start implements Tracer. The parent is, in order: a span in ctx; the trace header in ctx (a subsegment of the
// Lambda's own segment; "not sampled" means no span at all); otherwise a new root segment.
func (x *XRay) Start(ctx context.Context, name string, attrs ...Attr) (context.Context, Span) {
	s := &xraySpan{x: x, name: name, id: randomHex(8), start: time.Now(), attrs: map[Key]string{}}

	switch parent := spanFromContext(ctx); {
	case parent != nil:
		s.traceID, s.parentID = parent.traceID, parent.id
	default:
		root, parentID, sampled := parseHeader(TraceHeader(ctx))
		if !sampled {
			return ctx, Noop{}
		}

		s.traceID, s.parentID = root, parentID
		if root == "" {
			s.traceID = fmt.Sprintf("1-%08x-%s", s.start.Unix(), randomHex(12))
		}
	}

	s.SetAttr(attrs...)

	return contextWithSpan(ctx, s), s
}

// parseHeader reads a trace header. A header that is missing or malformed gives no ids (the caller starts a root) and
// sampled; only an explicit Sampled=0 turns a request off.
func parseHeader(h string) (root, parent string, sampled bool) {
	sampled = true

	for _, part := range strings.Split(h, ";") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")

		switch k {
		case "Root":
			root = v
		case "Parent":
			parent = v
		case "Sampled":
			sampled = v != "0"
		}
	}

	if !rootPattern.MatchString(root) || !parentPattern.MatchString(parent) {
		return "", "", sampled
	}

	return root, parent, sampled
}

// SetAttr implements Span: keys outside the allowlist are dropped here, whatever the caller converted to a Key.
func (s *xraySpan) SetAttr(attrs ...Attr) {
	for _, a := range attrs {
		if allowed[a.Key] {
			s.attrs[a.Key] = a.Value
		}
	}
}

// End implements Span. A non-nil err sets the fault flag and, unless the caller already set one, outcome=error; its
// text is never read.
func (s *xraySpan) End(err error) {
	if !s.ended.CompareAndSwap(false, true) {
		return
	}

	if err != nil {
		if _, set := s.attrs[KeyOutcome]; !set {
			s.attrs[KeyOutcome] = "error"
		}
	}

	d := document{
		Name: s.name, ID: s.id, TraceID: s.traceID, ParentID: s.parentID, Fault: err != nil,
		StartTime: epoch(s.start), EndTime: epoch(time.Now()), Annotations: s.attrs,
	}
	if s.parentID != "" {
		d.Type = "subsegment"
	}

	s.x.send(d)
}

// send writes one datagram. Every failure is swallowed, with at most one warning a minute.
func (x *XRay) send(d document) {
	body, err := json.Marshal(d)
	if err == nil {
		_ = x.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		_, err = x.conn.Write(append([]byte(protocolHeader), body...))
	}

	if err == nil {
		return
	}

	now := time.Now().Unix()
	if last := x.lastWarn.Load(); now-last >= int64(warnEvery/time.Second) && x.lastWarn.CompareAndSwap(last, now) {
		slog.Warn("tracing: a span could not be sent to the X-Ray daemon; further failures are not logged for a minute")
	}
}

func epoch(t time.Time) float64 { return float64(t.UnixNano()) / float64(time.Second) }

// randomHex is n random bytes as 2n hex characters.
func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails

	return hex.EncodeToString(b)
}
