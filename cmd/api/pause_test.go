package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

type stubSettings struct{ paused bool }

func (s stubSettings) Paused(context.Context) bool { return s.paused }
func (stubSettings) ActiveGlobal(context.Context) (settings.Global, error) {
	return settings.Global{}, errors.New("not used")
}

func pausePool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), migratedTestDB(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	return pool
}

func openTrip(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	if _, err := pool.Exec(context.Background(),
		`INSERT INTO cost_ceiling_trips (month, spend_usd, ceiling_usd) VALUES (date_trunc('month', now()), 11, 10)`,
	); err != nil {
		t.Fatal(err)
	}
}

// FR-002 (FULL, cost): the service is paused when either cause is on, and only the trip being on counts (the manual
// flag off). This is the one function the kill switch, the overview and the AI guards read.
func TestNewPause_PausedWhenEitherCauseIsOn(t *testing.T) {
	pool := pausePool(t)
	cfg := &config.Config{CostCeilingUSD: 10}
	logs := &syncBuffer{}
	ctx := context.Background()

	for _, tc := range []struct {
		name   string
		manual bool
		trip   bool
		want   bool
	}{
		{"neither", false, false, false},
		{"manual only", true, false, true},
		{"trip only", false, true, true},
		{"both", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := pool.Exec(ctx, "TRUNCATE cost_ceiling_trips"); err != nil {
				t.Fatal(err)
			}

			if tc.trip {
				openTrip(t, pool)
			}

			pw, err := newPauseWiring(ctx, cfg, pool, stubSettings{paused: tc.manual}, newLogger(logs, "info"))
			if err != nil {
				t.Fatal(err)
			}

			if got := pw.Paused(ctx); got != tc.want {
				t.Errorf("Paused = %v, want %v", got, tc.want)
			}

			if pw.Manual(ctx) != tc.manual {
				t.Errorf("Manual = %v, want %v", pw.Manual(ctx), tc.manual)
			}
		})
	}
}

// With no AWS budget configured the automatic check never runs (the AI ledger alone is not the month's spend), and
// start-up says so once; an open trip is still honoured.
func TestNewPause_NoBudgetLogsOnceAndStillHonoursATrip(t *testing.T) {
	pool := pausePool(t)
	logs := &syncBuffer{}
	ctx := context.Background()

	pw, err := newPauseWiring(ctx, &config.Config{CostCeilingUSD: 10}, pool, stubSettings{}, newLogger(logs, "info"))
	if err != nil {
		t.Fatal(err)
	}

	// The AI ledger alone is far over the ceiling, and still no check runs: it is not the month's spend.
	for _, q := range []string{
		"TRUNCATE cost_ceiling_trips",
		"TRUNCATE users CASCADE",
		"INSERT INTO users (id, email) VALUES ('00000000-0000-0000-0000-00000000000a', 'a@example.test')",
		`INSERT INTO ai_usage (id, user_id, purpose, model, cost_usd)
		 VALUES (gen_random_uuid(), '00000000-0000-0000-0000-00000000000a', 'ai_rank', 'm', 50)`,
	} {
		if _, err = pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	if pw.Paused(ctx) {
		t.Fatal("paused on the AI ledger alone, with no AWS budget to complete the month's spend")
	}

	openTrip(t, pool)

	// Another instance (no cache yet) sees it.
	other, err := newPauseWiring(ctx, &config.Config{CostCeilingUSD: 10}, pool, stubSettings{},
		newLogger(&syncBuffer{}, "info"))
	if err != nil {
		t.Fatal(err)
	}

	if !other.Paused(ctx) {
		t.Fatal("an open trip was not honoured without a budget")
	}

	if n := strings.Count(logs.String(), "cost ceiling: no AWS budget configured; automatic pause off"); n != 1 {
		t.Errorf("start-up said so %d times, want once: %s", n, logs)
	}
}

// F12: the AI guards read this: with only the trip on, rank.Settings.Paused is true, so a guard refuses with `paused`;
// ActiveGlobal still comes from the settings.
func TestPausedSettings_RefusesOnTheTripAlone(t *testing.T) {
	ctx := context.Background()
	yes := func(context.Context) bool { return true }
	no := func(context.Context) bool { return false }

	for _, tc := range []struct {
		name   string
		manual bool
		trip   func(context.Context) bool
		want   bool
	}{
		{"neither", false, no, false},
		{"trip only", false, yes, true},
		{"manual only", true, no, true},
	} {
		got := pausedSettings{Settings: stubSettings{paused: tc.manual}, trip: tc.trip}.Paused(ctx)
		if got != tc.want {
			t.Errorf("%s: Paused = %v, want %v", tc.name, got, tc.want)
		}
	}

	if _, err := (pausedSettings{Settings: stubSettings{}, trip: no}).ActiveGlobal(ctx); err == nil ||
		err.Error() != "not used" {
		t.Errorf("ActiveGlobal did not reach the settings: %v", err)
	}
}
