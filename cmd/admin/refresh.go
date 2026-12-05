package main

import (
	"context"
	"errors"
	"flag"
	"io"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// exitFetchFailed is the exit code of a failed fetch (contracts/admin-refresh.md).
const exitFetchFailed = 3

// refreshFetch is nil in production (the GitHub fetch); a test sets it.
var refreshFetch settings.FetchFunc

func init() { commands["refresh-config"] = refreshConfig }

// refreshConfig is `admin refresh-config`: the same refresh as the admin
// endpoint (FR-017): read the data repo named by SETTINGS_REPO and SETTINGS_REF
// with the token from SETTINGS_TOKEN or the SETTINGS_TOKEN_PARAM parameter,
// validate it, and activate it. Exit 0 activated or unchanged, 2 the set is
// invalid (one `file: path: rule` per line), 3 the repository could not be read (unreachable, bad token,
// timeout, size limit), 1 any other failure, 64 usage.
// Nothing the fetch says is printed beyond its class: it can quote the token.
func refreshConfig(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("refresh-config", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		say(stderr, "usage: admin refresh-config")
		return exitUsageError
	}
	cfg, err := config.Load("DATABASE_URL", "SETTINGS_REPO")
	if err != nil {
		say(stderr, "admin: %v", err)
		return exitFailed
	}
	pool, closePool, err := db.New(ctx, cfg)
	if err != nil {
		say(stderr, "admin: %v", err)
		return exitFailed
	}
	defer closePool()
	v, err := schema.New()
	if err != nil {
		say(stderr, "admin: refresh-config: the schemas cannot be loaded")
		return exitFailed
	}

	r := &settings.Refresher{
		Store:      settings.NewStore(pool, v),
		Pool:       pool,
		Repo:       cfg.SettingsRepo,
		Ref:        cfg.SettingsRef,
		Token:      cfg.SettingsToken,
		TokenParam: cfg.SettingsTokenParam,
		ReadParam:  secrets.ReadParameter,
		Fetch:      refreshFetch,
	}
	return reportRefresh(r.Run(ctx, settings.Actor{CLI: osUser()}))
}

// reportRefresh prints a refresh's outcome and returns the exit code.
func reportRefresh(res settings.Result, err error) int {
	var verr *settings.ValidationError
	switch {
	case errors.As(err, &verr):
		say(stderr, "%s", verr.Error())
		return exitInvalid
	case errors.Is(err, settings.ErrFetch):
		say(stderr, "admin: refresh-config: %v", err)
		return exitFetchFailed
	case err != nil:
		say(stderr, "admin: refresh-config: %v", err)
		return exitFailed
	}
	say(stdout, "%s: %s, %d files, %d jobs skipped, %d jobs unskipped",
		res.Outcome, res.Origin, res.Files, res.JobsSkipped, res.JobsUnskipped)
	if len(res.UnusedJobIDs) > 0 {
		say(stdout, "unused job ids: %v", res.UnusedJobIDs)
	}
	return exitOK
}
