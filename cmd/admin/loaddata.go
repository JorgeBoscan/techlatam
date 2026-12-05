package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// loadData is `admin load-data <dir>`: validate a local folder as a settings
// set and activate it (contracts/admin-refresh.md). Exit 0 activated or
// unchanged, 2 validation failed (one `file: path: rule` per line on stderr),
// 1 any other failure, 64 usage.
func loadData(ctx context.Context, args []string) int {
	if len(args) != 1 {
		say(stderr, "usage: admin load-data <dir>")
		return exitUsageError
	}
	dir := args[0]
	files := os.DirFS(dir)
	if info, err := fs.Stat(files, "."); err != nil || !info.IsDir() {
		say(stderr, "admin: load-data: the argument is not a readable directory")
		return exitFailed
	}
	cfg, err := config.Load("DATABASE_URL")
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
		say(stderr, "admin: load-data: the schemas cannot be loaded")
		return exitFailed
	}

	res, err := settings.NewStore(pool, v).
		Activate(ctx, files, "local:"+filepath.Base(dir), "cli:"+osUser(), "settings.load")
	var verr *settings.ValidationError
	switch {
	case errors.As(err, &verr):
		say(stderr, "%s", verr.Error())
		return exitInvalid
	case err != nil:
		say(stderr, "admin: load-data: %v", err)
		return exitFailed
	}
	say(stdout, "%s: %s, %d files, %d jobs skipped, %d jobs unskipped",
		res.Outcome, res.Origin, res.Files, res.JobsSkipped, res.JobsUnskipped)
	if len(res.UnusedJobIDs) > 0 {
		say(stdout, "unused job ids: %v", res.UnusedJobIDs)
	}
	return exitOK
}

// osUser is the operating-system user running the command, for the audit actor.
func osUser() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return "unknown"
}
