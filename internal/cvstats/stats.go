package cvstats

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// TabCVStatistics is the tab written in the audit row of a view.
const TabCVStatistics = "cv_statistics"

// The group dimensions the store returns, and the two keys of the tailored dimension.
const (
	dimApplicant  = "applicant"
	dimSkill      = "skill"
	dimRoleFamily = "role_family"
	dimSeniority  = "seniority"
	dimTailored   = "tailored"

	keyTailored    = "tailored"
	keyNotTailored = "not_tailored"
)

// Group is one group of people. A group under the minimum shows {lt: k} and no rates.
type Group struct {
	Key           string     `json:"key"`
	People        usage.Cell `json:"people"`
	InterviewRate *float64   `json:"interview_rate,omitempty"`
	OfferRate     *float64   `json:"offer_rate,omitempty"`
}

// Statistics is the response of GET /v1/admin/usage/cv-statistics.
type Statistics struct {
	GeneratedAt     time.Time  `json:"generated_at"`
	MinGroup        int        `json:"min_group"`
	ConsentingUsers usage.Cell `json:"consenting_users"`
	Applicants      usage.Cell `json:"applicants"`
	BySkill         []Group    `json:"by_skill"`
	ByRoleFamily    []Group    `json:"by_role_family"`
	BySeniority     []Group    `json:"by_seniority"`
	Tailored        Group      `json:"tailored"`
	NotTailored     Group      `json:"not_tailored"`
}

// counts is one group as the store counted it: people, and how many of them interviewed or got an offer.
type counts struct{ people, interviewed, offered int }

// Report is what the admin endpoint serves. The audit row of the view is written first, and a failed audit refuses the
// view before any figure is read (an unaudited view is not allowed, ARCHITECTURE §16).
func (s *Service) Report(ctx context.Context, admin uuid.UUID) (Statistics, error) {
	if err := usage.AuditView(ctx, s.cfg.Store, admin, map[string]any{"tab": TabCVStatistics}); err != nil {
		return Statistics{}, err
	}

	excluded, err := s.cfg.Excluded(ctx)
	if err != nil {
		return Statistics{}, fmt.Errorf("cvstats: the excluded accounts: %w", err)
	}

	return s.Compute(ctx, excluded, s.cfg.MinGroup(ctx), s.cfg.Now().UTC())
}

// Compute counts the people whose latest consent is a grant, leaving out the excluded accounts, and cuts every count
// under k. k is never below the settings' floor of 20.
func (s *Service) Compute(ctx context.Context, excluded []string, k int, now time.Time) (Statistics, error) {
	k = max(k, settings.MinCVStatisticsGroup)

	if excluded == nil {
		excluded = []string{} // a NULL array would make every "NOT (email = ANY(..))" filter drop every account
	}

	consenting, err := s.cfg.Store.CVStatisticsConsentingUsers(ctx, excluded)
	if err != nil {
		return Statistics{}, fmt.Errorf("cvstats: counting the consenting users: %w", err)
	}

	families, levels, err := s.cfg.Vocabulary(ctx)
	if err != nil {
		return Statistics{}, fmt.Errorf("cvstats: the vocabulary: %w", err)
	}

	// Free text never becomes a group: only the active set's role families and seniority levels are counted.
	rows, err := s.cfg.Store.CVStatisticsGroups(ctx, store.CVStatisticsGroupsParams{
		Excluded: excluded, Families: lowered(families), Levels: lowered(levels),
	})
	if err != nil {
		return Statistics{}, fmt.Errorf("cvstats: counting the groups: %w", err)
	}

	byDim := map[string]map[string]counts{}

	for _, r := range rows {
		if byDim[r.Dimension] == nil {
			byDim[r.Dimension] = map[string]counts{}
		}

		byDim[r.Dimension][r.Key] = counts{int(r.People), int(r.Interviewed), int(r.Offered)}
	}

	return Statistics{
		GeneratedAt:     now,
		MinGroup:        k,
		ConsentingUsers: cut(int(consenting), k),
		Applicants:      cut(byDim[dimApplicant]["all"].people, k),
		BySkill:         listed(byDim[dimSkill], k, true),
		ByRoleFamily:    listed(byDim[dimRoleFamily], k, false),
		BySeniority:     listed(byDim[dimSeniority], k, false),
		Tailored:        group(keyTailored, byDim[dimTailored][keyTailored], k),
		NotTailored:     group(keyNotTailored, byDim[dimTailored][keyNotTailored], k),
	}, nil
}

// lowered is the list in lower case and never nil (a NULL array would match nothing, but say so).
func lowered(list []string) []string {
	out := make([]string, len(list))
	for i, v := range list {
		out[i] = strings.ToLower(strings.TrimSpace(v))
	}

	return out
}

// cut is the one place a count is compared with k: under it the count is hidden as {lt: k}.
func cut(n, k int) usage.Cell {
	if n < k {
		return usage.Cell{Lt: k}
	}

	return usage.Cell{N: n}
}

// group is one group's figures: the rates only when the people are not cut.
func group(key string, c counts, k int) Group {
	g := Group{Key: key, People: cut(c.people, k)}
	if g.People.Lt > 0 {
		return g
	}

	interview, offer := rate(c.interviewed, c.people), rate(c.offered, c.people)
	g.InterviewRate, g.OfferRate = &interview, &offer

	return g
}

// rate is n over of, rounded to three decimals.
func rate(n, of int) float64 { return math.Round(float64(n)/float64(of)*1000) / 1000 }

// listed is the groups of one dimension. Skills are free text, and role families and seniority may hold a stored
// value outside the taxonomy, so a group under k is left out altogether (its name alone would say that someone with it
// consented). Skills sort by people (most first) then
// key, the others by key.
func listed(m map[string]counts, k int, byPeople bool) []Group {
	out := make([]Group, 0, len(m))

	for key, c := range m {
		if g := group(key, c, k); g.People.Lt == 0 {
			out = append(out, g)
		}
	}

	slices.SortFunc(out, func(a, b Group) int {
		if byPeople && a.People.N != b.People.N {
			return b.People.N - a.People.N
		}

		return strings.Compare(a.Key, b.Key)
	})

	return out
}
