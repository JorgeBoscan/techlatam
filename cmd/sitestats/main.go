// Command sitestats summarises the public site's CloudFront access logs into daily totals in metrics_daily (v1-24,
// internal/sitestats). In AWS a daily schedule starts it and it reads the one configured log bucket (S3 read-only,
// AGENTS.md outbound exception 8); locally `-dir <path>` reads a directory laid out like the bucket and `-day
// YYYY-MM-DD` summarises that one day. The invocation payload is ignored: nothing a request carries is used.
//
// Settings: DATABASE_URL (or DATABASE_URL_PARAMETER), LOG_LEVEL, SITE_LOGS_BUCKET, SITE_LOGS_PREFIX (optional),
// SITE_HOST (the site's own host, so its own links are not referrers), SITE_LOGS_EXPIRY_DAYS (how long the raw logs
// live, the same value as the bucket's lifecycle; required with the bucket, defaults to 3 with -dir). A day that old
// that already has totals is never replaced. The logs say counts only: files, lines,
// skipped, visits; never an address, a user agent, a referrer or a path.
//
// The daily run (no -day) also stores the previous UTC day's end-of-day unknown-term share and waitlist size as
// ops:unknown_term_pct and ops:waitlist (v1-47, usage.WriteSnapshots) and, since v1-55, the month-to-date AI and AWS
// spend as spend:ai_mtd_usd and spend:aws_mtd_usd. The AWS figure is the one configured budget's actual spend
// (AWS_BUDGET_NAME and AWS_ACCOUNT_ID, optional, both or neither; AGENTS.md outbound exception 4): the only outbound
// call besides the log bucket, read-only. A failure of any snapshot is logged and never fails the summary.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/blobstore"
	"github.com/JorgeBoscan/techlatam/internal/platform/budgets"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/lambdarun"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/sitestats"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

const (
	exitOK     = 0
	exitFailed = 1
	exitUsage  = 2

	dayLayout = time.DateOnly
)

// clock is the run's clock; tests replace it.
var clock = time.Now

// newBudgetSource builds the AWS budget client; tests replace it.
var newBudgetSource = budgets.NewAWS

// requiredSettings is what the shared configuration must hold; the SITE_* settings are read by siteSettings.
var requiredSettings = []string{config.DatabaseSource, "LOG_LEVEL"}

// options is the command line: dir switches to the local directory; day (if set) is the one day to summarise.
type options struct {
	dir string
	day time.Time
}

type parameterReader func(ctx context.Context, name string) (string, error)

func main() {
	if lambdarun.Active() {
		lambdarun.Start(
			func(ctx context.Context) error { return run(ctx, secrets.ReadParameter, options{}, os.Getenv) },
		)
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	opts, err := parseFlags(os.Args[1:], os.Stderr)
	if err != nil {
		os.Exit(exitUsage)
	}
	if err = run(ctx, secrets.ReadParameter, opts, os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitFailed)
	}
	os.Exit(exitOK)
}

func parseFlags(args []string, stderr io.Writer) (options, error) {
	flags := flag.NewFlagSet("sitestats", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", "", "read the logs from this directory instead of the S3 bucket")
	day := flags.String("day", "", "summarise this one UTC day (YYYY-MM-DD); default is yesterday and the day before")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	opts := options{dir: *dir}
	if *day != "" {
		d, err := time.Parse(dayLayout, *day)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "sitestats: -day must be YYYY-MM-DD")
			return options{}, err
		}
		opts.day = d
	}

	return opts, nil
}

// run reads the settings, opens the database and the log store, and summarises.
func run(ctx context.Context, readParameter parameterReader, opts options, getenv func(string) string) error {
	cfg, err := config.Load(requiredSettings...)
	if err != nil {
		return fmt.Errorf("sitestats: %w", err)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel(cfg.LogLevel)}))
	if err = cfg.ResolveDatabaseURL(ctx, readParameter); err != nil {
		return fmt.Errorf("sitestats: %w", err)
	}
	bs, sc, err := logStore(ctx, opts, getenv)
	if err != nil {
		return err
	}
	pool, closePool, err := db.New(ctx, cfg)
	if err != nil {
		return fmt.Errorf("sitestats: %w", err)
	}
	defer closePool()

	return summarise(ctx, log, pool, bs, sc, opts.day, excludedAccounts(cfg, pool), awsSpendReader(ctx, log, cfg))
}

// awsSpendReader is the month-to-date spend of the one configured budget (AGENTS.md exception 4), or nil when no
// budget is configured or its client cannot be built, so the AWS snapshot is skipped and the rest of the run goes on.
// Building the client makes no network call; one run reads the budget once, so the cache time is short. The failure
// is logged without its text: it could carry the account id or the budget name.
func awsSpendReader(ctx context.Context, log *slog.Logger, cfg *config.Config) func(context.Context) (float64, error) {
	if cfg.AWSBudgetName == "" {
		return nil
	}

	src, err := newBudgetSource(ctx, cfg.AWSAccountID, cfg.AWSBudgetName, time.Minute)
	if err != nil {
		log.ErrorContext(ctx, "sitestats: the AWS budget reader could not be built; no AWS spend row today")

		return nil
	}

	return src.MonthSpendUSD
}

// excludedAccounts is the list the waitlist snapshot leaves out (admins and test accounts), read from the active
// settings in the same database as the API (the fixed dev admin alone in dev mode, as the MCP server does).
// It makes no outbound call. If the list cannot be read it errors and no waitlist snapshot is written.
func excludedAccounts(cfg *config.Config, pool *pgxpool.Pool) func(context.Context) ([]string, error) {
	if cfg.AuthMode == config.AuthModeDev {
		return usage.ExcludedFrom(nil, auth.DevAdminEmail)
	}

	v, err := schema.New()
	if err != nil {
		return func(context.Context) ([]string, error) {
			return nil, errors.New("the settings schemas cannot be loaded")
		}
	}

	return usage.ExcludedFrom(settings.NewAuthSource(settings.NewStore(pool, v)))
}

// logStore is the directory store with -dir, otherwise the configured bucket. The bucket and prefix come from the
// environment, never from an event.
func logStore(
	ctx context.Context,
	opts options,
	getenv func(string) string,
) (blobstore.BlobStore, sitestats.Config, error) {
	sc := sitestats.Config{Prefix: getenv("SITE_LOGS_PREFIX"), SiteHost: getenv("SITE_HOST")}
	var err error
	if sc.ExpiryDays, err = expiryDays(getenv("SITE_LOGS_EXPIRY_DAYS"), opts.dir != ""); err != nil {
		return nil, sc, err
	}
	if opts.dir != "" {
		var bs blobstore.BlobStore
		bs, err = blobstore.NewLocalBlobStore(opts.dir)

		return bs, sc, err
	}
	if sc.SiteHost == "" || getenv("SITE_LOGS_BUCKET") == "" {
		return nil, sc, errors.New("sitestats: SITE_LOGS_BUCKET and SITE_HOST are required")
	}
	bs, err := blobstore.NewS3BlobStore(ctx, getenv("SITE_LOGS_BUCKET"))

	return bs, sc, err
}

// expiryDays reads SITE_LOGS_EXPIRY_DAYS. With the bucket it is required, so a deployment cannot silently run on a
// guess that differs from the bucket's lifecycle; locally an unset value means the default.
func expiryDays(value string, local bool) (int, error) {
	if value == "" && local {
		return sitestats.DefaultExpiryDays, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		return 0, errors.New("sitestats: SITE_LOGS_EXPIRY_DAYS must be a positive whole number of days")
	}

	return n, nil
}

// summarise does the work: the one day asked for, or yesterday and the day before. It logs counts only.
func summarise(
	ctx context.Context,
	log *slog.Logger,
	pool *pgxpool.Pool,
	bs blobstore.BlobStore,
	sc sitestats.Config,
	day time.Time,
	excluded func(context.Context) ([]string, error),
	awsSpend func(context.Context) (float64, error),
) error {
	var (
		results []sitestats.Totals
		err     error
	)
	if day.IsZero() {
		// The daily run also stores the previous day's end-of-day figures (unknown-term share, waitlist, month-to-date
		// spend). A run for one chosen day does not: a snapshot is only of the day that just ended, never back-filled.
		q, now := store.New(pool), clock().UTC()
		sc.Log = log
		sc.Snapshot = func(ctx context.Context, d time.Time) error {
			return usage.WriteSnapshots(ctx, q, d, excluded, usage.SnapshotOptions{AWSSpend: awsSpend, Now: now})
		}
		results, err = sitestats.Run(ctx, bs, sc, pool, now)
	} else {
		var t sitestats.Totals
		t, err = sitestats.SummariseAndWrite(ctx, bs, sc, pool, day, clock().UTC())
		results = []sitestats.Totals{t}
	}
	for _, t := range results {
		log.Info("sitestats: day summarised", "day", t.Day.Format(dayLayout), "files", t.Files, "bad_files", t.BadFiles,
			"lines", t.Lines, "skipped", t.Skipped, "visits", t.Visits)
	}

	return err
}

func logLevel(name string) slog.Level {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(name)); err != nil {
		return slog.LevelInfo
	}

	return lvl
}
