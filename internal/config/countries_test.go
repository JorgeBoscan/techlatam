package config

import (
	"testing"
	"time"
)

// The public countries figures keep their defaults (5 minutes in memory, 6 h at the edge) and refuse values that make
// no sense.
func TestLoad_CountriesFiguresDefaultsAndLimits(t *testing.T) {
	m := validEnv()
	cfg, err := load(getenvFrom(m), alwaysExists)
	if err != nil || cfg.CountriesMemory != 300*time.Second || cfg.CountriesCacheSeconds != 21600 {
		t.Fatalf("unset: %v, %v, %v; want 300s and 21600", cfg.CountriesMemory, cfg.CountriesCacheSeconds, err)
	}

	m[keyCountriesMemorySeconds], m[keyCountriesCacheSeconds] = "60", "3600"
	cfg, err = load(getenvFrom(m), alwaysExists)
	if err != nil || cfg.CountriesMemory != time.Minute || cfg.CountriesCacheSeconds != 3600 {
		t.Fatalf("set: %v, %v, %v", cfg.CountriesMemory, cfg.CountriesCacheSeconds, err)
	}

	for _, key := range []string{keyCountriesMemorySeconds, keyCountriesCacheSeconds} {
		for _, bad := range []string{"0", "-1", "abc"} {
			m[key] = bad
			if _, err := load(getenvFrom(m), alwaysExists); err == nil {
				t.Errorf("%s=%q: want an error", key, bad)
			}
		}
		m[key] = "60"
	}
}
