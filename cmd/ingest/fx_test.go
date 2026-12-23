package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/ingest/pass"
)

// fxServer serves the reduced real ECB file (the date is moved to today, so the future-date check accepts it) and
// counts the requests; status other than 200 makes it fail instead.
func fxServer(t *testing.T, status int, hits *atomic.Int32) *httptest.Server {
	t.Helper()

	raw, err := os.ReadFile("../../internal/fx/testdata/eurofxref-daily.xml")
	if err != nil {
		t.Fatal(err)
	}

	body := strings.Replace(string(raw), "2026-12-22", time.Now().UTC().Format(time.DateOnly), 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(status)

		if status == http.StatusOK {
			_, _ = io.WriteString(w, body)
		}
	}))
	t.Cleanup(srv.Close)

	return srv
}

// setFXURL makes the next runs read url as FX_SOURCE_URL. Config refuses a plain-http address, which is all an
// httptest server has, so the value is set after the config is loaded; the https rule is tested in internal/config.
func setFXURL(t *testing.T, url string) {
	t.Helper()

	previous := loadConfig
	loadConfig = func() (*config.Config, error) {
		cfg, err := previous()
		if err == nil {
			cfg.FXSourceURL = url
		}

		return cfg, err
	}

	t.Cleanup(func() { loadConfig = previous })
}

func (p *pauseRun) fxRows(t *testing.T) int {
	t.Helper()

	var n int
	if err := p.pool.QueryRow(context.Background(), "SELECT count(*) FROM fx_rates").Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func TestRun_ScheduledRunStoresTheRatesBeforeTheSources(t *testing.T) {
	var hits atomic.Int32

	srv := fxServer(t, http.StatusOK, &hits)
	p := newPauseRun(t)
	setFXURL(t, srv.URL)

	var hitsAtPass int32

	passRun = func(context.Context, *pgxpool.Pool, io.Writer, pass.Options) error {
		hitsAtPass = hits.Load()
		p.passes++

		return nil
	}

	p.run(t)

	if hitsAtPass != 1 || p.passes != 1 || p.fxRows(t) != 6 {
		t.Errorf(
			"requests before the pass = %d, passes = %d, rows = %d; want 1, 1, 6",
			hitsAtPass,
			p.passes,
			p.fxRows(t),
		)
	}
}

func TestRun_AnAdminRerunMakesNoRateRequest(t *testing.T) {
	var hits atomic.Int32

	srv := fxServer(t, http.StatusOK, &hits)
	p := newPauseRun(t)
	setFXURL(t, srv.URL)

	for _, opts := range []pass.Options{{Only: "lever"}, {Only: "lever", Board: "acme"}, {Board: "acme"}} {
		if err := run(context.Background(), noParameter, opts); err != nil {
			t.Fatalf("run = %v", err)
		}
	}

	if hits.Load() != 0 || p.passes != 3 || p.fxRows(t) != 0 {
		t.Errorf("requests = %d, passes = %d, rows = %d; want 0, 3, 0", hits.Load(), p.passes, p.fxRows(t))
	}
}

func TestRun_APausedRunMakesNoRateRequest(t *testing.T) {
	var hits atomic.Int32

	srv := fxServer(t, http.StatusOK, &hits)
	p := newPauseRun(t)
	setFXURL(t, srv.URL)
	p.openTrip(t)
	p.run(t)

	if hits.Load() != 0 {
		t.Errorf("a paused run made %d rate request(s)", hits.Load())
	}
}

func TestRun_AFailingRateFetchChangesNothingElse(t *testing.T) {
	var hits atomic.Int32

	srv := fxServer(t, http.StatusInternalServerError, &hits)
	p := newPauseRun(t)
	setFXURL(t, srv.URL)

	p.run(t) // run fails the test on any error: the outcome is the pass's alone

	if hits.Load() != 1 || p.passes != 1 || p.fxRows(t) != 0 {
		t.Errorf("requests = %d, passes = %d, rows = %d; want 1, 1, 0", hits.Load(), p.passes, p.fxRows(t))
	}

	if !strings.Contains(p.logs.String(), `"level":"WARN"`) || strings.Contains(p.logs.String(), srv.URL) {
		t.Errorf("want one WARN line without the address: %s", p.logs)
	}

	// The pass's own error is still the run's error.
	wantErr := errors.New("pass failed")
	passRun = func(context.Context, *pgxpool.Pool, io.Writer, pass.Options) error { return wantErr }

	if err := run(context.Background(), noParameter, pass.Options{}); !errors.Is(err, wantErr) {
		t.Errorf("run = %v, want the pass's error", err)
	}
}

func TestRun_NoRateAddressSkipsTheStep(t *testing.T) {
	p := newPauseRun(t)
	p.run(t)

	if p.passes != 1 || !strings.Contains(p.logs.String(), "exchange rates are not refreshed") {
		t.Errorf("passes = %d, log: %s", p.passes, p.logs)
	}
}

func TestRun_TheRateStepHasItsOwnTenSecondLimit(t *testing.T) {
	p := newPauseRun(t)
	setFXURL(t, "https://rates.example.test/daily.xml")

	var left time.Duration

	previous := fxRefresh
	fxRefresh = func(ctx context.Context, _ string, _ *pgxpool.Pool, _ time.Time) error {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Error("the rate step has no deadline")
		}

		left = time.Until(deadline)

		return nil
	}

	t.Cleanup(func() { fxRefresh = previous })

	p.run(t)

	if left <= 0 || left > 10*time.Second {
		t.Errorf("time left for the rate step = %v, want up to 10s", left)
	}
}

func TestRun_APlainHTTPRateAddressIsAStartupError(t *testing.T) {
	var hits atomic.Int32

	srv := fxServer(t, http.StatusOK, &hits)
	p := newPauseRun(t)
	t.Setenv("FX_SOURCE_URL", srv.URL) // http://127.0.0.1:port

	err := run(context.Background(), noParameter, pass.Options{})

	var startErr *pass.StartupError
	named := err != nil && strings.Contains(err.Error(), "FX_SOURCE_URL")
	if !errors.As(err, &startErr) || !named || hits.Load() != 0 || p.passes != 0 {
		t.Errorf("run = %v, requests = %d, passes = %d; want a start-up error naming FX_SOURCE_URL and nothing run",
			err, hits.Load(), p.passes)
	}
}
