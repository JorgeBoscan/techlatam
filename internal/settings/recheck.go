package settings

// Re-check of the stored jobs when a set becomes active (FR-016, FR-022,
// NFR-001). It runs inside the activation transaction and reads the database
// only: the excerpt, the work mode and the countries a job was stored with.
// Place and parsing settings wait for the next collection run; the full job
// text is never stored, so a description keyword is judged on the excerpt.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// recheckPage is how many open jobs one query reads and one statement writes.
const recheckPage = 1000

// storedReason is the skip_reason document of a job: the reason, and the set
// that judged it.
type storedReason struct {
	Reason
	SetID string `json:"settings_set_id"`
}

// pageWrites is what one page of verdicts comes to: the jobs to skip with
// their documents, the jobs to clear, and the jobs whose verdict stays.
type pageWrites struct {
	skipIDs, clearIDs, keepIDs []pgtype.UUID
	reasons                    [][]byte
	skipped, unskipped         int
}

// Recheck judges every open stored job again by the skip settings of set (id
// setID) and writes the verdicts, in tx. It counts the jobs that went from not
// skipped to skipped and back, and names the exclude_job_ids that match no
// stored job. now is the caller's clock reading, for max_age_days.
func Recheck(ctx context.Context, tx pgx.Tx, set *Set, setID pgtype.UUID, now time.Time) (RecheckResult, error) {
	q := store.New(tx)
	var res RecheckResult
	after := pgtype.UUID{Valid: true} // the nil uuid sorts before every id
	for {
		rows, err := q.ListOpenJobsForRecheck(
			ctx,
			store.ListOpenJobsForRecheckParams{AfterID: after, PageSize: recheckPage},
		)
		if err != nil {
			return res, fmt.Errorf("settings: re-check: reading the open jobs: %w", err)
		}
		if len(rows) == 0 {
			break
		}
		skipped, unskipped, err := recheckPageOf(ctx, q, set, setID, now, rows)
		if err != nil {
			return res, err
		}
		res.JobsSkipped, res.JobsUnskipped = res.JobsSkipped+skipped, res.JobsUnskipped+unskipped
		after = rows[len(rows)-1].ID
	}
	unused, err := unusedJobIDs(ctx, q, set)
	if err != nil {
		return res, err
	}
	res.UnusedJobIDs = unused
	return res, nil
}

func recheckPageOf(
	ctx context.Context,
	q *store.Queries,
	set *Set,
	setID pgtype.UUID,
	now time.Time,
	rows []store.ListOpenJobsForRecheckRow,
) (skipped, unskipped int, err error) {
	var w pageWrites
	for _, r := range rows {
		reason, ok, err := judgeStored(set, r, now)
		if err != nil {
			return 0, 0, err
		}
		if !ok { // the job's site has no entry in this set: nothing to judge it by
			continue
		}
		w.add(r, reason, setID)
	}
	if err := w.write(ctx, q, setID); err != nil {
		return 0, 0, err
	}
	return w.skipped, w.unskipped, nil
}

// judgeStored judges one stored job by its effective settings. ok is false when
// the set has no entry for the job's site.
func judgeStored(set *Set, r store.ListOpenJobsForRecheckRow, now time.Time) (reason *Reason, ok bool, err error) {
	eff, resolveErr := set.Resolve(r.Source, r.CompanyKey)
	if resolveErr != nil {
		return nil, false, nil //nolint:nilerr // a site with no entry has no settings to judge by, not a failure
	}
	var countries []string
	if len(r.Countries) > 0 {
		if err := json.Unmarshal(r.Countries, &countries); err != nil {
			return nil, false, fmt.Errorf("settings: re-check: the stored countries of a job cannot be read")
		}
	}
	mode := r.WorkMode
	if mode == "unknown" {
		mode = ""
	}
	return eff.Skip(SkipInput{
		ExternalID: r.ExternalID, Title: r.Title, Description: r.Excerpt, Department: r.Department,
		Language: r.Language, PostedAt: r.PostedAt.Time, WorkMode: mode, Countries: countries,
	}, now), true, nil
}

// add sorts one job's new verdict into what the page writes.
func (w *pageWrites) add(r store.ListOpenJobsForRecheckRow, now *Reason, setID pgtype.UUID) {
	var before *Reason
	if len(r.SkipReason) > 0 {
		var s storedReason
		if json.Unmarshal(r.SkipReason, &s) == nil {
			before = &s.Reason
		}
	}
	switch {
	case now == nil && before == nil:
		w.keepIDs = append(w.keepIDs, r.ID)
	case now == nil:
		w.clearIDs, w.unskipped = append(w.clearIDs, r.ID), w.unskipped+1
	case before != nil && *before == *now:
		w.keepIDs = append(w.keepIDs, r.ID)
	default:
		doc, _ := json.Marshal(storedReason{Reason: *now, SetID: setID.String()}) // plain strings: cannot fail
		w.skipIDs, w.reasons = append(w.skipIDs, r.ID), append(w.reasons, doc)
		if before == nil {
			w.skipped++
		}
	}
}

func (w *pageWrites) write(ctx context.Context, q *store.Queries, setID pgtype.UUID) error {
	if len(w.skipIDs) > 0 {
		err := q.SetJobSkipReasons(
			ctx,
			store.SetJobSkipReasonsParams{SettingsSetID: setID, Ids: w.skipIDs, Reasons: w.reasons},
		)
		if err != nil {
			return fmt.Errorf("settings: re-check: writing the skipped jobs: %w", err)
		}
	}
	if len(w.clearIDs) > 0 {
		if err := q.ClearJobSkipReasons(
			ctx,
			store.ClearJobSkipReasonsParams{SettingsSetID: setID, Ids: w.clearIDs},
		); err != nil {
			return fmt.Errorf("settings: re-check: clearing the jobs: %w", err)
		}
	}
	if len(w.keepIDs) > 0 {
		if err := q.StampJobsSettingsSet(
			ctx,
			store.StampJobsSettingsSetParams{SettingsSetID: setID, Ids: w.keepIDs},
		); err != nil {
			return fmt.Errorf("settings: re-check: stamping the jobs: %w", err)
		}
	}
	return nil
}

// unusedJobIDs lists every exclude_job_ids value, at any layer, that names no
// stored job of its job site, as "site:id", sorted. A global id is tried on
// every site, a job-site id on its site, a company's on the sites it matches.
func unusedJobIDs(ctx context.Context, q *store.Queries, set *Set) ([]string, error) {
	perSite := excludedIDsBySite(set)
	unused := []string{}
	for _, site := range slices.Sorted(maps.Keys(perSite)) {
		ids := slices.Sorted(maps.Keys(perSite[site]))
		found, err := q.ListStoredExternalIDs(ctx, store.ListStoredExternalIDsParams{Source: site, ExternalIds: ids})
		if err != nil {
			return nil, fmt.Errorf("settings: re-check: looking for the excluded job ids: %w", err)
		}
		have := map[string]bool{}
		for _, f := range found {
			have[f.String] = true
		}
		for _, id := range ids {
			if !have[id] {
				unused = append(unused, site+":"+id)
			}
		}
	}

	return unused, nil
}

// excludedIDsBySite is every exclude_job_ids and add_exclude_job_ids value, per job site it applies to.
func excludedIDsBySite(set *Set) map[string]map[string]bool {
	perSite := map[string]map[string]bool{}
	add := func(site string, a Attrs) {
		for _, list := range []*[]string{a.ExcludeJobIDs, a.AddExcludeJobIDs} {
			if list == nil {
				continue
			}
			if perSite[site] == nil {
				perSite[site] = map[string]bool{}
			}
			for _, id := range *list {
				perSite[site][id] = true
			}
		}
	}
	for site, s := range set.Sites {
		add(site, set.Global.Defaults)
		add(site, s.Attrs)
	}
	for _, c := range set.Companies {
		for _, m := range c.Match {
			add(m.Site, c.Attrs)
		}
	}

	return perSite
}
