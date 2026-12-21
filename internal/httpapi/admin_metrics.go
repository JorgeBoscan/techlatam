package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/kcut"
	"github.com/JorgeBoscan/techlatam/internal/metrics"
)

// AdminMetricsService reads the overview for the admin who asks, writing the audit row of the view.
// *metrics.Service implements it.
type AdminMetricsService interface {
	Overview(ctx context.Context, admin uuid.UUID) (metrics.Overview, error)
}

// WithAdminMetrics turns on GET /v1/admin/metrics.
func WithAdminMetrics(m AdminMetricsService) ServerOption {
	return func(s *Server) { s.metrics = m }
}

// GetAdminMetrics serves the admin overview. The route sits under /v1/admin/, so AdminGuard has already let only an
// admin session through; there is no second check here. It is aggregates only. The view is audited by the service,
// before any figure is read, and a failed audit is a 500.
func (s *Server) GetAdminMetrics(w http.ResponseWriter, r *http.Request) {
	if s.metrics == nil {
		notImplemented(w)

		return
	}

	id, _ := auth.FromContext(r.Context())

	o, err := s.metrics.Overview(r.Context(), id.UserID)
	if err != nil {
		slog.ErrorContext(r.Context(), "admin metrics failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")

		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(adminMetricsBody(o)) // a fixed struct; the status is already sent
}

func adminMetricsBody(o metrics.Overview) AdminMetrics {
	var b AdminMetrics

	b.GeneratedAt = o.GeneratedAt
	b.Status = AdminMetricsStatusRunning

	if o.Paused {
		b.Status = AdminMetricsStatusPaused
	}

	b.Pause.Manual = o.Pause.Manual
	if t := o.Pause.Ceiling; t != nil {
		b.Pause.Ceiling = &CostCeilingTrip{TrippedAt: t.TrippedAt, SpendUsd: t.SpendUSD, CeilingUsd: t.CeilingUSD}
	}

	b.Jobs.Open, b.Jobs.ClosedToday = o.JobsOpen, o.JobsClosedToday
	b.Users.Active, b.Users.Cap, b.Users.Waitlist = o.UsersActive, o.UserCap, o.UsersWaitlist
	b.WeeklyActive.Total, b.WeeklyActive.Web = cohortCell(o.WeeklyTotal), cohortCell(o.WeeklyWeb)
	b.WeeklyActive.Mcp = cohortCell(o.WeeklyMCP)
	b.AiBudget.SpentUsd, b.AiBudget.BudgetUsd = o.AISpentUSD, o.AIBudgetUSD
	b.AwsSpend.MonthUsd, b.AwsSpend.CeilingUsd, b.AwsSpend.AlertUsd = o.AWSMonthUSD, o.CeilingUSD, o.AlertUSD
	b.ServiceRating.Average, b.ServiceRating.Reviews = o.RatingAverage, o.Reviews
	b.JobReports.Open, b.JobReports.OldestDays = o.ReportsOpen, o.ReportsOldestDays
	b.ParseUnknownPct, b.ReviewQueue = o.ParseUnknownPct, o.ReviewQueue
	b.SignupsToday, b.SignupBurst, b.SignupBurstThreshold = cohortCell(o.SignupsToday), o.SignupBurst,
		o.SignupBurstThreshold
	b.Sources = sourcesBody(o.Sources)
	b.CostByDay, b.UsageByDay = seriesBody(o.Days)

	return b
}

// cohortCell is a count of people as the contract's cell: the number, or {lt: k} when it is under the threshold.
func cohortCell(c kcut.Cell) UsageCohortCell {
	var out UsageCohortCell

	if c.Lt > 0 {
		_ = out.FromUsageCohortCell1(UsageCohortCell1{Lt: c.Lt}) // marshalling a struct of one integer cannot fail
	} else {
		_ = out.FromUsageCohortCell0(c.N) // nor can an integer
	}

	return out
}

func sourcesBody(in []metrics.Source) []AdminSourceRun {
	out := make([]AdminSourceRun, 0, len(in))
	for _, src := range in {
		out = append(out, AdminSourceRun{
			Source: src.Name, Enabled: src.Enabled, Note: noteBody(src.Note), Status: src.Status, Jobs: src.Jobs,
			LastRunAt: src.LastRunAt, FinishedAt: src.FinishedAt, LastSkippedAt: src.LastSkippedAt,
		})
	}

	return out
}

func seriesBody(days []metrics.Day) ([]AdminCostDay, []AdminUsageDay) {
	cost := make([]AdminCostDay, 0, len(days))
	usage := make([]AdminUsageDay, 0, len(days))

	for _, d := range days {
		date := openapi_types.Date{Time: d.Date}
		cost = append(cost, AdminCostDay{Date: date, AiUsd: d.AIUSD})
		usage = append(usage, AdminUsageDay{
			Date: date, McpCalls: d.MCPCalls, AiRuns: d.AIRuns, Tailorings: d.Tailorings,
		})
	}

	return cost, usage
}

// noteBody is a site note for the response: absent when there is none.
func noteBody(note string) *string {
	if note == "" {
		return nil
	}

	return &note
}
