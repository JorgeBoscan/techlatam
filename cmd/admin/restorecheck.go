package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// restoreTimeout bounds the whole check (NFR-004 wants under 60 s on 1 GB; this is the ceiling for a stuck one).
	restoreTimeout = 5 * time.Minute
	// restoreConnectTimeout bounds one connection attempt.
	restoreConnectTimeout = 10 * time.Second
	// restoreMaxConns is the pool size of each side: the check runs one transaction at a time.
	restoreMaxConns = 2
	// pooledMarker is in the host of a Neon pooled address. The pooler (PgBouncer, transaction mode) drops the startup
	// option that makes a connection read-only, so such an address is refused.
	pooledMarker = "-pooler"
	// gooseTable is goose's own table: it gives the schema version and is not listed among the tables.
	gooseTable = "goose_db_version"
)

// sideSpec names one of the two databases the check compares and the two variables that can give its address.
type sideSpec struct{ name, urlKey, paramKey string }

// table is what is read of one table: its row count and the newest value of each timestamp or date column
// (nil when the column has no value yet).
type table struct {
	rows   int64
	newest map[string]*time.Time
}

// dbSnapshot is everything read of one database.
type dbSnapshot struct {
	version int64
	tables  map[string]*table
}

// kindCount is one line of the post-T change counts.
type kindCount struct {
	kind string
	n    int64
}

func init() { commands["restore-check"] = restoreCheck } // a command is one registration and its own file

func newSide(name string) sideSpec {
	key := "RESTORE_" + strings.ToUpper(name) + "_DATABASE_URL"
	return sideSpec{name: name, urlKey: key, paramKey: key + "_PARAMETER"}
}

// restoreCheck is `admin restore-check [--since <RFC 3339>]`: it compares the current database with a restored copy and
// prints counts and timestamps only, never an address, an id or a row value. It never writes: both connections are
// read-only (openPool) and every query runs in a read-only transaction (readOnly). Exit codes: 0 the schema versions
// and the table sets match (fewer rows on the restored side is expected), 3 the versions differ, 4 the table sets
// differ, 1 a database could not be read, 64 a usage error.
func restoreCheck(ctx context.Context, args []string) int {
	since, code := parseSince(args)
	if code != exitOK {
		return code
	}

	ctx, cancel := context.WithTimeout(ctx, restoreTimeout)
	defer cancel()

	cur, curCounts, code := readSide(ctx, newSide("current"), since)
	if code != exitOK {
		return code
	}

	res, _, code := readSide(ctx, newSide("restored"), nil)
	if code != exitOK {
		return code
	}

	printReport(stdout, cur, res)

	if since != nil {
		printSinceCounts(stdout, curCounts)
	}

	verdict, code := compare(cur, res)
	say(stdout, "verdict: %s", verdict)

	return code
}

// parseSince reads the one optional flag, --since <RFC 3339>.
func parseSince(args []string) (*time.Time, int) {
	flags := flag.NewFlagSet("restore-check", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	raw := flags.String("since", "", "count the changes after this time (RFC 3339)")

	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		say(stderr, "usage: admin restore-check [--since <RFC 3339 time>]")
		return nil, exitUsageError
	}

	if *raw == "" {
		return nil, exitOK
	}

	at, err := time.Parse(time.RFC3339, *raw)
	if err != nil {
		say(stderr, "usage: admin restore-check [--since <RFC 3339 time>]; --since is not an RFC 3339 time")
		return nil, exitUsageError
	}

	return &at, exitOK
}

// readSide opens one side read-only and reads it. since, when set, also counts the changes after it.
func readSide(ctx context.Context, sd sideSpec, since *time.Time) (dbSnapshot, []kindCount, int) {
	address, used, code := namedAddress(ctx, sd.urlKey, sd.paramKey)
	if code != exitOK {
		return dbSnapshot{}, nil, code
	}

	if isPooled(address) {
		say(stderr, "admin: the address in %s is a pooled address; use the direct address", used)
		return dbSnapshot{}, nil, exitUsageError
	}

	pool, err := openPool(ctx, address, true)
	if err != nil {
		return dbSnapshot{}, nil, failSide(sd, used, err)
	}
	defer pool.Close()

	var (
		snap   dbSnapshot
		counts []kindCount
	)

	err = readOnly(ctx, pool, func(tx pgx.Tx) (readErr error) {
		if snap, readErr = readSnapshot(ctx, tx); readErr != nil || since == nil {
			return readErr
		}

		counts, readErr = countSince(ctx, tx, *since)

		return readErr
	})
	if err != nil {
		return dbSnapshot{}, nil, failSide(sd, used, err)
	}

	return snap, counts, exitOK
}

// failSide prints the fixed message for a side that could not be read: the variable and, when the server gave one, the
// SQLSTATE code. The error's own text is never printed: the driver puts the host, user and database in it.
func failSide(sd sideSpec, used string, err error) int {
	say(stderr, "restore-check: cannot read the %s database (%s)", sd.name, used)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		say(stderr, "restore-check: SQLSTATE %s", pgErr.Code)
	}

	return exitFailed
}

// isPooled reports whether any host of the address is a Neon pooled endpoint.
func isPooled(address string) bool {
	cfg, err := pgconn.ParseConfig(address)
	if err != nil {
		return false // openPool refuses what cannot be parsed
	}

	hosts := []string{cfg.Host}
	for _, fb := range cfg.Fallbacks {
		hosts = append(hosts, fb.Host)
	}

	return slices.ContainsFunc(hosts, func(h string) bool { return strings.Contains(h, pooledMarker) })
}

// openPool opens a small pool on address. Guard one of two against a write: with runtimeGuard every connection starts
// with default_transaction_read_only=on, so even a statement outside readOnly's transaction is refused (SQLSTATE
// 25006). The check always passes true; false exists so a test can prove readOnly's guard alone.
func openPool(ctx context.Context, address string, runtimeGuard bool) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(address)
	if err != nil {
		return nil, errors.New("the address could not be parsed")
	}

	cfg.MaxConns = restoreMaxConns
	cfg.ConnConfig.ConnectTimeout = restoreConnectTimeout

	if runtimeGuard {
		cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("the connection pool could not be opened")
	}

	return pool, nil
}

// readOnly runs fn in a read-only transaction and always rolls it back: guard two against a write.
func readOnly(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}

	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	return fn(tx)
}

// readSnapshot reads the schema version, every table of schema public (goose's own excepted) and its counts. The
// tables and columns are found in information_schema, never listed in code.
func readSnapshot(ctx context.Context, tx pgx.Tx) (dbSnapshot, error) {
	snap := dbSnapshot{tables: map[string]*table{}}

	err := tx.QueryRow(ctx, `SELECT coalesce(max(version_id), 0) FROM `+pgx.Identifier{gooseTable}.Sanitize()+
		` WHERE is_applied`).Scan(&snap.version)
	if err != nil {
		return dbSnapshot{}, err
	}

	names, err := queryStrings(ctx, tx, `SELECT table_name FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE' AND table_name <> $1
		ORDER BY table_name`, gooseTable)
	if err != nil {
		return dbSnapshot{}, err
	}

	columns, err := temporalColumns(ctx, tx)
	if err != nil {
		return dbSnapshot{}, err
	}

	for _, name := range names {
		if snap.tables[name], err = readTable(ctx, tx, name, columns[name]); err != nil {
			return dbSnapshot{}, err
		}
	}

	return snap, nil
}

// temporalColumns is each table's timestamp and date columns, the only columns max() is ever applied to.
func temporalColumns(ctx context.Context, tx pgx.Tx) (map[string][]string, error) {
	rows, err := tx.Query(ctx, `SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = 'public'
		  AND data_type IN ('timestamp with time zone', 'timestamp without time zone', 'date')
		ORDER BY table_name, ordinal_position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string][]string{}

	for rows.Next() {
		var tbl, col string
		if err = rows.Scan(&tbl, &col); err != nil {
			return nil, err
		}

		out[tbl] = append(out[tbl], col)
	}

	return out, rows.Err()
}

// readTable counts one table and takes the newest value of each of its timestamp or date columns, in one statement.
func readTable(ctx context.Context, tx pgx.Tx, name string, cols []string) (*table, error) {
	query := "SELECT count(*)"
	for _, c := range cols {
		query += ", max(" + pgx.Identifier{c}.Sanitize() + ")"
	}

	query += " FROM " + pgx.Identifier{"public", name}.Sanitize()

	t := &table{newest: map[string]*time.Time{}}
	newest := make([]*time.Time, len(cols))
	dest := make([]any, 1, 1+len(cols))
	dest[0] = &t.rows

	for i := range newest {
		dest = append(dest, &newest[i])
	}

	if err := tx.QueryRow(ctx, query).Scan(dest...); err != nil {
		return nil, err
	}

	for i, c := range cols {
		t.newest[c] = newest[i]
	}

	return t, nil
}

func queryStrings(ctx context.Context, tx pgx.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// countSince counts, one number per kind, what a restore to since undoes (internal/store/queries/41_restore.sql).
func countSince(ctx context.Context, tx pgx.Tx, since time.Time) ([]kindCount, error) {
	q, at := store.New(tx), pgtype.Timestamptz{Time: since, Valid: true}

	var out []kindCount

	for _, k := range []struct {
		kind  string
		count func(context.Context, pgtype.Timestamptz) (int64, error)
	}{
		{"accounts deleted", q.CountDeletedSince},
		{"accounts created", q.CountAccountsCreatedSince},
		{"consent withdrawals", q.CountWithdrawalsSince},
		{"bans", q.CountBansSince},
		{"admin resets", q.CountResetsSince},
		{"token revocations", q.CountRevocationsSince},
		{"oauth connections used", q.CountOAuthConnectionsUsedSince},
		{"ai usage rows", q.CountAIUsageSince},
		{"admin audit rows", q.CountAdminAuditSince},
		{"consent receipt rows", q.CountConsentReceiptsSince},
	} {
		n, err := k.count(ctx, at)
		if err != nil {
			return nil, err
		}

		out = append(out, kindCount{k.kind, n})
	}

	return out, nil
}

// tableNames is the union of both sides' tables, sorted.
func tableNames(cur, res dbSnapshot) []string {
	seen := map[string]bool{}

	for _, s := range []dbSnapshot{cur, res} {
		for name := range s.tables {
			seen[name] = true
		}
	}

	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}

	slices.Sort(names)

	return names
}

// printReport prints the schema version of each side, then one line per table with both row counts and, under it, one
// line per timestamp or date column that has a value on either side.
func printReport(w io.Writer, cur, res dbSnapshot) {
	say(w, "schema version  current %d  restored %d", cur.version, res.version)

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "table\trows current\trows restored\tnewest current (UTC)\tnewest restored (UTC)")

	for _, name := range tableNames(cur, res) {
		c, r := cur.tables[name], res.tables[name]
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t\t\n", name, rowCount(c), rowCount(r))

		for _, col := range columnNames(c, r) {
			_, _ = fmt.Fprintf(tw, "  %s.%s\t\t\t%s\t%s\n", name, col, newestOf(c, col), newestOf(r, col))
		}
	}

	_ = tw.Flush()

	for _, name := range tableNames(cur, res) {
		switch {
		case res.tables[name] == nil:
			say(w, "table %s: only on current", name)
		case cur.tables[name] == nil:
			say(w, "table %s: only on restored", name)
		}
	}

	if differ := differingCounts(cur, res); len(differ) > 0 {
		say(w, "row counts differ: %s", strings.Join(differ, ", "))
	}
}

func rowCount(t *table) string {
	if t == nil {
		return "-"
	}

	return fmt.Sprint(t.rows)
}

// columnNames is the sorted timestamp or date columns of one table on either side that hold a value somewhere.
func columnNames(a, b *table) []string {
	var cols []string

	for _, t := range []*table{a, b} {
		if t == nil {
			continue
		}

		for c, v := range t.newest {
			if v != nil && !slices.Contains(cols, c) {
				cols = append(cols, c)
			}
		}
	}

	slices.Sort(cols)

	return cols
}

func newestOf(t *table, col string) string {
	if t == nil || t.newest[col] == nil {
		return "-"
	}

	return t.newest[col].UTC().Format(time.RFC3339)
}

// differingCounts names the tables on both sides whose row counts differ.
func differingCounts(cur, res dbSnapshot) []string {
	var out []string

	for _, name := range tableNames(cur, res) {
		if c, r := cur.tables[name], res.tables[name]; c != nil && r != nil && c.rows != r.rows {
			out = append(out, name)
		}
	}

	return out
}

// printSinceCounts prints the changes after T block: one line per kind, a count and never an id.
func printSinceCounts(w io.Writer, counts []kindCount) {
	say(w, "\nchanges after T (re-apply before resuming)")

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, c := range counts {
		_, _ = fmt.Fprintf(tw, "  %s\t%d\n", c.kind, c.n)
	}

	_ = tw.Flush()
	say(w, "")
}

// compare gives the verdict and its exit code: a different schema version first, then a different table set. Fewer
// rows or older timestamps on the restored side are not a difference (that is what a restore does).
func compare(cur, res dbSnapshot) (string, int) {
	if cur.version != res.version {
		return fmt.Sprintf("schema differs (current %d, restored %d)", cur.version, res.version), exitSchemaDiffers
	}

	var only []string

	for _, name := range tableNames(cur, res) {
		if (cur.tables[name] == nil) != (res.tables[name] == nil) {
			only = append(only, name)
		}
	}

	if len(only) > 0 {
		return "tables differ (" + strings.Join(only, ", ") + ")", exitTablesDiffer
	}

	return "match", exitOK
}
