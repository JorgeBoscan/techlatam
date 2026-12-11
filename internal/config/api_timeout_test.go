package config

import (
	"strings"
	"testing"
	"time"
)

// API_TIMEOUT_SECONDS is the api function's timeout (Terraform api_timeout): 29 s, that variable's default, when unset,
// and refused above 29 s, API Gateway's ~30 s ceiling, or under the 10 s the CV read needs.
func TestLoad_APITimeoutIsSecondsUnderTheGateway(t *testing.T) {
	m := validEnv()
	if cfg, err := load(getenvFrom(m), alwaysExists); err != nil || cfg.APITimeout != 29*time.Second {
		t.Fatalf("unset: load() = %v, %v; want 29s", cfg.APITimeout, err)
	}

	m[keyAPITimeoutSeconds] = "20"
	if cfg, err := load(getenvFrom(m), alwaysExists); err != nil || cfg.APITimeout != 20*time.Second {
		t.Fatalf("20: load() = %v, %v; want 20s", cfg.APITimeout, err)
	}

	for _, bad := range []string{"30", "9", "0", "abc"} {
		m[keyAPITimeoutSeconds] = bad
		if _, err := load(
			getenvFrom(m),
			alwaysExists,
		); err == nil ||
			!strings.Contains(err.Error(), keyAPITimeoutSeconds) {
			t.Errorf("%s=%q: load() = %v, want an error naming the key", keyAPITimeoutSeconds, bad, err)
		}
	}
}
