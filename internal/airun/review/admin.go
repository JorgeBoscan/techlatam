package review

import (
	"context"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// latestComments is how many comments the admin page lists.
const latestComments = 20

var _ httpapi.AdminReviewsService = (*Admin)(nil)

// Admin reads the review aggregates. Its result type has no field for a user, so nothing here can leak an author.
type Admin struct{ Q *store.Queries }

type latest = struct {
	Comment string             `json:"comment"`
	Date    openapi_types.Date `json:"date"`
	Stars   int                `json:"stars"`
}

// AdminReviews is the figures and the newest comments for GET /v1/admin/reviews.
func (a Admin) AdminReviews(ctx context.Context) (httpapi.AdminReviews, error) {
	agg, err := a.Q.AdminReviewAggregates(ctx)
	if err != nil {
		return httpapi.AdminReviews{}, err
	}

	rows, err := a.Q.AdminLatestReviewComments(ctx, latestComments)
	if err != nil {
		return httpapi.AdminReviews{}, err
	}

	out := httpapi.AdminReviews{
		AllTime:        httpapi.AdminReviewsAverage{Average: agg.AllAverage, Count: int(agg.AllCount)},
		ThisMonth:      httpapi.AdminReviewsAverage{Average: agg.MonthAverage, Count: int(agg.MonthCount)},
		WithCommentPct: agg.WithCommentPct,
		Latest:         make([]latest, 0, len(rows)),
	}
	out.Distribution.N1, out.Distribution.N2, out.Distribution.N3 = int(agg.Stars1), int(agg.Stars2), int(agg.Stars3)
	out.Distribution.N4, out.Distribution.N5 = int(agg.Stars4), int(agg.Stars5)

	for _, r := range rows {
		out.Latest = append(out.Latest, latest{
			Comment: r.Comment.String, Stars: int(r.Stars), Date: openapi_types.Date{Time: r.UpdatedAt.Time.UTC()},
		})
	}

	return out, nil
}
