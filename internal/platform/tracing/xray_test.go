package tracing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	wantHeaderLine = `{"format":"json","version":1}`
	forgedHeader   = "Root=1-5759e988-bd862e3fe1be46a994272793;Parent=53995c3f42cd8ad8;Sampled=1"
	forgedRoot     = "1-5759e988-bd862e3fe1be46a994272793"
)

type doc struct {
	Name        string            `json:"name"`
	ID          string            `json:"id"`
	TraceID     string            `json:"trace_id"`
	ParentID    string            `json:"parent_id"`
	Type        string            `json:"type"`
	StartTime   float64           `json:"start_time"`
	EndTime     float64           `json:"end_time"`
	Fault       bool              `json:"fault"`
	Annotations map[string]string `json:"annotations"`
}

// budgetStub grants `left` roots and counts every ask. A negative left grants every ask.
type budgetStub struct {
	left  atomic.Int64
	calls atomic.Int64
}

func (b *budgetStub) Grant(context.Context) bool {
	b.calls.Add(1)

	if b.left.Load() < 0 {
		return true
	}

	return b.left.Add(-1) >= 0
}

func grants(n int64) *budgetStub {
	b := &budgetStub{}
	b.left.Store(n)

	return b
}

// daemon is a local UDP listener standing in for the X-Ray daemon: every datagram it gets is kept raw.
func daemon(t *testing.T) (addr string, next func() []byte) {
	t.Helper()

	pc, err := (&net.ListenConfig{}).ListenPacket(context.Background(), "udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = pc.Close() })

	return pc.LocalAddr().String(), func() []byte {
		buf := make([]byte, 65536)

		_ = pc.SetReadDeadline(time.Now().Add(2 * time.Second))

		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			t.Fatalf("no datagram from the exporter: %v", err)
		}

		return buf[:n]
	}
}

func parse(t *testing.T, datagram []byte) doc {
	t.Helper()

	head, body, ok := bytes.Cut(datagram, []byte("\n"))
	if !ok || string(head) != wantHeaderLine {
		t.Fatalf("datagram does not start with the protocol header line: %q", datagram)
	}

	var d doc
	if err := json.Unmarshal(body, &d); err != nil {
		t.Fatalf("document is not JSON: %v: %q", err, body)
	}

	return d
}

func xrayAt(t *testing.T, addr string, b Budget) *XRay {
	t.Helper()

	x, err := NewXRay(addr, b)
	if err != nil {
		t.Fatal(err)
	}

	return x
}

// newXRay is an exporter whose budget grants every root.
func newXRay(t *testing.T) (*XRay, func() []byte) {
	t.Helper()

	addr, next := daemon(t)

	return xrayAt(t, addr, grants(-1)), next
}

// onlyControlArrives ends a granted control span on the same daemon and checks it is the first datagram: whatever the
// test did before sent nothing.
func onlyControlArrives(t *testing.T, addr string, next func() []byte) {
	t.Helper()

	_, control := xrayAt(t, addr, grants(-1)).StartRoot(context.Background(), "control")
	control.End(nil)

	if d := parse(t, next()); d.Name != "control" {
		t.Errorf("first datagram is %q, want only the control span: something else was sent", d.Name)
	}
}

func TestXRay_RootSegment(t *testing.T) {
	x, next := newXRay(t)

	_, span := x.StartRoot(context.Background(), "http", Attr{Key: KeyMethod, Value: "GET"})
	span.End(nil)

	d := parse(t, next())

	if d.Name != "http" || d.Annotations["method"] != "GET" {
		t.Errorf("doc = %+v", d)
	}

	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(d.ID) ||
		!regexp.MustCompile(`^1-[0-9a-f]{8}-[0-9a-f]{24}$`).MatchString(d.TraceID) {
		t.Errorf("ids: id=%q trace_id=%q", d.ID, d.TraceID)
	}

	if d.ParentID != "" || d.Type != "" {
		t.Errorf("a root segment has no parent and no type: %+v", d)
	}

	if d.StartTime <= 0 || d.EndTime < d.StartTime {
		t.Errorf("times: start=%v end=%v", d.StartTime, d.EndTime)
	}
}

func TestXRay_ChildLinksToItsParent(t *testing.T) {
	x, next := newXRay(t)

	ctx, root := x.StartRoot(context.Background(), "http")
	ctx, child := x.Start(ctx, "tool", Attr{Key: KeyTool, Value: "list_new_jobs"})
	_, grand := x.Start(ctx, "db", Attr{Key: KeyQuery, Value: "ListJobs"})

	grand.End(nil) // each span is sent when it ends, so the order here is the datagram order
	child.End(nil)
	root.End(nil)

	g, c, r := parse(t, next()), parse(t, next()), parse(t, next())

	if g.TraceID != r.TraceID || c.TraceID != r.TraceID {
		t.Errorf("one trace expected: %q %q %q", g.TraceID, c.TraceID, r.TraceID)
	}

	if c.ParentID != r.ID || g.ParentID != c.ID {
		t.Errorf("parent links: tool.parent=%q (http %q), db.parent=%q (tool %q)", c.ParentID, r.ID, g.ParentID, c.ID)
	}

	if c.Type != "subsegment" || g.Type != "subsegment" || r.Type != "" {
		t.Errorf("types: %q %q %q", c.Type, g.Type, r.Type)
	}
}

// Falsifier (a): Start never opens a trace; only a span in ctx makes a parent.
func TestXRay_StartWithoutAParentSendsNothing(t *testing.T) {
	addr, next := daemon(t)
	b := grants(-1)
	x := xrayAt(t, addr, b)

	ctx, span := x.Start(context.Background(), "db", Attr{Key: KeyQuery, Value: "ListJobs"})
	_, child := x.Start(ctx, "db")
	child.End(nil)
	span.End(nil)

	onlyControlArrives(t, addr, next)

	if b.calls.Load() != 0 {
		t.Errorf("Start asked the budget %d times, want 0", b.calls.Load())
	}
}

// A root already in ctx is the parent: StartRoot is never a second root (I1).
func TestXRay_StartRootUnderASpanIsItsChild(t *testing.T) {
	x, next := newXRay(t)

	ctx, root := x.StartRoot(context.Background(), "http")
	_, tool := x.StartRoot(ctx, "tool")
	tool.End(nil)
	root.End(nil)

	tl, r := parse(t, next()), parse(t, next())
	if tl.ParentID != r.ID || tl.TraceID != r.TraceID {
		t.Errorf("tool = %+v, want a child of the http root %+v", tl, r)
	}
}

// Falsifier (b), part one: a root never takes its trace id, or a parent, from an incoming header or the Lambda
// context; at the cap no datagram is sent at all.
func TestMiddleware_IgnoresAForgedTraceHeaderAndStopsAtTheCap(t *testing.T) {
	addr, next := daemon(t)
	x := xrayAt(t, addr, grants(1))
	h := Middleware(x, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))

	serve := func() {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		req.Header.Set("X-Amzn-Trace-Id", forgedHeader)
		// aws-lambda-go keeps the invocation's header under this plain string key.
		req = req.WithContext(forgedLambdaContext(req.Context()))
		h.ServeHTTP(httptest.NewRecorder(), req)
	}

	serve() // granted
	serve() // at the cap

	d := parse(t, next())
	if d.TraceID == forgedRoot || d.ParentID != "" || d.Type != "" ||
		strings.Contains(string(mustJSON(t, d)), "5759e988") {
		t.Errorf("a forged header leaked into the document: %+v", d)
	}

	onlyControlArrives(t, addr, next) // the second request, at the cap, sent nothing
}

// A liveness probe and a CORS preflight are never traced: the budget is not asked and no root is opened.
func TestMiddleware_SkipsHealthzAndOptions(t *testing.T) {
	addr, next := daemon(t)
	b := grants(-1)
	x := xrayAt(t, addr, b)
	served := 0
	h := Middleware(x, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served++ }))

	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/healthz"}, {http.MethodOptions, "/v1/jobs"}, {http.MethodOptions, "/healthz"},
	} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), c.method, c.path, nil))
	}

	if served != 3 {
		t.Errorf("handler served %d requests, want 3", served)
	}

	if got := b.calls.Load(); got != 0 {
		t.Errorf("budget asked %d times, want 0", got)
	}

	onlyControlArrives(t, addr, next)
}

// forgedLambdaContext carries the header under aws-lambda-go's own plain string key.
func forgedLambdaContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, "x-amzn-trace-id", forgedHeader) //nolint:staticcheck // the runtime's own key
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()

	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}

	return b
}

// A refused root opens nothing, and so neither do its would-be children.
func TestXRay_RefusedRootSendsNothingBelowIt(t *testing.T) {
	addr, next := daemon(t)
	x := xrayAt(t, addr, grants(0))

	ctx, root := x.StartRoot(context.Background(), "http")
	_, child := x.Start(ctx, "db")
	child.End(nil)
	root.End(nil)

	onlyControlArrives(t, addr, next)

	// A nil budget grants none either.
	_, none := xrayAt(t, addr, nil).StartRoot(context.Background(), "http")
	none.End(nil)

	onlyControlArrives(t, addr, next)
}

// Falsifier (g): a value outside the fixed pattern never leaves the process.
func TestXRay_DropsValuesOutsideThePattern(t *testing.T) {
	x, next := newXRay(t)

	bad := map[Key]string{
		KeyRoute:   "GET /v1/jobs/alice@example.com",
		KeyTool:    "list\nnew",
		KeySource:  strings.Repeat("a", 200),
		KeyQuery:   "SELECT * FROM users",
		KeyOutcome: "ok\r\n",
		KeyStatus:  "",
	}

	_, span := x.StartRoot(context.Background(), "http", Attr{Key: KeyMethod, Value: "FOO"})

	for k, v := range bad {
		span.SetAttr(Attr{Key: k, Value: v})
	}

	span.End(nil)

	raw := next()

	for _, secret := range []string{"alice", "@", "\\n", "\\r", "SELECT", strings.Repeat("a", 129), "FOO"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Errorf("datagram carries %q: %s", secret, raw)
		}
	}

	if d := parse(t, raw); len(d.Annotations) != 0 {
		t.Errorf("annotations = %v, want none", d.Annotations)
	}
}

// The values the code really sets still pass the pattern.
func TestXRay_KeepsTheValuesTheCodeSets(t *testing.T) {
	x, next := newXRay(t)

	want := map[Key]string{
		KeyMethod: "DELETE", KeyRoute: "GET /v1/jobs/{id}", KeyStatus: "404", KeyTool: "list_new_jobs",
		KeySource: "greenhouse", KeyOutcome: "tool_error", KeyQuery: "GetUserByID",
	}

	_, span := x.StartRoot(context.Background(), "http")

	for k, v := range want {
		span.SetAttr(Attr{Key: k, Value: v})
	}

	span.End(nil)

	got := parse(t, next()).Annotations
	for k, v := range want {
		if got[string(k)] != v {
			t.Errorf("annotation %s = %q, want %q", k, got[string(k)], v)
		}
	}
}

// FR-004: only allowlisted keys leave the process, whatever the caller passes.
func TestXRay_DropsKeysOutsideTheAllowlist(t *testing.T) {
	x, next := newXRay(t)

	_, span := x.StartRoot(context.Background(), "http",
		Attr{Key: Key("body"), Value: "BODYMARK456"}, Attr{Key: KeyRoute, Value: "GET /v1/jobs"})
	span.SetAttr(Attr{Key: Key("query_string"), Value: "QSMARK123"}, Attr{Key: KeyStatus, Value: "200"})
	span.End(nil)

	raw := next()
	d := parse(t, raw)

	for _, secret := range []string{"BODYMARK456", "QSMARK123", "body", "query_string"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Errorf("datagram carries %q: %s", secret, raw)
		}
	}

	if d.Annotations["route"] != "GET /v1/jobs" || d.Annotations["status"] != "200" || len(d.Annotations) != 2 {
		t.Errorf("annotations = %v, want only route and status", d.Annotations)
	}
}

// The error's text can quote a reply or a DB value: only the fact of the error is recorded.
func TestXRay_ErrorIsAFlagNeverItsText(t *testing.T) {
	x, next := newXRay(t)

	_, span := x.StartRoot(context.Background(), "db")
	span.End(errors.New("duplicate key value: SECRETERR"))

	raw := next()
	d := parse(t, raw)

	if !d.Fault || d.Annotations["outcome"] != "error" || bytes.Contains(raw, []byte("SECRETERR")) {
		t.Errorf("doc = %+v raw=%s", d, raw)
	}
}

func TestXRay_ErrorKeepsAnOutcomeTheCallerSet(t *testing.T) {
	x, next := newXRay(t)

	_, span := x.StartRoot(context.Background(), "ingest task", Attr{Key: KeyOutcome, Value: "failed"})
	span.End(errors.New("x"))

	if d := parse(t, next()); !d.Fault || d.Annotations["outcome"] != "failed" {
		t.Errorf("doc = %+v, want fault with outcome failed", d)
	}
}

// NFR-002: an unreachable daemon never fails or blocks the request.
func TestXRay_UnreachableDaemonIsHarmless(t *testing.T) {
	pc, err := (&net.ListenConfig{}).ListenPacket(context.Background(), "udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	addr := pc.LocalAddr().String()
	_ = pc.Close() // nothing listens there now

	x := xrayAt(t, addr, grants(-1))

	done := make(chan struct{})

	go func() {
		defer close(done)

		for range 5 {
			_, span := x.Start(context.Background(), "http")
			span.End(nil)
		}
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ending spans blocked")
	}
}
