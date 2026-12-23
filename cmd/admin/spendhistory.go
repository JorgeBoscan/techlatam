package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	defaultSpendMonths = 12
	maxSpendMonths     = 120
	missingFigure      = "—" // a month with no row for a source is never shown as 0.00
)

func init() { commands["spend-history"] = spendHistory } // a command is one registration and its own file

// spendHistory is `admin spend-history [-months N]`: for each of the newest N months with a spend snapshot, the last
// stored AWS and AI month-to-date figure and the day it is dated (v1-55). Read-only, writes no audit row.
func spendHistory(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("spend-history", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	months := fs.Int("months", defaultSpendMonths, "how many months, newest first (1 to 120)")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *months < 1 || *months > maxSpendMonths {
		say(stderr, "usage: admin spend-history [-months N] (N from 1 to %d)", maxSpendMonths)
		return exitUsageError
	}
	_, pool, closePool, code := connect(ctx)
	if code != exitOK {
		return code
	}
	defer closePool()

	rows, err := store.New(pool).SpendHistory(ctx, int32(*months))
	if err != nil {
		say(stderr, "admin: spend-history: %v", err)
		return exitFailed
	}
	if len(rows) == 0 {
		say(stdout, "no spend snapshots yet")
		return exitOK
	}
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "month\taws_usd (to day)\tai_usd (to day)")
	for _, r := range rows {
		_, _ = fmt.Fprintf(
			tw,
			"%s\t%s\t%s\n",
			r.Month.Time.Format("2006-01"),
			figure(r.AwsUsd, r.AwsDay),
			figure(r.AiUsd, r.AiDay),
		)
	}
	if err = tw.Flush(); err != nil {
		say(stderr, "admin: spend-history: %v", err)
		return exitFailed
	}
	say(
		stdout,
		"AWS: AWS Budgets actual spend, recorded daily; a closed month's figure runs to its second-to-last day.",
	)
	say(stdout, "Neon: see infra/COSTS.md")
	return exitOK
}

// figure is "3.41 (12-21)", or the missing mark when the source has no row that month.
func figure(v pgtype.Numeric, day pgtype.Date) string {
	f, err := v.Float64Value()
	if err != nil || !f.Valid || !day.Valid {
		return missingFigure
	}
	return fmt.Sprintf("%.2f (%s)", f.Float64, day.Time.Format("01-02"))
}
