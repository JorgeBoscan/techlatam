// Package fx reads the European Central Bank's daily euro reference rates, stores them in fx_rates as units of each
// currency per 1 US dollar, and converts salaries with the latest stored rates. The rates are public data with no user
// link; a conversion is computed per request and never stored.
//
// The ECB file is the one outbound request of exception (9) in AGENTS.md: one configured address, a read-only GET,
// no redirect followed, a size cap and a time limit, made only by the scheduled ingest run (or cmd/fx locally).
package fx

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Limits of the fetch and of the file (NFR-001).
const (
	// Timeout is how long one fetch may take.
	Timeout = 10 * time.Second
	// MaxBody is the largest file read; the real one is about 1.5 KiB.
	MaxBody = 64 << 10
	// MaxRows is the most currencies one file may hold.
	MaxRows = 64

	userAgent = "techlatam-fx/1"
	usd, eur  = "USD", "EUR"
)

var codePattern = regexp.MustCompile(`^[A-Z]{3}$`)

type cube struct {
	Currency string `xml:"currency,attr"`
	Rate     string `xml:"rate,attr"`
}

type file struct {
	Days []struct {
		Time  string `xml:"time,attr"`
		Cubes []cube `xml:"Cube"`
	} `xml:"Cube>Cube"`
}

// Rates are the latest stored rates: Date is the ECB rate date and PerUSD the units of each currency per 1 US dollar.
// The zero value has no rates, so every conversion fails.
type Rates struct {
	Date   time.Time
	PerUSD map[string]float64
}

// Convert turns an amount of one currency into another. ok is false when either currency has no rate.
func (r Rates) Convert(amount float64, from, to string) (float64, bool) {
	f, okFrom := r.PerUSD[strings.ToUpper(strings.TrimSpace(from))]
	t, okTo := r.PerUSD[strings.ToUpper(strings.TrimSpace(to))]

	if !okFrom || !okTo {
		return 0, false
	}

	return amount / f * t, true
}

// readDay decodes the file's one dated block and checks its date and size.
func readDay(r io.Reader, now time.Time) (time.Time, []cube, error) {
	var f file
	if err := xml.NewDecoder(r).Decode(&f); err != nil {
		return time.Time{}, nil, errors.New("fx: the file is not the ECB reference format")
	}

	if len(f.Days) != 1 {
		return time.Time{}, nil, errors.New("fx: the file must hold exactly one date")
	}

	date, err := time.Parse(time.DateOnly, f.Days[0].Time)
	if err != nil || date.After(now.UTC().Truncate(24*time.Hour)) {
		return time.Time{}, nil, errors.New("fx: the file's date is invalid or in the future")
	}

	if len(f.Days[0].Cubes) > MaxRows {
		return time.Time{}, nil, errors.New("fx: the file has too many rows")
	}

	return date, f.Days[0].Cubes, nil
}

// Parse reads the ECB daily file: euro-based rates become units per 1 US dollar, with USD = 1 and EUR added. It
// refuses a file with no USD row, a code that is not three capital letters, a rate that is not finite and above zero,
// a repeated code, an EUR row, more than MaxRows rows, or a date after now.
func Parse(r io.Reader, now time.Time) (time.Time, map[string]float64, error) {
	date, cubes, err := readDay(r, now)
	if err != nil {
		return time.Time{}, nil, err
	}

	perEUR := make(map[string]float64, len(cubes)+1)

	for _, c := range cubes {
		v, ok := validRate(c.Currency, c.Rate)
		if _, dup := perEUR[c.Currency]; !ok || dup {
			return time.Time{}, nil, errors.New("fx: the file has an invalid row")
		}

		perEUR[c.Currency] = v
	}

	base, ok := perEUR[usd]
	if !ok {
		return time.Time{}, nil, errors.New("fx: the file has no USD row")
	}

	out := make(map[string]float64, len(perEUR)+1)
	for code, v := range perEUR {
		out[code] = v / base
	}

	out[usd], out[eur] = 1, 1/base

	return date, out, nil
}

// validRate reads one row: a code of three capital letters (EUR is the base and never a row) and a finite rate above
// zero.
func validRate(code, rate string) (float64, bool) {
	v, err := strconv.ParseFloat(rate, 64)
	ok := err == nil && codePattern.MatchString(code) && code != eur && !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0

	return v, ok
}

// NewClient is the client of the scheduled fetch: a 10 second limit for the whole request.
func NewClient() *http.Client { return &http.Client{Timeout: Timeout} }

// Fetch makes the one GET: no redirect is followed (a 3xx is an error), the body is capped at MaxBody and any status
// but 200 is an error. The address comes only from configuration. The returned reader holds the whole body.
func Fetch(ctx context.Context, c *http.Client, url string) (io.Reader, error) {
	c2 := *c
	c2.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, errors.New("fx: the source address is not usable")
	}

	req.Header.Set("User-Agent", userAgent)

	resp, err := c2.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fx: request failed: %w", errors.Unwrap(err))
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fx: unexpected status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBody+1))
	if err != nil {
		return nil, errors.New("fx: reading the body failed")
	}

	if len(body) > MaxBody {
		return nil, errors.New("fx: the body is over the size limit")
	}

	return strings.NewReader(string(body)), nil
}

// Refresh fetches the file at url, parses it and stores all of its date's rows in one transaction. Nothing is stored
// when any step fails.
func Refresh(ctx context.Context, url string, pool *pgxpool.Pool, now time.Time) error {
	body, err := Fetch(ctx, NewClient(), url)
	if err != nil {
		return err
	}

	date, rates, err := Parse(body, now)
	if err != nil {
		return err
	}

	return save(ctx, pool, date, rates)
}

func save(ctx context.Context, pool *pgxpool.Pool, date time.Time, rates map[string]float64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return errors.New("fx: storing the rates failed")
	}

	defer func() { _ = tx.Rollback(ctx) }()

	q := store.New(pool).WithTx(tx)

	for code, v := range rates {
		err = q.UpsertFxRate(ctx, store.UpsertFxRateParams{
			Date: pgtype.Date{Time: date, Valid: true}, Currency: code, UsdRate: v,
		})
		if err != nil {
			return errors.New("fx: storing the rates failed")
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return errors.New("fx: storing the rates failed")
	}

	return nil
}

// LoadRates reads the newest stored rates. They are unusable (false) when there are none, when maxAgeDays is not
// above zero (the scoring data does not say how old a rate may be, so nothing is converted), when they are older than
// maxAgeDays, or when the read fails.
func LoadRates(ctx context.Context, q *store.Queries, now time.Time, maxAgeDays int) (Rates, bool) {
	if maxAgeDays <= 0 {
		return Rates{}, false
	}

	rows, err := q.LatestFxRates(ctx)
	if err != nil {
		slog.WarnContext(ctx, "fx: reading the stored rates failed", "error_type", fmt.Sprintf("%T", err))

		return Rates{}, false
	}

	if len(rows) == 0 {
		return Rates{}, false
	}

	r := Rates{Date: rows[0].Date.Time, PerUSD: make(map[string]float64, len(rows))}
	for _, row := range rows {
		r.PerUSD[row.Currency] = row.UsdRate
	}

	if now.UTC().Truncate(24*time.Hour).Sub(r.Date) > time.Duration(maxAgeDays)*24*time.Hour {
		return Rates{}, false
	}

	return r, true
}
