package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// restoreAction is the admin_audit action of a restore. No id, count or personal data is ever written with it.
	restoreAction = "database.restore"
	// restoreReasonFormat is the audit row's fixed reason: the environment and T.
	restoreReasonFormat = "Maintainer restored the %s database to %s from Neon's restore history."
	restoreUsage        = "usage: admin record-restore --env <dev|prod> --at <RFC 3339 time>"
)

// restoreEnvs are the environments a restore can be recorded for.
var restoreEnvs = []string{"dev", "prod"}

func init() { commands["record-restore"] = recordRestore } // a command is one registration and its own file

// recordRestore is `admin record-restore --env <dev|prod> --at <T>`: it writes the one admin_audit row of a database
// restore, with the operator as actor, to the database DATABASE_URL (or DATABASE_URL_PARAMETER) names, which is the
// promoted one. It writes nothing when the flags are invalid.
func recordRestore(ctx context.Context, args []string) int {
	env, at, ok := parseRecordRestore(args)
	if !ok {
		say(stderr, restoreUsage)
		return exitUsageError
	}

	_, pool, closePool, code := connect(ctx)
	if code != exitOK {
		return code
	}
	defer closePool()

	err := store.New(pool).InsertCLIAudit(ctx, store.InsertCLIAuditParams{
		Actor:      "cli:" + osUser(),
		Action:     restoreAction,
		TargetType: env,
		TargetID:   text(env),
		Reason:     fmt.Sprintf(restoreReasonFormat, env, at.UTC().Format(time.RFC3339)),
	})
	if err != nil {
		say(stderr, "admin: record-restore: the audit row could not be written")
		return exitFailed
	}

	say(stdout, "recorded")

	return exitOK
}

// parseRecordRestore reads and checks the flags: --env is dev or prod, --at is an RFC 3339 time that is not in the
// future.
func parseRecordRestore(args []string) (env string, at time.Time, ok bool) {
	flags := flag.NewFlagSet("record-restore", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	envFlag := flags.String("env", "", "dev or prod")
	atFlag := flags.String("at", "", "the restore point T (RFC 3339)")

	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || !slices.Contains(restoreEnvs, *envFlag) {
		return "", time.Time{}, false
	}

	at, err := time.Parse(time.RFC3339, *atFlag)
	if err != nil || at.After(time.Now()) {
		return "", time.Time{}, false
	}

	return *envFlag, at, true
}
