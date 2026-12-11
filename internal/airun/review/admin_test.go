package review_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/airun/review"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// review inserts a review for the user's own new ranking, with the creation and update times given.
func (e *env) review(u user, stars int, comment *string, at time.Time) {
	e.t.Helper()

	id := e.addRanking(u, thisMonth, "done")
	e.exec(`INSERT INTO service_reviews (id, user_id, ai_ranking_id, stars, comment, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6)`, uuid.New(), u.id, id, stars, comment, at)
}

// keys is every JSON object key in the value, dotted, with array indexes dropped.
func keys(prefix string, v any) []string {
	var out []string

	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			out = append(out, prefix+k)
			out = append(out, keys(prefix+k+".", child)...)
		}
	case []any:
		for _, child := range t {
			out = append(out, keys(prefix, child)...)
		}
	}

	sort.Strings(out)

	return slices.Compact(out)
}

func TestAdminReviews_Figures(t *testing.T) {
	e := newEnv(t)
	admin := review.Admin{Q: store.New(e.pool)}

	empty, err := admin.AdminReviews(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if empty.AllTime.Count != 0 || empty.AllTime.Average != 0 || empty.WithCommentPct != 0 || empty.Latest == nil ||
		len(empty.Latest) != 0 {
		t.Errorf("empty set: %+v, want zero figures and an empty (not null) list", empty)
	}

	a, b, c := e.addUser(false), e.addUser(false), e.addUser(false)
	startOfMonth := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -time.Now().UTC().Day()+1)
	e.review(a, 5, ptr("great"), startOfMonth.Add(time.Hour))
	e.review(b, 3, nil, startOfMonth.Add(2*time.Hour))
	e.review(c, 1, ptr("poor"), startOfMonth.AddDate(0, -2, 0))

	got, err := admin.AdminReviews(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if got.AllTime.Count != 3 || got.AllTime.Average != 3 || got.ThisMonth.Count != 2 || got.ThisMonth.Average != 4 {
		t.Errorf("averages: all %+v, month %+v", got.AllTime, got.ThisMonth)
	}

	if int(got.WithCommentPct) != 66 || got.Distribution.N1 != 1 || got.Distribution.N3 != 1 ||
		got.Distribution.N5 != 1 ||
		got.Distribution.N2+got.Distribution.N4 != 0 {
		t.Errorf("share %v, distribution %+v", got.WithCommentPct, got.Distribution)
	}

	if len(got.Latest) != 2 || got.Latest[0].Comment != "great" || got.Latest[0].Stars != 5 ||
		got.Latest[1].Comment != "poor" {
		t.Errorf("latest %+v, want the two comments newest first", got.Latest)
	}
}

func TestAdminReviews_LatestIsCappedAt20(t *testing.T) {
	e := newEnv(t)
	u := e.addUser(false)

	for i := range 25 {
		e.review(u, 4, ptr(fmt.Sprintf("c%d", i)), now.Add(time.Duration(i)*time.Minute))
	}

	got, err := review.Admin{Q: store.New(e.pool)}.AdminReviews(context.Background())
	if err != nil || len(got.Latest) != 20 || got.Latest[0].Comment != "c24" {
		t.Errorf("latest %d (%v), want 20 starting with the newest", len(got.Latest), err)
	}
}

// C-002 (F12): the admin response is the aggregates and the comments, never who wrote them. The key set is exact, so a
// user id, an email or any other new field in the response fails here, and none of the seeded ids or emails appear.
func TestAdminReviews_ResponseNamesNoAuthor(t *testing.T) {
	e := newEnv(t)
	u := e.addUser(false)
	e.review(u, 5, ptr("hello"), now)

	got, err := review.Admin{Q: store.New(e.pool)}.AdminReviews(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	body, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}

	for _, secret := range []string{u.id.String(), "@example.test", "sub-"} {
		if strings.Contains(string(body), secret) {
			t.Errorf("the response holds %q: %s", secret, body)
		}
	}

	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"all_time", "all_time.average", "all_time.count", "distribution", "distribution.1", "distribution.2",
		"distribution.3", "distribution.4", "distribution.5", "latest", "latest.comment", "latest.date", "latest.stars",
		"this_month", "this_month.average", "this_month.count", "with_comment_pct",
	}
	if have := keys("", decoded); !slices.Equal(have, want) {
		t.Errorf("response keys %v, want exactly %v", have, want)
	}
}
