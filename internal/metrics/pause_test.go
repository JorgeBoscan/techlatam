package metrics_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/ceiling"
	"github.com/JorgeBoscan/techlatam/internal/metrics"
)

// v1-39: the overview says why the service is paused, the manual flag and the open cost-ceiling trip apart.
func TestOverview_PauseCausesAreReportedApart(t *testing.T) {
	trip := &ceiling.Trip{TrippedAt: now.Add(-time.Hour), SpendUSD: 10.5, CeilingUSD: 10}
	yes := func(context.Context) bool { return true }
	no := func(context.Context) bool { return false }

	for _, tc := range []struct {
		name         string
		paused       func(context.Context) bool
		manual       func(context.Context) bool
		trip         *ceiling.Trip
		wantManual   bool
		wantCeiling  bool
		wantPausedOn bool
	}{
		{"neither", no, no, nil, false, false, false},
		{"manual only", yes, yes, nil, true, false, true},
		{"trip only", yes, no, trip, false, true, true},
		{"both", yes, yes, trip, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := build(t, fakeStore{}, func(c *metrics.Config) {
				c.Paused, c.Manual = tc.paused, tc.manual
				c.Trip = func(context.Context) (*ceiling.Trip, error) { return tc.trip, nil }
			})

			o, err := svc.Overview(context.Background(), admin)
			if err != nil {
				t.Fatal(err)
			}

			if o.Paused != tc.wantPausedOn || o.Pause.Manual != tc.wantManual ||
				(o.Pause.Ceiling != nil) != tc.wantCeiling {
				t.Fatalf("paused %v, pause %+v", o.Paused, o.Pause)
			}

			if tc.wantCeiling && (*o.Pause.Ceiling != *tc.trip) {
				t.Errorf("ceiling = %+v, want %+v", *o.Pause.Ceiling, *tc.trip)
			}
		})
	}
}

// A trip that cannot be read leaves the ceiling out of the overview with a warning, and never fails the view.
func TestOverview_ATripReadErrorIsAWarningNotAnError(t *testing.T) {
	svc, logs := build(t, fakeStore{}, func(c *metrics.Config) {
		c.Trip = func(context.Context) (*ceiling.Trip, error) { return nil, errors.New("postgres: secretuser") }
	})

	o, err := svc.Overview(context.Background(), admin)
	if err != nil || o.Pause.Ceiling != nil {
		t.Fatalf("Overview = %+v, %v", o.Pause, err)
	}

	if !strings.Contains(logs.String(), `"level":"WARN"`) || strings.Contains(logs.String(), "secretuser") {
		t.Errorf("want a warning with no database text: %s", logs)
	}
}
