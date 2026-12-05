package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// maxSkippedRows is the most rows one listing prints (FR-012).
	maxSkippedRows = 500
	// maxCellRunes cuts a printed value: job titles are third-party text.
	maxCellRunes = 60
)

type skippedFilter struct{ site, company, setting pgtype.Text }

func init() { commands["skipped"] = skipped } // a command is one registration and its own file

// connect opens the pool from DATABASE_URL. A non-zero code is the exit code
// after the message has been printed.
func connect(ctx context.Context) (pool *pgxpool.Pool, closePool func(), code int) {
	cfg, err := config.Load("DATABASE_URL")
	if err != nil {
		say(stderr, "admin: %v", err)
		return nil, nil, exitFailed
	}
	pool, closePool, err = db.New(ctx, cfg)
	if err != nil {
		say(stderr, "admin: %v", err)
		return nil, nil, exitFailed
	}
	return pool, closePool, exitOK
}

// skipped is `admin skipped [--site S] [--company C] [--reason R] [--counts]
// [--limit N]`: the skipped open jobs, or their count per setting, layer, job
// site and company (contracts/admin-refresh.md).
func skipped(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("skipped", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	site := fs.String("site", "", "only this job site")
	company := fs.String("company", "", "only this company (its board name or its name)")
	reason := fs.String("reason", "", "only this setting")
	counts := fs.Bool("counts", false, "count per setting, layer, job site and company")
	limit := fs.Int("limit", maxSkippedRows, "most rows printed (at most 500)")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *limit < 1 {
		say(stderr, "usage: admin skipped [--site S] [--company C] [--reason R] [--counts] [--limit N]")
		return exitUsageError
	}
	pool, closePool, code := connect(ctx)
	if code != exitOK {
		return code
	}
	defer closePool()

	f := skippedFilter{site: text(*site), company: text(*company), setting: text(*reason)}
	var err error
	if *counts {
		err = printCounts(ctx, store.New(pool), f)
	} else {
		err = printList(ctx, store.New(pool), f, min(*limit, maxSkippedRows))
	}
	if err != nil {
		say(stderr, "admin: skipped: %v", err)
		return exitFailed
	}
	return exitOK
}

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func printList(ctx context.Context, q *store.Queries, f skippedFilter, limit int) error {
	rows, err := q.ListSkippedJobs(ctx, store.ListSkippedJobsParams{
		Site: f.site, Company: f.company, Setting: f.setting, RowLimit: int32(limit), //nolint:gosec // 1..500
	})
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	row(tw, "SITE", "COMPANY", "TITLE", "SETTING", "LAYER", "VALUE")
	for _, r := range rows {
		row(tw, r.Source, r.Company, r.Title, r.Setting, r.Layer, r.Value)
	}
	return tw.Flush()
}

func printCounts(ctx context.Context, q *store.Queries, f skippedFilter) error {
	rows, err := q.CountSkippedJobs(
		ctx,
		store.CountSkippedJobsParams{Site: f.site, Company: f.company, Setting: f.setting},
	)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	row(tw, "SETTING", "LAYER", "SITE", "COMPANY", "JOBS")
	for _, r := range rows {
		row(tw, r.Setting, r.Layer, r.Source, r.Company, fmt.Sprint(r.Jobs))
	}
	return tw.Flush()
}

// row writes one table line; every cell is printed as data (cell).
func row(w io.Writer, cells ...string) {
	for i := range cells {
		cells[i] = cell(cells[i])
	}
	_, _ = fmt.Fprintln(w, strings.Join(cells, "\t"))
}

// cell makes a value safe to print: control characters (a terminal's escape
// sequences, tabs, line breaks) become spaces, and it is cut to maxCellRunes.
func cell(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	if r := []rune(s); len(r) > maxCellRunes {
		return string(r[:maxCellRunes-1]) + "…"
	}
	return s
}
