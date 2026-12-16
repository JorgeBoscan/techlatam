package usage

import (
	"context"
	"errors"
	"slices"

	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// ActiveSettings is the active settings set; *settings.AuthSource implements it.
type ActiveSettings interface {
	ActiveSet(ctx context.Context) (*settings.Set, error)
}

// ExcludedFrom is the list of accounts the figures leave out: the active set's admin_emails and
// metrics_excluded_emails, plus extra (the fixed dev admin in dev mode). With no active set the list is the extras
// alone (so is a nil src); a set that cannot be read is an error, so nothing is counted or shown without the list.
func ExcludedFrom(src ActiveSettings, extra ...string) func(ctx context.Context) ([]string, error) {
	return func(ctx context.Context) ([]string, error) {
		if src == nil {
			return slices.Clone(extra), nil
		}

		set, err := src.ActiveSet(ctx)

		switch {
		case errors.Is(err, settings.ErrNoActiveSet):
			return slices.Clone(extra), nil
		case err != nil:
			return nil, err
		default:
			return slices.Concat(set.ExcludedEmails(), extra), nil
		}
	}
}

// MinGroupFrom is the small-group threshold of the active set; 5 when there is none or it cannot be read.
func MinGroupFrom(src ActiveSettings) func(ctx context.Context) int {
	return func(ctx context.Context) int {
		set, err := src.ActiveSet(ctx)
		if err != nil {
			return defaultMinGroup
		}

		return set.MinGroup()
	}
}
