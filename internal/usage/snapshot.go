package usage

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The daily snapshots (v1-47): two levels with no history of their own, written once a day into metrics_daily by the
// site-summary run and dated the UTC day they describe. Today's point is always live. v1-55 adds the two month-to-date
// spend rows (AWS from the configured budget, AI from ai_usage); no usage tab reads the spend: prefix, it is read by
// `admin spend-history`.
const (
	metricUnknownTermPct = "ops:unknown_term_pct"
	metricWaitlist       = "ops:waitlist"
	metricAWSMonthUSD    = "spend:aws_mtd_usd"
	metricAIMonthUSD     = "spend:ai_mtd_usd"
)

// SnapshotStore is what WriteSnapshots reads and writes. *store.Queries implements it.
type SnapshotStore interface {
	AdminParseUnknown(ctx context.Context) (store.AdminParseUnknownRow, error)
	UsageWaitlist(ctx context.Context, excluded []string) (int64, error)
	AiSpendMonthToDay(ctx context.Context, day pgtype.Date) (float64, error)
	SetDailyMetric(ctx context.Context, arg store.SetDailyMetricParams) error
}

// snapshots are the stored values of the two snapshot keys over both ranges and the first day each has one.
type snapshots struct {
	values map[string]byDay
	first  map[string]*time.Time
}

// SnapshotOptions are the inputs of the spend rows. AWSSpend reads the configured budget's month-to-date actual spend;
// nil means no budget is configured and no AWS row is written. Now is the run's clock: the budget only reports the
// current month, so a day in an earlier UTC month than Now gets no AWS row (a month's last AWS value is its
// second-to-last day).
type SnapshotOptions struct {
	AWSSpend func(context.Context) (float64, error)
	Now      time.Time
}

// takesAWS reports whether day's AWS row is written: a reader is set and day is not in an earlier UTC month than Now.
func (o SnapshotOptions) takesAWS(day time.Time) bool {
	if o.AWSSpend == nil {
		return false
	}

	d, n := day.UTC(), o.Now.UTC()

	return d.Year() > n.Year() || (d.Year() == n.Year() && d.Month() >= n.Month())
}

// WriteSnapshots sets the unknown-term share and the waitlist size, as they are now, as the value of day (the previous
// UTC day when the site-summary run calls it: the end-of-day value), and the two month-to-date spend rows (v1-55): the
// AI spend of day's UTC month up to the end of day, and the AWS budget's spend (see SnapshotOptions). A second call for
// the same day replaces the values. Each snapshot is tried even when another failed; the error names every metric that
// could not be written. The waitlist leaves out the excluded accounts (admins and test accounts), like every usage
// figure; if the list cannot be read, no waitlist snapshot is written for the day (nothing is counted without the
// list) and the error says so.
func WriteSnapshots(
	ctx context.Context, st SnapshotStore, day time.Time, excluded func(context.Context) ([]string, error),
	opts SnapshotOptions,
) error {
	date := pgDate(day.UTC().Truncate(24 * time.Hour))
	set := func(metric string, read func() (float64, error)) error {
		value, err := read()
		if err == nil {
			err = st.SetDailyMetric(ctx, store.SetDailyMetricParams{Day: date, Metric: metric, Value: value})
		}

		if err != nil {
			return fmt.Errorf("usage: snapshot %s: %w", metric, err)
		}

		return nil
	}

	errs := []error{
		set(metricUnknownTermPct, func() (float64, error) {
			p, err := st.AdminParseUnknown(ctx)

			return metrics.UnknownPct(p), err
		}),
		set(metricWaitlist, func() (float64, error) { return waitlistSize(ctx, st, excluded) }),
		set(metricAIMonthUSD, func() (float64, error) { return st.AiSpendMonthToDay(ctx, date) }),
	}

	if opts.takesAWS(day) {
		errs = append(errs, set(metricAWSMonthUSD, func() (float64, error) { return opts.AWSSpend(ctx) }))
	}

	return errors.Join(errs...)
}

// waitlistSize is the number of waitlisted accounts outside the excluded list.
func waitlistSize(
	ctx context.Context, st SnapshotStore, excluded func(context.Context) ([]string, error),
) (float64, error) {
	list, err := excluded(ctx)
	if err != nil {
		return 0, fmt.Errorf("the excluded accounts: %w", err)
	}

	if list == nil {
		list = []string{} // a NULL array would make the filter drop every account
	}

	n, err := st.UsageWaitlist(ctx, list)

	return float64(n), err
}

func (s *Service) snapshots(ctx context.Context, v view) (snapshots, error) {
	keys := []string{metricUnknownTermPct, metricWaitlist}

	values, err := s.counters(ctx, v, keys, nil)
	if err != nil {
		return snapshots{}, err
	}

	first, err := s.firstDays(ctx, keys...)
	if err != nil {
		return snapshots{}, err
	}

	return snapshots{values: values, first: first}, nil
}

// level is the series of one snapshot key: the stored days and today's point live. Every other day is null (before the
// first snapshot, or a day none was recorded): a missing snapshot is never shown as 0.
func (sn snapshots) level(w window, key string, live float64) Series {
	values := maps.Clone(sn.values[key])
	if values == nil {
		values = byDay{}
	}

	values[w.today.Format(dateLayout)] = live

	first := sn.first[key]
	if first == nil || first.After(w.today) {
		today := w.today
		first = &today
	}

	return figure{values: values, first: first, level: true, sparse: true}.series(w)
}
