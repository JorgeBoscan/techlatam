package main

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver goose runs on
	"github.com/pressly/goose/v3"

	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const (
	canaryEmail = "leak-canary@example.invalid"
	canaryText  = "canary-name-value-7731"
	canaryJSON  = "canary-json-value-5521"

	newestCurrent  = "2026-12-25T01:00:00Z"
	newestRestored = "2026-12-24T22:00:00Z"
)

// unreachableAddress carries canary values that must never reach the output.
//
//nolint:gosec // a canary password in a fake address, not a credential
const unreachableAddress = "postgres://u:canaryPW123@127.0.0.1:1/canarydb"

var (
	currentKeys  = []string{"RESTORE_CURRENT_DATABASE_URL", "RESTORE_CURRENT_DATABASE_URL_PARAMETER"}
	restoredKeys = []string{"RESTORE_RESTORED_DATABASE_URL", "RESTORE_RESTORED_DATABASE_URL_PARAMETER"}
)

// twoDatabases gives the package's test database as "current" and a second, migrated one as "restored", and points
// the restore check's two address variables at them.
func twoDatabases(t *testing.T) (current, restored *pgxpool.Pool, curDSN, resDSN string) {
	t.Helper()

	current = freshDatabase(t)
	curDSN = os.Getenv("DATABASE_URL")

	parsed, err := url.Parse(curDSN)
	if err != nil {
		t.Fatal(err)
	}

	name := testdb.Name(strings.TrimPrefix(parsed.Path, "/"), "restored")
	parsed.Path = "/postgres"

	ctx := context.Background()
	if err = testdb.EnsureDatabase(ctx, parsed.String(), name); err != nil {
		t.Fatal(err)
	}

	parsed.Path = "/" + name
	resDSN = parsed.String()

	if err = testdb.ResetSchema(ctx, resDSN); err != nil {
		t.Fatal(err)
	}

	migrateUp(t, resDSN, false)

	restored, err = pgxpool.New(ctx, resDSN)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(restored.Close)
	setAddresses(t, curDSN, resDSN)

	return current, restored, curDSN, resDSN
}

// migrateUp applies every migration to dsn; downOne then rolls back the newest one (goose down 1).
func migrateUp(t *testing.T, dsn string, downOne bool) {
	t.Helper()

	handle, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = handle.Close() }()

	provider, err := goose.NewProvider(goose.DialectPostgres, handle, os.DirFS("../../internal/store/migrations"))
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if _, err = provider.Up(ctx); err != nil {
		t.Fatal(err)
	}

	if downOne {
		if _, err = provider.Down(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// setAddresses sets the two address variables and clears the two parameter names.
func setAddresses(t *testing.T, cur, res string) {
	t.Helper()
	t.Setenv(currentKeys[0], cur)
	t.Setenv(currentKeys[1], "")
	t.Setenv(restoredKeys[0], res)
	t.Setenv(restoredKeys[1], "")
}

// seed writes n users (newest created at newest, an hour apart), an OAuth client with a text canary, an audit row with
// a JSON canary and a consent receipt with a bytea value.
func seed(t *testing.T, pool *pgxpool.Pool, n int, newest string) {
	t.Helper()

	at, err := time.Parse(time.RFC3339, newest)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	for i := range n {
		email := canaryEmail
		if i > 0 {
			email = uuid.NewString() + "@example.invalid"
		}

		if _, err = pool.Exec(ctx, `INSERT INTO users (id, email, status, created_at) VALUES ($1, $2, 'active', $3)`,
			uuid.New(), email, at.Add(-time.Duration(i)*time.Hour)); err != nil {
			t.Fatalf("seed users: %v", err)
		}
	}

	for _, stmt := range []string{
		`INSERT INTO oauth_clients (id, name, redirect_uris)
		 VALUES ('c1', '` + canaryText + `', ARRAY['https://example.invalid/cb'])`,
		`INSERT INTO admin_audit (id, actor, action, target_type, reason, details_json)
		 VALUES (gen_random_uuid(), 'cli:x', 'a.b', 'thing', 'r', '{"k":"` + canaryJSON + `"}')`,
		`INSERT INTO consent_receipts (subject_key, key_fingerprint, purpose, text_version, granted, consented_at)
		 VALUES ('\xdeadbeef', 'fp', 'ai_run', 'v1', true, now())`,
	} {
		if _, err = pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
}

func runCheck(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()

	o, e := capture(t)
	code = run(context.Background(), append([]string{"restore-check"}, args...))

	return code, o.String(), e.String()
}

func requireLine(t *testing.T, out, pattern string) {
	t.Helper()

	if !regexp.MustCompile(pattern).MatchString(out) {
		t.Errorf("output has no line matching %q:\n%s", pattern, out)
	}
}

// Case 1: same schema and rows. Exit 0, every public table listed with equal counts, newest timestamps in UTC.
func TestRestoreCheck_Match(t *testing.T) {
	current, restored, _, _ := twoDatabases(t)
	seed(t, current, 3, newestCurrent)
	seed(t, restored, 3, newestCurrent)

	code, out, errOut := runCheck(t)
	if code != exitOK {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}

	requireLine(t, out, `(?m)^verdict: match`)
	requireLine(t, out, `(?m)^users\s+3\s+3\s*$`)
	requireLine(t, out, `(?m)^\s+users\.created_at\s+`+newestCurrent+`\s+`+newestCurrent)
	requireLine(t, out, `(?m)^schema version\s+current \d+\s+restored \d+`)

	if strings.Contains(out, "goose_db_version") {
		t.Errorf("goose's own table must not be listed:\n%s", out)
	}
}

// Case 2: the restored side is behind. Fewer rows and older timestamps are the expected case: exit 0, and the output
// says the counts differ.
func TestRestoreCheck_RestoredBehindIsNotAFailure(t *testing.T) {
	current, restored, _, _ := twoDatabases(t)
	seed(t, current, 5, newestCurrent)
	seed(t, restored, 2, newestRestored)

	code, out, errOut := runCheck(t)
	if code != exitOK {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}

	requireLine(t, out, `(?m)^users\s+5\s+2\s*$`)
	requireLine(t, out, `(?m)^\s+users\.created_at\s+`+newestCurrent+`\s+`+newestRestored)
	requireLine(t, out, `(?m)^row counts differ: .*users`)
	requireLine(t, out, `(?m)^verdict: match`)
}

// Case 3: the restored side lacks the newest migration. A dedicated exit code, and both versions are named.
func TestRestoreCheck_SchemaDiffers(t *testing.T) {
	current, restored, _, resDSN := twoDatabases(t)
	seed(t, current, 1, newestCurrent)
	seed(t, restored, 1, newestCurrent)
	migrateDown(t, resDSN)

	var curV, resV int64

	query := `SELECT max(version_id) FROM goose_db_version WHERE is_applied`
	if err := current.QueryRow(context.Background(), query).Scan(&curV); err != nil {
		t.Fatal(err)
	}

	if err := restored.QueryRow(context.Background(), query).Scan(&resV); err != nil {
		t.Fatal(err)
	}

	if curV == resV {
		t.Fatalf("both sides are at version %d; the fixture is wrong", curV)
	}

	code, out, _ := runCheck(t)
	if code != exitSchemaDiffers {
		t.Fatalf("exit %d, want %d\n%s", code, exitSchemaDiffers, out)
	}

	requireLine(
		t,
		out,
		`(?m)^schema version\s+current `+strconv.FormatInt(curV, 10)+`\s+restored `+strconv.FormatInt(resV, 10)+`\s*$`,
	)
	requireLine(t, out, `(?m)^verdict: schema differs`)
}

// migrateDown rolls the newest migration back on dsn (goose down 1).
func migrateDown(t *testing.T, dsn string) {
	t.Helper()

	handle, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = handle.Close() }()

	provider, err := goose.NewProvider(goose.DialectPostgres, handle, os.DirFS("../../internal/store/migrations"))
	if err != nil {
		t.Fatal(err)
	}

	if _, err = provider.Down(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// Case 4: a table on one side only. Its own exit code, and the table is named.
func TestRestoreCheck_TablesDiffer(t *testing.T) {
	current, _, _, _ := twoDatabases(t)

	if _, err := current.Exec(context.Background(), `CREATE TABLE only_here (id int)`); err != nil {
		t.Fatal(err)
	}

	code, out, _ := runCheck(t)
	if code != exitTablesDiffer {
		t.Fatalf("exit %d, want %d\n%s", code, exitTablesDiffer, out)
	}

	requireLine(t, out, `(?m)^table only_here: only on current`)
	requireLine(t, out, `(?m)^verdict: tables differ`)
}

// Case 5: a Neon pooler host is refused, from the variable and from a parameter value alike, with a fixed message that
// names the variable and shows no part of the address.
func TestRestoreCheck_PooledAddressIsRefused(t *testing.T) {
	freshDatabase(t)

	//nolint:gosec // a canary password in a fake address, not a credential
	const pooled = "postgres://u:pooledPW123@ep-cool-name-123456-pooler.us-east-2.aws.example.invalid/db"

	t.Run("variable", func(t *testing.T) {
		setAddresses(t, pooled, os.Getenv("DATABASE_URL"))

		code, out, errOut := runCheck(t)
		if code != exitUsageError || !strings.Contains(errOut, "RESTORE_CURRENT_DATABASE_URL") ||
			!strings.Contains(errOut, "pooled") {
			t.Errorf("exit %d, stderr %q; want 64 naming RESTORE_CURRENT_DATABASE_URL and the pooler", code, errOut)
		}

		requireNoLeak(t, out+errOut, "pooledPW123", "ep-cool-name", "us-east-2")
	})

	t.Run("parameter", func(t *testing.T) {
		setAddresses(t, os.Getenv("DATABASE_URL"), "")
		t.Setenv(restoredKeys[1], "/techlatam/test/database_url_direct")
		fakeParameters(t, map[string]string{"/techlatam/test/database_url_direct": pooled})

		code, out, errOut := runCheck(t)
		if code != exitUsageError || !strings.Contains(errOut, "RESTORE_RESTORED_DATABASE_URL_PARAMETER") {
			t.Errorf("exit %d, stderr %q; want 64 naming RESTORE_RESTORED_DATABASE_URL_PARAMETER", code, errOut)
		}

		requireNoLeak(t, out+errOut, "pooledPW123", "ep-cool-name", "us-east-2")
	})
}

// fakeParameters replaces the parameter store reader; an unknown name is an error.
func fakeParameters(t *testing.T, values map[string]string) {
	t.Helper()

	old := readParameter
	readParameter = func(_ context.Context, name string) (string, error) {
		if v, ok := values[name]; ok {
			return v, nil
		}

		return "", errors.New("no such parameter secret-detail-9999")
	}

	t.Cleanup(func() { readParameter = old })
}

func requireNoLeak(t *testing.T, got string, secrets ...string) {
	t.Helper()

	for _, s := range secrets {
		if strings.Contains(got, s) {
			t.Errorf("output contains %q:\n%s", s, got)
		}
	}
}

// Case 6: neither or both sources for a side is a usage error that names the keys.
func TestRestoreCheck_BadSources(t *testing.T) {
	freshDatabase(t)

	dsn := os.Getenv("DATABASE_URL")

	for name, tc := range map[string]struct {
		set  map[string]string
		keys []string
	}{
		"neither current": {map[string]string{restoredKeys[0]: dsn}, currentKeys},
		"both current": {
			map[string]string{currentKeys[0]: dsn, currentKeys[1]: "/p", restoredKeys[0]: dsn}, currentKeys,
		},
		"neither restored": {map[string]string{currentKeys[0]: dsn}, restoredKeys},
		"both restored": {
			map[string]string{currentKeys[0]: dsn, restoredKeys[0]: dsn, restoredKeys[1]: "/p"}, restoredKeys,
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, k := range append(append([]string{}, currentKeys...), restoredKeys...) {
				t.Setenv(k, tc.set[k])
			}

			code, _, errOut := runCheck(t)
			if code != exitUsageError || !strings.Contains(errOut, tc.keys[0]) ||
				!strings.Contains(errOut, tc.keys[1]) {
				t.Errorf("exit %d, stderr %q; want 64 naming %v", code, errOut, tc.keys)
			}

			requireNoLeak(t, errOut, dsn)
		})
	}
}

// Case 7 and the no-address proof (NFR-002): an unreachable host and a wrong password exit non-zero, name the variable
// and print no part of the address, the password or the driver's text.
func TestRestoreCheck_NoAddressInOutput(t *testing.T) {
	freshDatabase(t)

	good := os.Getenv("DATABASE_URL")
	parsed, err := url.Parse(good)
	if err != nil {
		t.Fatal(err)
	}

	parsed.User = url.UserPassword(parsed.User.Username(), "wrongPW987")
	wrongPassword := parsed.String()

	for name, bad := range map[string]string{
		"unreachable":    unreachableAddress,
		"wrong password": wrongPassword,
	} {
		t.Run(name, func(t *testing.T) {
			setAddresses(t, bad, good)

			code, out, errOut := runCheck(t)
			if code != exitFailed || !strings.Contains(errOut, "RESTORE_CURRENT_DATABASE_URL") {
				t.Errorf("exit %d, stderr %q; want 1 naming RESTORE_CURRENT_DATABASE_URL", code, errOut)
			}

			requireNoLeak(
				t,
				out+errOut,
				"canaryPW123",
				"127.0.0.1:1",
				"canarydb",
				"u:",
				"wrongPW987",
				"connect",
				"refused",
			)
			requireNoLeak(t, out+errOut, parsed.Hostname()+":", "@"+parsed.Host)

			// the restored side fails the same way
			setAddresses(t, good, bad)

			code, out, errOut = runCheck(t)
			if code != exitFailed || !strings.Contains(errOut, "RESTORE_RESTORED_DATABASE_URL") {
				t.Errorf("restored: exit %d, stderr %q; want 1 naming RESTORE_RESTORED_DATABASE_URL", code, errOut)
			}

			requireNoLeak(t, out+errOut, "canaryPW123", "127.0.0.1:1", "canarydb", "u:", "wrongPW987")
		})
	}
}

// A parameter that cannot be read says so by name; the reader's own text is never printed.
func TestRestoreCheck_ParameterReadFailure(t *testing.T) {
	freshDatabase(t)
	setAddresses(t, os.Getenv("DATABASE_URL"), "")
	t.Setenv(restoredKeys[1], "/techlatam/test/missing")
	fakeParameters(t, nil)

	code, out, errOut := runCheck(t)
	if code != exitFailed || !strings.Contains(errOut, "RESTORE_RESTORED_DATABASE_URL_PARAMETER") {
		t.Errorf("exit %d, stderr %q; want 1 naming the parameter variable", code, errOut)
	}

	requireNoLeak(t, out+errOut, "secret-detail-9999")
}

// NFR-002: no row value reaches the output. The seeded email, text, JSON and bytea values must not appear, and max() is
// only applied to timestamp and date columns.
func TestRestoreCheck_NoRowValuesInOutput(t *testing.T) {
	current, restored, _, _ := twoDatabases(t)
	seed(t, current, 3, newestCurrent)
	seed(t, restored, 3, newestCurrent)

	code, out, errOut := runCheck(t, "--since", "2026-01-01T00:00:00Z")
	if code != exitOK {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}

	requireNoLeak(t, out+errOut, canaryEmail, canaryText, canaryJSON, "deadbeef", "example.invalid", "https://")
}

// NFR-001: the two guards, each alone, refuse a write with SQLSTATE 25006 (read_only_sql_transaction), and the row
// count does not move. Mutation: remove the runtime parameter, the ReadOnly option, or both.
func TestReadOnly_EachGuardAloneRefusesAWrite(t *testing.T) {
	current, _, curDSN, _ := twoDatabases(t)
	seed(t, current, 2, newestCurrent)

	insert := `INSERT INTO users (id, email, status)
		VALUES (gen_random_uuid(), gen_random_uuid() || '@example.invalid', 'active')`
	ctx := context.Background()

	t.Run("runtime parameter alone", func(t *testing.T) {
		pool, err := openPool(ctx, curDSN, true)
		if err != nil {
			t.Fatal(err)
		}

		defer pool.Close()

		_, err = pool.Exec(ctx, insert)
		requireReadOnlyRefusal(t, err)
	})

	t.Run("read-only transaction alone", func(t *testing.T) {
		pool, err := openPool(ctx, curDSN, false)
		if err != nil {
			t.Fatal(err)
		}

		defer pool.Close()

		err = readOnly(ctx, pool, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(ctx, insert)
			return execErr
		})
		requireReadOnlyRefusal(t, err)
	})

	t.Run("both, as the check opens a side", func(t *testing.T) {
		pool, err := openPool(ctx, curDSN, true)
		if err != nil {
			t.Fatal(err)
		}

		defer pool.Close()

		err = readOnly(ctx, pool, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(ctx, insert)
			return execErr
		})
		requireReadOnlyRefusal(t, err)
	})

	if n := count(t, current, `SELECT count(*) FROM users`); n != 2 {
		t.Errorf("%d users after the refused writes, want 2", n)
	}
}

func requireReadOnlyRefusal(t *testing.T, err error) {
	t.Helper()

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "25006" {
		t.Errorf("write error = %v, want SQLSTATE 25006", err)
	}
}

// FR-008: --since T counts what a restore to T undoes, on the current side, one count per kind and never an id.
func TestRestoreCheck_SinceCountsTheChangesAfterT(t *testing.T) {
	current, _, _, _ := twoDatabases(t)
	ctx := context.Background()
	before, after := "2026-12-25T00:00:00Z", "2026-12-25T02:00:00Z"
	user := uuid.New()

	exec := func(q string, args ...any) {
		t.Helper()

		if _, err := current.Exec(ctx, q, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, q)
		}
	}

	const uuidv = "gen_random_uuid()"

	exec(`INSERT INTO users (id, email, status, created_at) VALUES ($1, 'old@example.invalid', 'active', $2)`,
		user, before)
	exec(`INSERT INTO users (id, email, status, created_at) VALUES (`+uuidv+`, 'new1@example.invalid', 'active', $1)`,
		after)
	exec(`INSERT INTO users (id, email, status, created_at, status_before_ban, banned_at)
	      VALUES (`+uuidv+`, 'banned@example.invalid', 'banned', $1, 'active', $2)`, before, after)
	exec(`INSERT INTO deleted_subjects (cognito_sub, deleted_at) VALUES ('s1', $1), ('s2', $2), ('s3', $2)`,
		before, after)
	exec(`INSERT INTO consents (id, user_id, purpose, granted, text_version, created_at) VALUES
	      (`+uuidv+`, $1, 'ai_run', false, 'v1', $2), (`+uuidv+`, $1, 'tailoring', false, 'v1', $3),
	      (`+uuidv+`, $1, 'cv_statistics', true, 'v1', $3)`, user, before, after)
	exec(`INSERT INTO admin_audit (id, actor, action, target_type, reason, created_at) VALUES
	      (`+uuidv+`, 'cli:x', 'user.reset', 'user', 'r', $1), (`+uuidv+`, 'cli:x', 'user.reset', 'user', 'r', $2),
	      (`+uuidv+`, 'cli:x', 'user.ban', 'user', 'r', $2)`, before, after)
	exec(`INSERT INTO api_tokens (id, user_id, name, hash, revoked_at) VALUES
	      (`+uuidv+`, $1, 'a', 'h1', $2), (`+uuidv+`, $1, 'b', 'h2', $3), (`+uuidv+`, $1, 'c', 'h3', NULL)`,
		user, before, after)
	exec(`INSERT INTO oauth_clients (id, name, redirect_uris) VALUES ('c1', 'n', ARRAY['https://example.invalid/cb'])`)
	exec(`INSERT INTO api_tokens (id, user_id, name, hash, client_id, last_used_at) VALUES
	      (`+uuidv+`, $1, 'o1', 'h4', 'c1', $2), (`+uuidv+`, $1, 'o2', 'h5', 'c1', $3)`, user, before, after)
	exec(`INSERT INTO ai_usage (id, user_id, purpose, model, created_at) VALUES
	      (`+uuidv+`, $1, 'cv_read', 'm', $2), (`+uuidv+`, $1, 'cv_read', 'm', $3),
	      (`+uuidv+`, $1, 'cv_read', 'm', $3)`, user, before, after)
	exec(
		`INSERT INTO consent_receipts
	      (subject_key, key_fingerprint, purpose, text_version, granted, consented_at, kept_at)
	      VALUES ('\x01', 'f', 'ai_run', 'v1', true, $1, $1), ('\x02', 'f', 'ai_run', 'v1', true, $1, $2)`,
		before,
		after,
	)

	code, out, errOut := runCheck(t, "--since", "2026-12-25T01:00:00Z")
	if code != exitOK {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}

	requireLine(t, out, `(?m)^changes after T \(re-apply before resuming\)`)

	for kind, want := range map[string]string{
		"accounts deleted": "2", "accounts created": "1", "consent withdrawals": "1", "bans": "1", "admin resets": "1",
		"token revocations": "1", "oauth connections used": "1", "ai usage rows": "2", "admin audit rows": "2",
		"consent receipt rows": "1",
	} {
		requireLine(t, out, `(?m)^\s*`+kind+`\s+`+want+`\s*$`)
	}

	requireNoLeak(t, out+errOut, user.String(), "example.invalid", "s2")

	// without --since there is no such block
	if _, out, _ = runCheck(t); strings.Contains(out, "changes after T") {
		t.Errorf("the block is printed without --since:\n%s", out)
	}
}

func TestRestoreCheck_UsageErrors(t *testing.T) {
	twoDatabases(t)

	for name, args := range map[string][]string{
		"bad since":      {"--since", "yesterday"},
		"unknown flag":   {"--nope"},
		"extra argument": {"extra"},
	} {
		t.Run(name, func(t *testing.T) {
			if code, _, _ := runCheck(t, args...); code != exitUsageError {
				t.Errorf("exit %d, want 64", code)
			}
		})
	}
}
