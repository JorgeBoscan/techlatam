package settings_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// Before any set is active a ranking request fails with words that say what to run; the failure is not kept, so
// once a set is activated the same source serves its scoring file, and then keeps it.
func TestScoring_ReadsTheActiveSetAndRetriesAfterAFailure(t *testing.T) {
	s, _ := storeFor(t)
	ctx := context.Background()
	src := settings.NewScoring(s)

	if _, err := src.Config(ctx); err == nil || !strings.Contains(err.Error(), "admin load-data") {
		t.Fatalf("Config() with no active set = %v, want an error naming admin load-data", err)
	}

	if _, err := s.Activate(ctx, sampleFS(t), "local:data-sample", "cli:maintainer", "settings.load"); err != nil {
		t.Fatalf("Activate: %v", err)
	}

	first, err := src.Config(ctx)
	if err != nil || first == nil {
		t.Fatalf("Config() after activation = %v, %v; want the sample scoring", first, err)
	}

	again, err := src.Config(ctx)
	if err != nil || again != first {
		t.Errorf("second Config() = %p, %v; want the same loaded config %p", again, err, first)
	}
}

// A refresh applies without a restart: within the check interval the loaded config is kept, after it a new active
// set is read and parsed.
func TestScoring_ANewActiveSetAppliesAfterTheCheckInterval(t *testing.T) {
	s, _ := storeFor(t)
	ctx := context.Background()
	now := time.Now()
	src := settings.NewScoring(s)
	src.SetClock(func() time.Time { return now })

	if _, err := s.Activate(ctx, sampleFS(t), "local:a", "cli:maintainer", "settings.load"); err != nil {
		t.Fatalf("Activate a: %v", err)
	}
	first, err := src.Config(ctx)
	if err != nil {
		t.Fatalf("Config(a) = %v", err)
	}

	setB := withMaxUsers(noMaxUsers(sampleFS(t)), 7)
	if _, err := s.Activate(ctx, setB, "local:b", "cli:maintainer", "settings.load"); err != nil {
		t.Fatalf("Activate b: %v", err)
	}
	if got, _ := src.Config(ctx); got != first {
		t.Error("Config() inside the check interval parsed again, want the cached config")
	}

	now = now.Add(settings.ActiveSetCheckInterval + time.Second)
	if got, err := src.Config(ctx); err != nil || got == first {
		t.Errorf("Config() after the interval = %p, %v; want a config parsed from the new set", got, err)
	}
}

// An active set stored before this scoring format (a weights file with only families, as dev holds until the full
// file is loaded) refuses ranking with an error naming the scoring data; it never panics or serves a stale config.
func TestScoring_AnOldFormatActiveSetRefusesRanking(t *testing.T) {
	s, pool := storeFor(t)
	ctx := context.Background()

	if _, err := s.Activate(ctx, sampleFS(t), "local:a", "cli:maintainer", "settings.load"); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	oldFormat := `{"families": {"software_engineering": {"skills": 100}}}`
	if _, err := pool.Exec(ctx, `UPDATE settings_sets SET files = jsonb_set(files, '{scoring/weights.yaml}', $1::jsonb)
		WHERE active`, oldFormat); err != nil {
		t.Fatal(err)
	}

	cfg, err := settings.NewScoring(s).Config(ctx)
	if err == nil || cfg != nil || !strings.Contains(err.Error(), "scoring data") {
		t.Fatalf("Config() on an old-format set = %v, %v; want nil and an error naming the scoring data", cfg, err)
	}
}
