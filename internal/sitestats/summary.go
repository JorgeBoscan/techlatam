package sitestats

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/hmac"
	crand "crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/platform/blobstore"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// topReferrers is how many referring hosts a day keeps by name; the rest are summed into site:ref:_other.
	topReferrers = 20
	// saltBytes is the size of the per-day random salt.
	saltBytes = 32
	// DefaultExpiryDays is the raw-log lifetime assumed by the local -dir mode; the deployed Lambda must be told.
	DefaultExpiryDays = 3
	// summarisedDays is how many past days Run summarises: D-1, and D-2 for late files (raw logs expire after 3 days).
	summarisedDays = 2

	// otherReferrers is the key of the summed-up tail. A host name cannot contain "_" (isDNSName), so no real host
	// can collide with it.
	otherReferrers = "_other"
)

// maxFileBytes caps one decompressed log file, so a damaged file cannot fill memory or time; a variable so a test can
// lower it.
var maxFileBytes int64 = 1 << 30

// ErrDayClosed is returned when a run would replace the stored totals of a day whose raw logs may be partly expired.
var ErrDayClosed = errors.New("sitestats: day is closed")

// randSource is where the per-day salt comes from; tests replace it to see how often and how much is drawn.
var randSource io.Reader = crand.Reader

// Config says where the day's files are and which host is the site itself.
type Config struct {
	// Prefix is the part of the key before {DistributionId}/{yyyy}/{MM}/{dd}/ ("" when the bucket holds only logs).
	Prefix string
	// SiteHost is the site's own host; a referrer from it is direct traffic.
	SiteHost string
	// ExpiryDays is how long the raw log files live (the bucket's lifecycle, SITE_LOGS_EXPIRY_DAYS). A day that old,
	// measured from its end, is closed: its files may be partly gone, so totals already stored are never replaced.
	// Zero or less means DefaultExpiryDays.
	ExpiryDays int
	// Snapshot, when set, is called by Run once after the day totals with the previous UTC day, to store that day's
	// end-of-day figures (v1-47). It reads and writes the database only; its error is logged and never fails the run.
	Snapshot func(ctx context.Context, day time.Time) error
	// Log is where a failed snapshot is reported; nil means slog.Default.
	Log *slog.Logger
}

// Totals is one day's summary: counts only, nothing that identifies a visitor.
type Totals struct {
	Day       time.Time
	Visits    int
	Uniques   int
	Pages     map[string]int
	Countries map[string]int
	Referrers map[string]int // the top hosts by visits, and "_other" for the rest
	// Files, Lines, Skipped and BadFiles are for the run log: the day's own files, data lines read, lines and files
	// not used (BadFiles counts the next day's partition too).
	Files, Lines, Skipped, BadFiles int
}

// accumulator counts one day. The salt and the visitor set live here and nowhere else; they are never logged or
// returned.
type accumulator struct {
	day      time.Time
	date     string
	siteHost string
	mac      hash.Hash
	seen     map[[sha256.Size]byte]struct{}
	values   []string
	t        Totals
}

// Beginner starts a transaction; *pgxpool.Pool is one.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// DayPartition is the path segment a day's files sit under: yyyy/MM/dd/.
func DayPartition(day time.Time) string { return day.UTC().Format("2006/01/02/") }

// Summarise reads the day's files and returns its totals. A line belongs to the day in its own date field, so the
// day's partition and the next one (late or midnight-straddling deliveries) are both read.
func Summarise(ctx context.Context, bs blobstore.BlobStore, cfg Config, day time.Time) (Totals, error) {
	day = day.UTC().Truncate(24 * time.Hour)
	keys, err := bs.List(ctx, cfg.Prefix)
	if err != nil {
		return Totals{}, fmt.Errorf("sitestats: list the logs: %w", err)
	}
	a, err := newAccumulator(day, cfg.SiteHost)
	if err != nil {
		return Totals{}, err
	}
	own, next := DayPartition(day), DayPartition(day.AddDate(0, 0, 1))
	for _, key := range keys {
		rel := "/" + strings.TrimPrefix(key, cfg.Prefix)
		isOwn := strings.Contains(rel, "/"+own)
		if !isOwn && !strings.Contains(rel, "/"+next) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return Totals{}, err
		}
		if err := a.readFile(ctx, bs, key, isOwn); err != nil {
			return Totals{}, err
		}
	}

	return a.totals(), nil
}

func newAccumulator(day time.Time, siteHost string) (*accumulator, error) {
	salt := make([]byte, saltBytes)
	if _, err := io.ReadFull(randSource, salt); err != nil {
		return nil, errors.New("sitestats: the random source failed") // never fall back to a fixed salt
	}

	return &accumulator{
		day: day, date: day.Format(time.DateOnly), siteHost: siteHost,
		mac:  hmac.New(sha256.New, salt),
		seen: map[[sha256.Size]byte]struct{}{},
		t:    Totals{Day: day, Pages: map[string]int{}, Countries: map[string]int{}, Referrers: map[string]int{}},
	}, nil
}

// readFile reads one gzip file. A file that is not valid gzip or has no usable header is skipped and counted; a read
// error of the store ends the run.
func (a *accumulator) readFile(ctx context.Context, bs blobstore.BlobStore, key string, own bool) error {
	rc, err := bs.Get(ctx, key)
	if err != nil {
		return fmt.Errorf("sitestats: read a log file: %w", err)
	}
	defer func() { _ = rc.Close() }()
	if own {
		a.t.Files++
	}
	zr, err := gzip.NewReader(rc)
	if err != nil {
		a.t.BadFiles++
		return nil
	}
	defer func() { _ = zr.Close() }()
	// One byte more than the cap is read, so reaching it (N == 0) means the file is larger than the cap.
	lr := &io.LimitedReader{R: zr, N: maxFileBytes + 1}
	err = a.readLines(bufio.NewReaderSize(lr, maxLineBytes))
	if lr.N == 0 {
		a.t.BadFiles++
		return nil
	}
	if err != nil {
		if errors.Is(err, gzip.ErrChecksum) || errors.Is(err, gzip.ErrHeader) || errors.Is(err, io.ErrUnexpectedEOF) {
			a.t.BadFiles++
			return nil
		}

		return fmt.Errorf("sitestats: read a log file: %w", err)
	}

	return nil
}

// readLines parses every line of one file against that file's #Fields header.
func (a *accumulator) readLines(r *bufio.Reader) error {
	var (
		cols    columns
		haveHdr bool
	)
	for {
		line, tooLong, err := readLine(r)
		if len(line) > 0 || tooLong {
			switch {
			case tooLong:
				a.t.Skipped++
			case strings.HasPrefix(line, "#Fields:"):
				cols, haveHdr = parseHeader(line)
			case strings.HasPrefix(line, "#"):
			default:
				a.t.Lines++
				a.line(cols, haveHdr, line)
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}

			return err
		}
	}
}

// readLine returns the next line without its newline. A line longer than the buffer is consumed whole and reported
// as tooLong with no content.
func readLine(r *bufio.Reader) (line string, tooLong bool, err error) {
	b, err := r.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		for errors.Is(err, bufio.ErrBufferFull) {
			_, err = r.ReadSlice('\n')
		}

		return "", true, err
	}

	return strings.TrimRight(string(b), "\r\n"), false, err
}

// line counts one data line.
func (a *accumulator) line(cols columns, haveHdr bool, line string) {
	if !haveHdr {
		a.t.Skipped++
		return
	}
	rec, ok := cols.parseLine(line, &a.values)
	if !ok {
		a.t.Skipped++
		return
	}
	if rec.Date != a.date || !rec.IsVisit() {
		return
	}
	a.t.Visits++
	a.t.Pages[PageGroup(rec.Path)]++
	a.t.Countries[CountryCode(rec.Country)]++
	if host := ReferrerHost(rec.Referer, a.siteHost); host != "" {
		a.t.Referrers[host]++
	}
	a.mac.Reset()
	_, _ = a.mac.Write([]byte(rec.IP + "\x00" + rec.UserAgent))
	var sum [sha256.Size]byte
	a.mac.Sum(sum[:0])
	a.seen[sum] = struct{}{}
}

// totals finishes the day: the set's size is the only thing kept of it, referrers are cut to the top hosts.
func (a *accumulator) totals() Totals {
	t := a.t
	t.Uniques = len(a.seen)
	t.Referrers = topHosts(t.Referrers)
	clear(a.seen)

	return t
}

// topHosts keeps the topReferrers hosts by visits (ties by name) and sums the rest into "_other".
func topHosts(all map[string]int) map[string]int {
	hosts := make([]string, 0, len(all))
	for h := range all {
		hosts = append(hosts, h)
	}
	slices.SortFunc(hosts, func(x, y string) int {
		if all[x] != all[y] {
			return all[y] - all[x]
		}

		return strings.Compare(x, y)
	})
	out := map[string]int{}
	for i, h := range hosts {
		if i < topReferrers {
			out[h] = all[h]
		} else {
			out[otherReferrers] += all[h]
		}
	}

	return out
}

// Metrics is the day's rows for metrics_daily, keyed as in research R7.
func (t Totals) Metrics() map[string]int64 {
	m := map[string]int64{"site:visits": int64(t.Visits), "site:uniques": int64(t.Uniques)}
	for k, v := range t.Pages {
		m["site:page:"+k] = int64(v)
	}
	for k, v := range t.Countries {
		m["site:country:"+k] = int64(v)
	}
	for k, v := range t.Referrers {
		m["site:ref:"+k] = int64(v)
	}

	return m
}

// Write replaces the day's site:* rows with t's in one transaction, so running a day again never doubles it. For a
// closed day that already has site:* rows it writes nothing and returns ErrDayClosed.
func Write(ctx context.Context, db Beginner, t Totals, closed bool) (err error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return errors.New("sitestats: could not start the transaction")
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()
	q := store.New(tx)
	day := pgtype.Date{Time: t.Day, Valid: true}
	if closed {
		var has bool
		if has, err = q.SiteMetricsExistForDay(ctx, day); err != nil {
			return fmt.Errorf("sitestats: check the day: %w", err)
		}
		if has {
			err = fmt.Errorf("%w: %s already has totals and its raw logs may be partly expired", ErrDayClosed,
				t.Day.Format(time.DateOnly))
			return err
		}
	}
	if err = q.DeleteSiteMetricsForDay(ctx, day); err != nil {
		return fmt.Errorf("sitestats: clear the day: %w", err)
	}
	m := t.Metrics()
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	values := make([]int64, len(keys))
	for i, k := range keys {
		values[i] = m[k]
	}
	if err = q.InsertSiteMetrics(
		ctx,
		store.InsertSiteMetricsParams{Day: day, Metrics: keys, Values: values},
	); err != nil {
		return fmt.Errorf("sitestats: store the day: %w", err)
	}

	return tx.Commit(ctx)
}

// Run summarises D-1 and D-2 relative to today and stores each day that had files (a day with none writes nothing
// and is not an error). It returns each summarised day's totals for the run log. After them it takes the daily
// snapshot (Config.Snapshot) for D-1, whether or not the summaries worked.
func Run(ctx context.Context, bs blobstore.BlobStore, cfg Config, db Beginner, today time.Time) ([]Totals, error) {
	var (
		out  []Totals
		errs []error
	)
	now := today
	today = today.UTC().Truncate(24 * time.Hour)
	for i := 1; i <= summarisedDays; i++ {
		t, err := SummariseAndWrite(ctx, bs, cfg, db, today.AddDate(0, 0, -i), now)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out = append(out, t)
	}
	cfg.snapshot(ctx, today.AddDate(0, 0, -1))

	return out, errors.Join(errs...)
}

// snapshot stores the previous UTC day's end-of-day figures. It runs whatever the log summaries did, and a failure is
// logged, never returned: the site summary's own result does not depend on it.
func (c Config) snapshot(ctx context.Context, day time.Time) {
	if c.Snapshot == nil {
		return
	}
	if err := c.Snapshot(ctx, day); err != nil {
		log := c.Log
		if log == nil {
			log = slog.Default()
		}
		log.ErrorContext(ctx, "sitestats: daily snapshot failed", "day", day.Format(time.DateOnly), "err", err)
	}
}

// SummariseAndWrite does one day: summarise, then store unless the day had no files. now is the run's clock; a closed
// day (see Config.ExpiryDays) that already has totals is refused with ErrDayClosed and nothing is written.
func SummariseAndWrite(
	ctx context.Context, bs blobstore.BlobStore, cfg Config, db Beginner, day, now time.Time,
) (Totals, error) {
	t, err := Summarise(ctx, bs, cfg, day)
	if err != nil || t.Files == 0 {
		return t, err
	}

	return t, Write(ctx, db, t, cfg.closed(day, now))
}

// closed reports whether the day is at least ExpiryDays old at now, counted from the day's end: its raw files may be
// partly gone, so a re-summary could only be smaller than what is stored.
func (c Config) closed(day, now time.Time) bool {
	days := c.ExpiryDays
	if days <= 0 {
		days = DefaultExpiryDays
	}

	return !now.Before(day.UTC().Truncate(24*time.Hour).AddDate(0, 0, 1+days))
}
