package source

import (
	"testing"
	"testing/fstest"
)

// A site's optional concurrency sizes its hosts' gates below the run-wide
// per-host cap, so one slow site doesn't slow the rest. Above the cap, the
// cap still holds.
func TestLimitsFrom_SiteConcurrency(t *testing.T) {
	gateSize := func(conc string) (int, int) {
		t.Helper()
		set, err := sampleSet(t, func(m fstest.MapFS) {
			if conc != "" {
				replace(t, m, greenhousePath, "host: boards-api.greenhouse.io",
					"host: boards-api.greenhouse.io\nconcurrency: "+conc)
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		l, err := LimitsFrom(set)
		if err != nil {
			t.Fatal(err)
		}
		gates := buildHostGates(l)
		size := cap(gates["boards-api.greenhouse.io"])
		if adapter := NewClient(l).HostConcurrency("greenhouse"); adapter != size {
			t.Errorf("HostConcurrency = %d, gate %d: want the same", adapter, size)
		}
		return size, l.Run.PerHostConcurrency
	}
	if got, run := gateSize(""); got != run {
		t.Errorf("no concurrency: gate %d, want the run's %d", got, run)
	}
	if got, _ := gateSize("1"); got != 1 {
		t.Errorf("concurrency 1: gate %d, want 1", got)
	}
	if got, run := gateSize("99"); got != run {
		t.Errorf("concurrency 99: gate %d, want the run's cap %d", got, run)
	}
	if _, err := sampleSet(t, func(m fstest.MapFS) {
		replace(
			t,
			m,
			greenhousePath,
			"host: boards-api.greenhouse.io",
			"host: boards-api.greenhouse.io\nconcurrency: 0",
		)
	}); err == nil {
		t.Error("concurrency 0 loaded, want a schema error")
	}
}
