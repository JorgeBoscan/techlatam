package config

import (
	"testing"
	"time"
)

// The public coverage figures keep the same defaults as the countries ones and refuse values that make no sense.
func TestLoad_CoverageFiguresDefaultsAndLimits(t *testing.T) {
	m := validEnv()
	cfg, err := load(getenvFrom(m), alwaysExists)
	if err != nil || cfg.CoverageMemory != 300*time.Second || cfg.CoverageCacheSeconds != 21600 {
		t.Fatalf("unset: %v, %v, %v; want 300s and 21600", cfg.CoverageMemory, cfg.CoverageCacheSeconds, err)
	}

	m[keyCoverageMemorySeconds], m[keyCoverageCacheSeconds] = "60", "3600"
	cfg, err = load(getenvFrom(m), alwaysExists)
	if err != nil || cfg.CoverageMemory != time.Minute || cfg.CoverageCacheSeconds != 3600 {
		t.Fatalf("set: %v, %v, %v", cfg.CoverageMemory, cfg.CoverageCacheSeconds, err)
	}

	for _, key := range []string{keyCoverageMemorySeconds, keyCoverageCacheSeconds} {
		for _, bad := range []string{"0", "-1", "abc"} {
			m[key] = bad
			if _, err := load(getenvFrom(m), alwaysExists); err == nil {
				t.Errorf("%s=%q: want an error", key, bad)
			}
		}
		m[key] = "60"
	}
}
