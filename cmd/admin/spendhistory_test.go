package main

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// seedSpend stores: December with AWS to the 21st and AI to the 21st; November whose AWS stops a day before its AI;
// October with an AI row only. An ops row and an earlier December day must not show.
func seedSpend(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `INSERT INTO metrics_daily (date, metric, value) VALUES
		('2026-12-20', 'spend:aws_mtd_usd', 3.00), ('2026-12-21', 'spend:aws_mtd_usd', 3.41),
		('2026-12-20', 'spend:ai_mtd_usd', 0.20), ('2026-12-21', 'spend:ai_mtd_usd', 0.27),
		('2026-11-28', 'spend:aws_mtd_usd', 2.50), ('2026-11-29', 'spend:aws_mtd_usd', 2.95),
		('2026-11-30', 'spend:ai_mtd_usd', 0.31),
		('2026-10-31', 'spend:ai_mtd_usd', 0.10),
		('2026-12-22', 'ops:waitlist', 9)`)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
}

func TestSpendHistory_PrintsEachMonthsLastSnapshotOfEachSource(t *testing.T) {
	pool := freshDatabase(t)
	seedSpend(t, pool)
	out, errOut := capture(t)

	if code := run(context.Background(), []string{"spend-history"}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	want := strings.Join([]string{
		"month    aws_usd (to day)  ai_usd (to day)",
		"2026-12  3.41 (12-21)      0.27 (12-21)",
		"2026-11  2.95 (11-29)      0.31 (11-30)",
		"2026-10  —                 0.10 (10-31)",
		"AWS: AWS Budgets actual spend, recorded daily; a closed month's figure runs to its second-to-last day.",
		"Neon: see infra/COSTS.md",
		"",
	}, "\n")
	if out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out, want)
	}
	if strings.Contains(out.String(), "0.00") {
		t.Errorf("a missing value printed as 0.00:\n%s", out)
	}
}

func TestSpendHistory_MonthsLimitsToTheNewest(t *testing.T) {
	pool := freshDatabase(t)
	seedSpend(t, pool)
	out, _ := capture(t)

	if code := run(context.Background(), []string{"spend-history", "-months", "1"}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(out.String(), "2026-12") || strings.Contains(out.String(), "2026-11") ||
		!strings.Contains(out.String(), "Neon: see infra/COSTS.md") {
		t.Errorf("-months 1 output:\n%s", out)
	}
}

func TestSpendHistory_NoRows(t *testing.T) {
	freshDatabase(t)
	out, _ := capture(t)

	if code := run(
		context.Background(),
		[]string{"spend-history"},
	); code != 0 ||
		out.String() != "no spend snapshots yet\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
}

func TestSpendHistory_BadMonthsIsAUsageError(t *testing.T) {
	for _, args := range [][]string{{"-months", "0"}, {"-months", "121"}, {"-months", "x"}, {"extra"}} {
		_, errOut := capture(t)
		if code := run(context.Background(), append([]string{"spend-history"}, args...)); code != exitUsageError {
			t.Errorf("%v: exit %d, want %d; stderr %q", args, code, exitUsageError, errOut)
		}
	}
}
