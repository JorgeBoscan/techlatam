package cvstats

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/kcut"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// TabCVStatistics is the tab written in the audit row of a view.
const TabCVStatistics = "cv_statistics"

// The group dimensions the store returns, and the keys of the tailored dimension.
const (
	dimAll      = "all"
	dimTailored = "tailored"
	dimSkill    = "skill"
	dimRole     = "role"

	keyAll         = "all"
	keyTailored    = "tailored"
	keyNotTailored = "not_tailored"
)

// The reasons a row shows its people but not its job figures.
const (
	ReasonDominated = "dominated" // one person makes up more than the share of the row's applications
	ReasonPaired    = "paired"    // the other tailored row hides its job figures
)

// Jobs is one window's job figures. Hidden as a whole (counts {lt: k}, no rates) when the window has fewer than k
// applicants or one person makes up too much of its applications. The applicant count itself is never sent.
type Jobs struct {
	Applied       usage.Cell `json:"applied"`
	Interview     usage.Cell `json:"interview"`
	Offer         usage.Cell `json:"offer"`
	InterviewRate *float64   `json:"interview_rate,omitempty"`
	OfferRate     *float64   `json:"offer_rate,omitempty"`
}

// Row is one group: a tailored row, a skill or a role × seniority. People is cut at k; Applied and the rates are
// hidden when the row's job figures are, and HiddenReason says why when its people are shown.
type Row struct {
	Key           string     `json:"key"`
	People        usage.Cell `json:"people"`
	Applied       usage.Cell `json:"applied"`
	InterviewRate *float64   `json:"interview_rate,omitempty"`
	OfferRate     *float64   `json:"offer_rate,omitempty"`
	HiddenReason  string     `json:"hidden_reason,omitempty"`
}

// Statistics is the response of GET /v1/admin/usage/cv-statistics.
type Statistics struct {
	GeneratedAt             time.Time  `json:"generated_at"`
	Days                    int        `json:"days"`
	MinGroup                int        `json:"min_group"`
	ConsentingUsers         usage.Cell `json:"consenting_users"`
	PreviousConsentingUsers usage.Cell `json:"previous_consenting_users"`
	Users                   int        `json:"users"`
	Current                 Jobs       `json:"current"`
	Previous                Jobs       `json:"previous"`
	Tailored                Row        `json:"tailored"`
	NotTailored             Row        `json:"not_tailored"`
	BySkill                 []Row      `json:"by_skill"`
	ByRoleSeniority         []Row      `json:"by_role_seniority"`
}

// Query is what one computation is asked: the excluded accounts, the two limits and the range ending at Now.
type Query struct {
	Excluded []string
	K        int // fewest people a figure may cover; never below the settings' floor of 20
	MaxShare int // most one person may make up of a group's applications, in percent; never above 50
	Days     int
	Now      time.Time
}

// Report is what the admin endpoint serves. The range is checked, and then the audit row of the view is written before
// any figure is read (an unaudited view is not allowed, ARCHITECTURE §16).
func (s *Service) Report(ctx context.Context, admin uuid.UUID, days int) (Statistics, error) {
	if !slices.Contains(usage.Ranges, days) {
		return Statistics{}, usage.ErrInvalidRange
	}

	if err := usage.AuditView(
		ctx,
		s.cfg.Store,
		admin,
		map[string]any{"tab": TabCVStatistics, "days": days},
	); err != nil {
		return Statistics{}, err
	}

	excluded, err := s.cfg.Excluded(ctx)
	if err != nil {
		return Statistics{}, fmt.Errorf("cvstats: the excluded accounts: %w", err)
	}

	return s.Compute(ctx, Query{
		Excluded: excluded, K: s.cfg.MinGroup(ctx), MaxShare: s.cfg.MaxPersonShare(ctx), Days: days,
		Now: s.cfg.Now().UTC(),
	})
}

// Compute counts the people whose latest consent is a grant, leaving out the excluded accounts, over the window ending
// now and the one before it, and applies every privacy rule. Only counts leave this package: the people are numbers
// that live and die inside it.
func (s *Service) Compute(ctx context.Context, q Query) (Statistics, error) {
	r := rules{
		k:        max(q.K, settings.MinCVStatisticsGroup),
		maxShare: min(max(q.MaxShare, 1), settings.MaxCVStatisticsPersonShare),
	}

	if q.Excluded == nil {
		q.Excluded = []string{} // a NULL array would make every "NOT (email = ANY(..))" filter drop every account
	}

	families, levels, err := s.cfg.Vocabulary(ctx)
	if err != nil {
		return Statistics{}, fmt.Errorf("cvstats: the vocabulary: %w", err)
	}

	span := time.Duration(q.Days) * 24 * time.Hour
	start := q.Now.Add(-span)

	// Free text never becomes a group: only the active set's role families and seniority levels are counted.
	current, err := s.window(ctx, q.Excluded, start, q.Now, families, levels)
	if err != nil {
		return Statistics{}, err
	}

	previous, err := s.window(ctx, q.Excluded, start.Add(-span), start, families, levels)
	if err != nil {
		return Statistics{}, err
	}

	stats := Statistics{GeneratedAt: q.Now, Days: q.Days, MinGroup: r.k}
	if err := s.people(ctx, &stats, q, start, r); err != nil {
		return Statistics{}, err
	}

	stats.Current, stats.Previous = r.jobs(current), r.jobs(previous)
	stats.Tailored, stats.NotTailored, stats.BySkill, stats.ByRoleSeniority = r.tables(current)

	return stats, nil
}

// people fills the stocks: the consenting people now and at the window's start, and the signed-up users.
func (s *Service) people(ctx context.Context, stats *Statistics, q Query, start time.Time, r rules) error {
	now, err := s.cfg.Store.CVStatisticsConsentingAt(ctx, store.CVStatisticsConsentingAtParams{Excluded: q.Excluded})
	if err != nil {
		return fmt.Errorf("cvstats: counting the consenting users: %w", err)
	}

	then, err := s.cfg.Store.CVStatisticsConsentingAt(ctx, store.CVStatisticsConsentingAtParams{
		Excluded: q.Excluded, At: pgtype.Timestamptz{Time: start, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("cvstats: counting the consenting users at the start: %w", err)
	}

	users, err := s.cfg.Store.CVStatisticsUsers(ctx, q.Excluded)
	if err != nil {
		return fmt.Errorf("cvstats: counting the users: %w", err)
	}

	stats.Users = int(users)
	stats.ConsentingUsers = kcut.Of(int(now), r.k)
	stats.PreviousConsentingUsers = r.previousPeople(int(now), int(then))

	return nil
}

// lowered is the list in lower case and never nil (a NULL array would match nothing, but say so).
func lowered(list []string) []string {
	out := make([]string, len(list))
	for i, v := range list {
		out[i] = strings.ToLower(strings.TrimSpace(v))
	}

	return out
}
