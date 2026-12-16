package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// resetReason is the audit row's fixed reason. No code, secret or session id is ever written.
const resetReason = "Maintainer reset the admin's second factor from the command line."

func init() { commands["reset-totp"] = resetTOTP } // a command is one registration and its own file

// resetTOTP is `admin reset-totp <email>`: it deletes that admin's second factor and, by cascade, every verified
// session of theirs, and writes admin_audit with the operator as actor. It is the only way to reset a factor: no email,
// recovery code or web route does it. At their next visit to the admin area the admin enrols again.
func resetTOTP(ctx context.Context, args []string) int {
	if len(args) != 1 || !strings.Contains(args[0], "@") {
		say(stderr, "usage: admin reset-totp <email>")
		return exitUsageError
	}
	_, pool, closePool, code := connect(ctx)
	if code != exitOK {
		return code
	}
	defer closePool()

	reset, err := deleteFactor(ctx, pool, strings.TrimSpace(args[0]), "cli:"+osUser())
	if err != nil {
		say(stderr, "admin: reset-totp: %v", err)
		return exitFailed
	}
	if reset {
		say(stdout, "reset")
	} else {
		say(stdout, "no factor for that email")
	}
	return exitOK
}

// deleteFactor deletes the factor and writes its audit row in one transaction. It reports false, writing nothing,
// when the email has no factor (an unknown email, or an account that never enrolled).
func deleteFactor(ctx context.Context, pool *pgxpool.Pool, email, actor string) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }() // a no-op after the commit

	q := store.New(tx)
	userID, err := q.DeleteSecondFactorByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("delete the factor: %w", err)
	}
	if err = q.InsertSecondFactorAudit(ctx, store.InsertSecondFactorAuditParams{
		Actor:    actor,
		Action:   "second_factor.reset",
		TargetID: pgtype.Text{String: uuid.UUID(userID.Bytes).String(), Valid: true},
		Reason:   resetReason,
	}); err != nil {
		return false, fmt.Errorf("audit: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit: %w", err)
	}
	return true, nil
}
