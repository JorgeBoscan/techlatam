package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// tailorJobID is a job id sent in a tailoring request's path; no span may carry it.
const tailorJobID = "0a0b0c0d-1111-4222-8333-444455556666"

// xrayDaemon is a UDP listener standing in for the X-Ray daemon: it keeps every byte the API sends it.
type xrayDaemon struct {
	mu   sync.Mutex
	data []string
}

func startXRayDaemon(t *testing.T) (*xrayDaemon, string) {
	t.Helper()

	pc, err := (&net.ListenConfig{}).ListenPacket(context.Background(), "udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = pc.Close() })

	d := &xrayDaemon{}

	go func() {
		buf := make([]byte, 65536)

		for {
			n, _, rerr := pc.ReadFrom(buf)
			if rerr != nil {
				return
			}

			d.mu.Lock()
			d.data = append(d.data, string(buf[:n]))
			d.mu.Unlock()
		}
	}()

	return d, pc.LocalAddr().String()
}

func (d *xrayDaemon) all() []string {
	d.mu.Lock()
	defer d.mu.Unlock()

	return append([]string(nil), d.data...)
}

// waitFor waits up to five seconds for a datagram holding every part of want.
func (d *xrayDaemon) waitFor(t *testing.T, want ...string) {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		for _, doc := range d.all() {
			ok := true

			for _, w := range want {
				ok = ok && strings.Contains(doc, w)
			}

			if ok {
				return
			}
		}
	}

	t.Fatalf("no datagram holding %q within 5s; got %q", want, d.all())
}

func post(t *testing.T, url, contentType, body string) int {
	t.Helper()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer HEADERMARK789")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	_ = resp.Body.Close()

	return resp.StatusCode
}

// FR-004, SC-003: the real run() with tracing on. A body and a query string sent to the CV and AI routes (and a
// credential header) appear in no byte that reaches the daemon, while the request itself is traced (the positive
// control: without it the absence below would prove nothing).
func TestTracing_CVAndAIRoutesLeakNothingToTheDaemon(t *testing.T) {
	dsn := migratedTestDB(t) // a root asks the monthly budget in the database, so the database must answer
	daemon, addr := startXRayDaemon(t)
	port, _, _, stop := startAPIWith(t, map[string]string{
		"DATABASE_URL_PARAMETER": paramName, "TRACING_ENABLED": "true", "AWS_XRAY_DAEMON_ADDRESS": addr,
	}, fakeParameter(paramName, dsn, nil))

	resp := waitForHealth(t, port)
	_ = resp.Body.Close()

	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	upload := "--BNDMARK\r\nContent-Disposition: form-data; name=\"file\"; filename=\"BODYMARK456.pdf\"\r\n\r\n" +
		"BODYMARK456\r\n--BNDMARK--\r\n"
	cv := post(t, base+"/v1/ai-run/cv?marker=QSMARK123", "multipart/form-data; boundary=BNDMARK", upload)
	run := post(t, base+"/v1/ai-run?marker=QSMARK123", "application/json", `{"note":"BODYMARK456"}`)
	// F22: the tailoring routes. The job id in the path is the person's own choice of job: it stays out of the spans
	// too (the span names the route pattern, never the path).
	tailor := post(t, base+"/v1/tailor/"+tailorJobID+"?marker=QSMARK123", "application/json", `{"note":"BODYMARK456"}`)
	consent := post(t, base+"/v1/tailor/consent?marker=QSMARK123", "application/json", `{"note":"BODYMARK456"}`)

	t.Logf(
		"POST /v1/ai-run/cv answered %d, POST /v1/ai-run %d, POST /v1/tailor/{job_id} %d, POST /v1/tailor/consent %d",
		cv,
		run,
		tailor,
		consent,
	)

	// Positive control: both requests are traced, with the matched route and the status.
	daemon.waitFor(t, `"method":"POST"`, `"route":"POST /v1/ai-run/cv"`, `"status":"`)
	daemon.waitFor(t, `"method":"POST"`, `"route":"POST /v1/ai-run"`, `"status":"`)
	daemon.waitFor(t, `"method":"POST"`, `"route":"POST /v1/tailor/{job_id}"`, `"status":"`)
	daemon.waitFor(t, `"method":"POST"`, `"route":"POST /v1/tailor/consent"`, `"status":"`)

	if err := stop(); err != nil {
		t.Fatalf("run() = %v after a clean stop", err)
	}

	for _, doc := range daemon.all() {
		for _, secret := range []string{
			"QSMARK123", "BODYMARK456", "HEADERMARK789", "BNDMARK", "marker=", "multipart", "Bearer",
			"ai-run/cv?", "127.0.0.1:" + fmt.Sprint(port), tailorJobID, "tailor/consent?",
		} {
			if strings.Contains(doc, secret) {
				t.Errorf("a span sent to the daemon carries %q: %s", secret, doc)
			}
		}

		assertNoMarker(t, "a span sent to the daemon", doc)
	}
}

// Tracing off (the default): nothing is sent, even with a daemon address set.
func TestTracing_OffSendsNothing(t *testing.T) {
	daemon, addr := startXRayDaemon(t)
	port, _, _, stop := startAPIWith(t, map[string]string{
		"DATABASE_URL_PARAMETER": paramName, "AWS_XRAY_DAEMON_ADDRESS": addr,
	}, fakeParameter(paramName, closedAddress(t, ""), nil))

	resp := waitForHealth(t, port)
	_ = resp.Body.Close()

	post(t, fmt.Sprintf("http://127.0.0.1:%d/v1/ai-run/cv?marker=QSMARK123", port), "application/json", "{}")

	if err := stop(); err != nil {
		t.Fatalf("run() = %v after a clean stop", err)
	}

	time.Sleep(200 * time.Millisecond) // a send, if any, is made while the request ends

	if got := daemon.all(); len(got) != 0 {
		t.Errorf("tracing is off but %d datagrams were sent: %q", len(got), got)
	}
}

// v1-65: tracing on but the monthly cap is 0, or the budget's database cannot be reached: no trace is opened and
// nothing is sent (fail closed), and the request is served all the same.
func TestTracing_NoGrantSendsNothing(t *testing.T) {
	for name, tc := range map[string]struct{ dsn, cap string }{
		"cap zero":          {migratedTestDB(t), "0"},
		"budget unreadable": {closedAddress(t, ""), "40000"},
	} {
		t.Run(name, func(t *testing.T) {
			daemon, addr := startXRayDaemon(t)
			port, _, _, stop := startAPIWith(t, map[string]string{
				"DATABASE_URL_PARAMETER": paramName, "TRACING_ENABLED": "true", "AWS_XRAY_DAEMON_ADDRESS": addr,
				"TRACE_MONTHLY_CAP": tc.cap,
			}, fakeParameter(paramName, tc.dsn, nil))

			resp := waitForHealth(t, port)
			_ = resp.Body.Close()

			post(t, fmt.Sprintf("http://127.0.0.1:%d/v1/ai-run/cv", port), "application/json", "{}")

			if err := stop(); err != nil {
				t.Fatalf("run() = %v after a clean stop", err)
			}

			time.Sleep(200 * time.Millisecond)

			if got := daemon.all(); len(got) != 0 {
				t.Errorf("no grant but %d datagrams were sent: %q", len(got), got)
			}
		})
	}
}
