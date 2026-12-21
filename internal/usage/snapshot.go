package usage

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The daily snapshots (v1-47): two levels with no history of their own, written once a day into metrics_daily by the
// site-summary run and dated the UTC day they describe. Today's point is always live.
const (
	metricUnknownTermPct = "ops:unknown_term_pct"
	metricWaitlist       = "ops:waitlist"
)

// SnapshotStore is what WriteSnapshots reads and writes. *store.Queries implements it.
type SnapshotStore interface {
	AdminParseUnknown(ctx context.Context) (store.AdminParseUnknownRow, error)
	UsageWaitlist(ctx context.Context, excluded []string) (int64, error)
	SetDailyMetric(ctx context.Context, arg store.SetDailyMetricParams) error
}

// snapshots are the stored values of the two snapshot keys over both ranges and the first day each has one.
type snapshots struct {
	values map[string]byDay
	first  map[string]*time.Time
}

// WriteSnapshots sets the unknown-term share and the waitlist size, as they are now, as the value of day (the previous
// UTC day when the site-summary run calls it: the end-of-day value). A second call for the same day replaces the
// values. Each snapshot is tried even when the other failed; the error names every metric that could not be written.
// The waitlist leaves out the excluded accounts (admins and test accounts), like every usage figure; if the list cannot
// be read, no waitlist snapshot is written for the day (nothing is counted without the list) and the error says so.
func WriteSnapshots(
	ctx context.Context, st SnapshotStore, day time.Time, excluded func(context.Context) ([]string, error),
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

	return errors.Join(
		set(metricUnknownTermPct, func() (float64, error) {
			p, err := st.AdminParseUnknown(ctx)

			return metrics.UnknownPct(p), err
		}),
		set(metricWaitlist, func() (float64, error) {
			list, err := excluded(ctx)
			if err != nil {
				return 0, fmt.Errorf("the excluded accounts: %w", err)
			}

			if list == nil {
				list = []string{} // a NULL array would make the filter drop every account
			}

			n, err := st.UsageWaitlist(ctx, list)

			return float64(n), err
		}),
	)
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
