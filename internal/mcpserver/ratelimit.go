package mcpserver

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/ratelimit"
)

// codeRateLimited is the code of the tool error a limit refusal answers with (schemas/error.v1.json's stable code).
const codeRateLimited = "rate_limited"

// jobsWindow is the window of the jobs limit: the UTC day.
const jobsWindow = 24 * time.Hour

// userAddedSource is the source type of a job the user added themselves (F18): the user's own data, not counted.
const userAddedSource = "user_added"

// jobTools are the tools whose answers carry shared jobs; each job returned counts toward the token's day. The tools
// that answer the user's own added job (add_job) are not in it. A test lists every tool against it, so a new
// job-returning tool cannot slip past silently.
var jobTools = map[string]bool{ToolListNewJobs: true, ToolSearchJobs: true, ToolGetJob: true, ToolGetApplyKit: true}

// adminKey is the request-context key of the admin answer wrap read once for the request.
type adminKey struct{}

// jobsPage is search_jobs' answer (schemas/mcp/search_jobs.output.json).
type jobsPage struct {
	Jobs       []jobOut `json:"jobs"`
	Total      int      `json:"total"`
	NextCursor string   `json:"next_cursor,omitempty"`
}

// rateLimited is the tool error of a refused call: the code first, the way the other coded tool errors read
// ("already_reported: ..."), and the same error.v1 object as structured content for a client that reads it.
func rateLimited(message string) *mcp.CallToolResult {
	res := failure(codeRateLimited + ": " + message)
	res.StructuredContent = map[string]any{"error": map[string]any{"code": codeRateLimited, "message": message}}

	return res
}

// retryText is "Try again in N seconds." for the wait a refusal tells.
func retryText(d time.Duration) string {
	return fmt.Sprintf("Try again in %d seconds.", int(d/time.Second))
}

// adminOnRequest is that answer; false when wrap did not set it.
func adminOnRequest(ctx context.Context) bool {
	admin, _ := ctx.Value(adminKey{}).(bool)

	return admin
}

// isAdminNow is whether the caller is an admin right now: the per-request answer wrap read (AdminOnOAuth), so one
// request is one admin read; without it (a server not behind wrap, such as stdio) the check itself, false for a
// personal token and for a server that has none. The exemption itself lives only in limits.Policy.For. The admin
// tool's own check (requireAdmin) does not use this: it reads the check again on every call.
func (t *tools) isAdminNow(ctx context.Context, id auth.Identity) bool {
	if admin, ok := ctx.Value(adminKey{}).(bool); ok {
		return admin
	}

	return t.isAdmin != nil && t.isAdmin(ctx, id)
}

// takeCall counts one tool call on the token's hour. It returns nil when the call may go on, or the result to answer
// with: the rate_limited tool error past the limit, the generic error when the counter store fails (fail closed).
func (t *tools) takeCall(ctx context.Context, id auth.Identity, lim limits.Limits) (*mcp.CallToolResult, string) {
	if t.svc.Limiter == nil {
		return nil, ""
	}

	taken, err := t.svc.Limiter.TakeMCP(
		ctx, ratelimit.MCPCalls, id.TokenID, id.UserID, time.Hour, 1, lim.MCPCallsPerHour, lim.MCPCallsPerHourPerUser,
	)
	if err != nil {
		slog.ErrorContext(ctx, "mcp rate limit: the counter store failed", "err", err)

		return failure(genericMessage), outcomeError
	}

	if taken.Granted == 0 {
		limit, where := scopeLimit(taken.Scope, lim.MCPCallsPerHour, lim.MCPCallsPerHourPerUser)

		return rateLimited(fmt.Sprintf("Rate limit reached: %d tool calls per hour %s. %s",
			limit, where, retryText(taken.RetryAfter))), outcomeToolError
	}

	return nil, ""
}

// scopeLimit is the limit of the budget that ran out and the words that name it: the token's own, or the account's
// (all of the user's tokens together). The refusal says which, so a person knows whether another token would help.
func scopeLimit(scope ratelimit.Scope, token, user int) (int, string) {
	if scope == ratelimit.ScopeUser {
		return user, "on this account (all your tokens together)"
	}

	return token, "on this token"
}

// takeJobs counts the shared jobs a job tool's answer carries on the token's UTC day and cuts the answer to what was
// granted, keeping its order. Nothing left: the rate_limited tool error. A tool that is not in jobTools, or an answer
// with no shared job, takes nothing and makes no database call.
func (t *tools) takeJobs(
	ctx context.Context, id auth.Identity, lim limits.Limits, name string, out result,
) (result, *mcp.CallToolResult, string) {
	n := 0
	if jobTools[name] {
		n = sharedJobs(out.data)
	}

	if n == 0 || t.svc.Limiter == nil {
		return out, nil, ""
	}

	taken, err := t.svc.Limiter.TakeMCP(
		ctx, ratelimit.MCPJobs, id.TokenID, id.UserID, jobsWindow, n, lim.MCPJobsPerDay, lim.MCPJobsPerDayPerUser,
	)
	if err != nil {
		slog.ErrorContext(ctx, "mcp rate limit: the counter store failed", "err", err)

		return result{}, failure(genericMessage), outcomeError
	}

	limit, where := scopeLimit(taken.Scope, lim.MCPJobsPerDay, lim.MCPJobsPerDayPerUser)

	if taken.Granted == 0 {
		return result{}, rateLimited(fmt.Sprintf(
			"Daily limit reached: %d jobs returned per day %s. %s", limit, where, retryText(taken.RetryAfter),
		)), outcomeToolError
	}

	if taken.Granted < n {
		out.data = cutJobs(out.data, taken.Granted)
		out.notes = append(out.notes, fmt.Sprintf(
			"Daily limit reached: this answer was cut to %d of its %d jobs (%d returned per day %s). %s",
			taken.Granted, n, limit, where, retryText(taken.RetryAfter),
		))
	}

	return out, nil, ""
}

// sharedJobs is how many shared jobs a job tool's data carries: each job that is not the user's own added one.
func sharedJobs(data any) int {
	switch d := data.(type) {
	case []jobOut:
		return countShared(d)
	case jobsPage:
		return countShared(d.Jobs)
	case jobOut:
		return countShared([]jobOut{d})
	case kitOut:
		return countShared([]jobOut{d.Job})
	}

	return 0
}

func countShared(list []jobOut) int {
	n := 0

	for _, j := range list {
		if j.Source.Type != userAddedSource {
			n++
		}
	}

	return n
}

// cutJobs keeps the first jobs of data that hold keep shared jobs, in order, with the user's own added jobs among them
// kept as they are. A page that is cut gives no next_cursor: the caller is at its cap, and a cursor past the cut jobs
// would skip them. A single job (get_job, get_apply_kit) is never cut: it is all or nothing, and keep >= 1 here.
func cutJobs(data any, keep int) any {
	switch d := data.(type) {
	case []jobOut:
		return cutList(d, keep)
	case jobsPage:
		d.Jobs, d.NextCursor = cutList(d.Jobs, keep), ""

		return d
	}

	return data
}

func cutList(list []jobOut, keep int) []jobOut {
	for i, j := range list {
		if j.Source.Type == userAddedSource {
			continue
		}

		if keep == 0 {
			return list[:i]
		}

		keep--
	}

	return list
}
